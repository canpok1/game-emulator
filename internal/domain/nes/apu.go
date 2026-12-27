package nes

// 仕様: docs/spec/nes/apu.md

// 長さカウンタを持つチャンネルの番号
const (
	apuChannelPulse1 = iota
	apuChannelPulse2
	apuChannelTriangle
	apuChannelNoise
	apuLengthChannels
)

// cpuClockHz は NTSC の CPU のクロック（21.477272 MHz ÷ 12）。
const cpuClockHz = 236250000.0 / 11 / 12

// apuBus は APU から見たバス。
type apuBus interface {
	// sendIRQ は IRQ の線の状態を CPU へ伝える。
	sendIRQ(active bool)
}

// apu は 2A03 の音源。矩形波 2 つ・三角波・ノイズ・DMC・フレームカウンタ・長さカウンタ・$4015 / $4017 を持つ。
type apu struct {
	bus apuBus

	frameCounter   *apuFrameCounter
	lengthCounters [apuLengthChannels]*apuLengthCounter
	pulse1         *apuPulse
	pulse2         *apuPulse
	triangle       *apuTriangle
	noise          *apuNoise
	dmc            *apuDMC

	sampler *apuSampler // サンプルを作らないときは nil
	// mixed は最後に混ぜた全チャンネルの出力。mixStale は、そのあとでチャンネルの出力が変わったかもしれないか（true なら混ぜ直す）
	mixed    float32
	mixStale bool

	cycles    uint64 // 電源投入から計算した CPU サイクル数（先送りしている分は含まない）
	irqActive bool   // CPU へ出している IRQ の状態

	// deferredCycles は進めるのを先送りしているサイクル数。deferLimit 以上になったら計算する（advance）
	deferredCycles int
	// deferLimit は、最後に計算したところから、次に CPU へ知らせるサイクルまでの長さ（計算するたびに決め直す）
	deferLimit int
}

// newAPU は電源投入時の APU を作る。sampleRate が 0 より大きければ、そのサンプルレートで音のサンプルを作る。
// サンプルは takeAudio で受け取るまで溜まり続けるので、作るときは毎フレーム受け取る。
func newAPU(bus apuBus, sampleRate int) *apu {
	a := &apu{
		bus:          bus,
		frameCounter: newAPUFrameCounter(),
		mixStale:     true,
	}
	for i := range a.lengthCounters {
		a.lengthCounters[i] = newAPULengthCounter()
	}
	a.pulse1 = newAPUPulse(true, a.lengthCounters[apuChannelPulse1])
	a.pulse2 = newAPUPulse(false, a.lengthCounters[apuChannelPulse2])
	a.triangle = newAPUTriangle(a.lengthCounters[apuChannelTriangle])
	a.noise = newAPUNoise(a.lengthCounters[apuChannelNoise])
	a.dmc = newAPUDMC()
	if sampleRate > 0 {
		a.sampler = newAPUSampler(cpuClockHz, sampleRate)
	}
	return a
}

// writeRegister は $4000〜$4013・$4015・$4017 に書く。
func (a *apu) writeRegister(addr uint16, data byte) {
	a.catchUp()
	a.mixStale = true
	switch addr {
	case 0x4000:
		a.pulse1.writeControl(data)
	case 0x4001:
		a.pulse1.writeSweep(data)
	case 0x4002:
		a.pulse1.writeTimerLow(data)
	case 0x4003:
		a.pulse1.writeTimerHigh(data)
	case 0x4004:
		a.pulse2.writeControl(data)
	case 0x4005:
		a.pulse2.writeSweep(data)
	case 0x4006:
		a.pulse2.writeTimerLow(data)
	case 0x4007:
		a.pulse2.writeTimerHigh(data)
	case 0x4008:
		a.triangle.writeLinearCounter(data)
	case 0x400A:
		a.triangle.writeTimerLow(data)
	case 0x400B:
		a.triangle.writeTimerHigh(data)
	case 0x400C:
		a.noise.writeControl(data)
	case 0x400E:
		a.noise.writePeriod(data)
	case 0x400F:
		a.noise.writeLength(data)
	case 0x4010:
		a.dmc.writeControl(data)
		a.updateIRQ()
	case 0x4011:
		a.dmc.writeOutputLevel(data)
	case 0x4012:
		a.dmc.writeSampleAddress(data)
	case 0x4013:
		a.dmc.writeSampleLength(data)
	case 0x4015:
		for i, l := range a.lengthCounters {
			l.setEnabled((data>>i)&0x01 == 0x01)
		}
		// バスは書き込みの前に APU を 1 サイクル進めるので、書き込んだサイクルは a.cycles - 1
		a.dmc.setEnabled(data&0x10 == 0x10, isGetCycle(a.cycles-1))
		if isGetCycle(a.cycles) {
			// 書いたサイクル（a.cycles - 1）が put サイクル。その終わりの put → get の区切りは、
			// バスが書き込みの前に APU を進めたときに過ぎているので、ここで数える
			a.dmc.clockLoadDelay()
		}
		a.updateIRQ()
	case 0x4017:
		// バスは書き込みの前に APU を 1 サイクル進めるので、書き込んだサイクルは a.cycles - 1
		a.frameCounter.write(data, isGetCycle(a.cycles-1))
		a.updateIRQ()
	}
	a.deferLimit = a.cyclesToNextEvent()
}

// readStatus は $4015 を読む。フレーム割り込みフラグは次の get サイクルの頭で下りる（DMC の割り込みフラグは下りない）。
// オープンバスの bit 5 は 0 を返す（バスがデータバスの値を足す）。
func (a *apu) readStatus() byte {
	data := a.peekStatus()
	a.frameCounter.requestIRQClear()
	a.deferLimit = a.cyclesToNextEvent()
	return data
}

// peekStatus は $4015 の値を、フレーム割り込みフラグを下ろさずに返す。
func (a *apu) peekStatus() byte {
	a.catchUp()
	var data byte
	for i, l := range a.lengthCounters {
		if l.isActive() {
			data |= 1 << i
		}
	}
	if a.dmc.isActive() {
		data |= 0x10
	}
	if a.frameCounter.irqFlagSet() {
		data |= 0x40
	}
	if a.dmc.irqRaised() {
		data |= 0x80
	}
	return data
}

// step は 1 CPU サイクル進める（CPU への IRQ の線は、呼ぶ側が updateIRQ で伝える）。
func (a *apu) step() {
	a.dmc.clearOneCycleDMA()
	if isGetCycle(a.cycles) {
		// これから進めるサイクルが get サイクル（put から get へ移る区切り）。$4015 を読んでいたらフレーム割り込みフラグを下ろす
		a.frameCounter.clearPendingIRQFlag()
	}
	clock := a.frameCounter.step()
	if clock.quarter {
		a.pulse1.clockQuarterFrame()
		a.pulse2.clockQuarterFrame()
		a.triangle.clockQuarterFrame()
		a.noise.clockQuarterFrame()
		a.mixStale = true
	}
	if clock.half {
		for _, l := range a.lengthCounters {
			l.clock()
		}
		a.pulse1.clockHalfFrame()
		a.pulse2.clockHalfFrame()
		a.mixStale = true
	}
	// 三角波とノイズのタイマーは CPU サイクルごと、矩形波のタイマーは APU サイクル（CPU 2 サイクル）ごとに進む
	if a.triangle.clockTimer() {
		a.mixStale = true
	}
	if a.noise.clockTimer() {
		a.mixStale = true
	}
	if a.dmc.clockTimer() {
		a.mixStale = true
	}
	if a.cycles%2 == 1 {
		if a.pulse1.clockTimer() {
			a.mixStale = true
		}
		if a.pulse2.clockTimer() {
			a.mixStale = true
		}
	}
	if a.sampler != nil {
		a.sampler.add(a.mix())
	}
	a.dmc.clockDisableDelay()
	a.cycles++
	if isGetCycle(a.cycles) {
		// 次のサイクルが get サイクル（put から get へ移る区切り。ループの頭の判定と同じ区切りを、サイクルの終わりの側で見ている）
		a.dmc.clockLoadDelay()
	}
}

// mix は全チャンネルの出力を混ぜた値を返す。出力が変わるのは、レジスタの書き込み・フレームカウンタの刻み・チャンネルのタイマー（clockTimer が true を返す）だけなので、
// それまでは前に混ぜた値を返す。
func (a *apu) mix() float32 {
	if a.mixStale {
		a.mixStale = false
		a.mixed = mixAPU(a.pulse1.output(), a.pulse2.output(), a.triangle.output(), a.noise.output(), a.dmc.output())
	}
	return a.mixed
}

// takeAudio は溜まった音のサンプルを返して空にする。サンプルを作らないときは nil を返す。
func (a *apu) takeAudio() []float32 {
	if a.sampler == nil {
		return nil
	}
	a.catchUp()
	return a.sampler.take()
}

// dmcRequest は DMC が DMA を頼んでいれば、読むアドレスと true を返す（バスが DMA で読む。apuDMC.needsFetch）。
// $4015 で始めた直後（ロード DMA）も、再生中にバッファが空になったとき（リロード DMA）も同じ。
// 要求が変わるサイクルでは先送りをやめるので（cyclesToNextEvent）、先送りした分を計算しなくても今の要求が分かる。
func (a *apu) dmcRequest() (uint16, bool) {
	return a.dmc.needsFetch()
}

// dmcFill はバスが DMA で読んだサンプルを DMC に渡す。
func (a *apu) dmcFill(data byte) {
	a.catchUp()
	a.dmc.fill(data)
	// 最後のバイトを読むと DMC の割り込みフラグが立つことがある
	a.updateIRQ()
	a.deferLimit = a.cyclesToNextEvent()
}

// updateIRQ はフレーム割り込みフラグか DMC の割り込みフラグが変わったら CPU へ伝える（IRQ はレベルで受ける）。
func (a *apu) updateIRQ() {
	active := a.frameCounter.irqRaised() || a.dmc.irqRaised()
	if active == a.irqActive {
		return
	}
	a.irqActive = active
	a.bus.sendIRQ(active)
}

// cpuCycles は電源投入から進めた CPU サイクル数（先送りしている分も含む）。バスは読み書きの前に APU を進めるので、読み書きの最中は次のサイクルの番号にあたる。
// $4017 の書き込みの遅れ・APU サイクルの区切り・バスの OAMDMA の get / put の判定に使う。
func (a *apu) cpuCycles() uint64 {
	return a.cycles + uint64(a.deferredCycles)
}
