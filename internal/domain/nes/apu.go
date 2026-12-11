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

// DMC の DMA で CPU が止まるサイクル数。OAM DMA と重なったときなどの細かい違いは扱わない。
// 実機のロード DMA は $4015 の書き込みから 2 APU サイクルほど後に起きるが、
// ここでは書き込んだ命令のあと最初に APU を進めたときに読む。
const (
	dmcLoadDMACycles   = 3 // $4015 で始めた直後の読み出し
	dmcReloadDMACycles = 4 // 再生中の読み出し
)

// apuBus は APU から見たバス。
type apuBus interface {
	// readDMA は CPU のアドレス空間を、時間を進めずに読む（DMC のサンプル）。
	readDMA(addr uint16) byte
	// addStallCycles は CPU を止めるサイクル数を足す（DMC の DMA）。
	addStallCycles(cycles int)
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
	dmcLoadPending bool // $4015 で DMC を始めた直後の読み出し（ロード DMA）か

	sampler *apuSampler // サンプルを作らないときは nil

	cycles    uint64 // 電源投入から進めた CPU サイクル数
	irqActive bool   // CPU へ出している IRQ の状態
}

// newAPU は電源投入時の APU を作る。sampleRate が 0 より大きければ、そのサンプルレートで音のサンプルを作る。
// サンプルは takeAudio で受け取るまで溜まり続けるので、作るときは毎フレーム受け取る。
func newAPU(bus apuBus, sampleRate int) *apu {
	a := &apu{
		bus:          bus,
		frameCounter: newAPUFrameCounter(),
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
		a.dmc.setEnabled(data&0x10 == 0x10)
		// ロード DMA は、$4015 で有効にした時点でサンプルバッファが空で読むものがあるときだけ起きる
		// （バッファが埋まっていれば、次の読み出しは空になってからのリロード DMA）
		_, a.dmcLoadPending = a.dmc.needsFetch()
		a.updateIRQ()
	case 0x4017:
		// APU は命令単位で進むので、いまの a.cycles は書き込んだ命令の頭のサイクル。
		// 書き込みのサイクルは、いちばん使われる STA $4017（abs、4 サイクル目に書く）を想定して、頭から 3 サイクル後とする
		a.frameCounter.write(data, isGetCycle(a.cycles+3))
		a.updateIRQ()
	}
}

// readStatus は $4015 を読む。フレーム割り込みフラグが下りる（DMC の割り込みフラグは下りない）。
// オープンバスの bit 5 は 0 を返す（バスがデータバスの値を足す）。
func (a *apu) readStatus() byte {
	data := a.peekStatus()
	a.frameCounter.clearIRQFlag()
	a.updateIRQ()
	return data
}

// peekStatus は $4015 の値を、フレーム割り込みフラグを下ろさずに返す。
func (a *apu) peekStatus() byte {
	var data byte
	for i, l := range a.lengthCounters {
		if l.isActive() {
			data |= 1 << i
		}
	}
	if a.dmc.isActive() {
		data |= 0x10
	}
	if a.frameCounter.irqRaised() {
		data |= 0x40
	}
	if a.dmc.irqRaised() {
		data |= 0x80
	}
	return data
}

// run は cpuCycles CPU サイクル進める。
func (a *apu) run(cpuCycles int) {
	for range cpuCycles {
		clock := a.frameCounter.step()
		if clock.quarter {
			a.pulse1.clockQuarterFrame()
			a.pulse2.clockQuarterFrame()
			a.triangle.clockQuarterFrame()
			a.noise.clockQuarterFrame()
		}
		if clock.half {
			for _, l := range a.lengthCounters {
				l.clock()
			}
			a.pulse1.clockHalfFrame()
			a.pulse2.clockHalfFrame()
		}
		// 三角波とノイズのタイマーは CPU サイクルごと、矩形波のタイマーは APU サイクル（CPU 2 サイクル）ごとに進む
		a.triangle.clockTimer()
		a.noise.clockTimer()
		a.dmc.clockTimer()
		a.fetchDMCSample()
		if a.cycles%2 == 1 {
			a.pulse1.clockTimer()
			a.pulse2.clockTimer()
		}
		if a.sampler != nil {
			a.sampler.add(mixAPU(a.pulse1.output(), a.pulse2.output(), a.triangle.output(), a.noise.output(), a.dmc.output()))
		}
		a.cycles++
	}
	a.updateIRQ()
}

// takeAudio は溜まった音のサンプルを返して空にする。サンプルを作らないときは nil を返す。
func (a *apu) takeAudio() []float32 {
	if a.sampler == nil {
		return nil
	}
	return a.sampler.take()
}

// fetchDMCSample は DMC のサンプルバッファが空で残りバイトがあれば、メモリから読んで渡し、CPU を止めるサイクル数をバスに伝える。
func (a *apu) fetchDMCSample() {
	addr, ok := a.dmc.needsFetch()
	if !ok {
		return
	}
	a.dmc.fill(a.bus.readDMA(addr))

	cycles := dmcReloadDMACycles
	if a.dmcLoadPending {
		cycles = dmcLoadDMACycles
	}
	a.dmcLoadPending = false
	a.bus.addStallCycles(cycles)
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

// cpuCycles は電源投入から進めた CPU サイクル数。APU は命令単位で進むので、いま実行している命令の頭のサイクルにあたる。
// $4017 の書き込みの遅れ・APU サイクルの区切り・バスの OAMDMA の get / put の判定に使う。
func (a *apu) cpuCycles() uint64 {
	return a.cycles
}
