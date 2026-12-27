package nes

import "math"

// 仕様: docs/spec/nes/apu.md

// APU を進める入口。計算を速くするために、CPU から見えない範囲でまとめて進める（PPU の ppu_run.go と同じ考え方）。
//   - advance は、CPU が APU に触るか、APU が CPU に何かを知らせるまで、進めるのを先送りする
//   - run は、チャンネルの出力もフレームカウンタの刻みも変わらないあいだ（quietCycles）を、skip で一度に進める
//
// どちらも step を 1 サイクルずつ呼ぶのと同じ結果になる（apu_run_test.go で比べる）。

// neverChanges は、レジスタの書き込みやフレームカウンタの刻みが無いかぎり、出力が変わらないことを表すサイクル数。
// 矩形波では回数をサイクル数に直す前に確かめる（quietCycles）ので、足したり掛けたりしない。
const neverChanges = math.MaxInt

// advance は APU の時間を 1 CPU サイクル進める。計算は先送りし、APU のほうから CPU に何かを知らせるサイクル（cyclesToNextEvent）が来るか、
// catchUp が呼ばれたときにまとめてする。
func (a *apu) advance() {
	a.deferredCycles++
	if a.deferredCycles >= a.deferLimit {
		a.catchUp()
	}
}

// deferrableCycles は、計算を先送りしたまま進められる残りのサイクル数（このあいだ、APU のほうから CPU に知らせるものは無い）。
func (a *apu) deferrableCycles() int {
	return a.deferLimit - a.deferredCycles - 1
}

// deferCycles は APU の時間を cycles サイクル進め、計算は先送りする。deferrableCycles の範囲で呼ぶ。
func (a *apu) deferCycles(cycles int) {
	a.deferredCycles += cycles
}

// catchUp は先送りした分を計算し、APU の状態を今の時刻に合わせる。CPU が APU のレジスタを読み書きする・DMC にサンプルを渡す・
// 音やステートを取り出す前に呼ぶ。
func (a *apu) catchUp() {
	if a.deferredCycles == 0 {
		return
	}
	cycles := a.deferredCycles
	a.deferredCycles = 0
	a.run(cycles)
}

// cyclesToNextEvent は、APU のほうから CPU に何かを知らせるサイクルを終えるまでのサイクル数の下限を返す（早すぎてもよく、そこで数え直す）。
// 知らせるものを足したら、ここにも足す。いま知らせるのは、フレーム割り込みの線と、DMC の DMA の要求の 2 つ
// （DMC の割り込みは、DMA で読んだ値を渡したときにだけ立つ）。
func (a *apu) cyclesToNextEvent() int {
	if !a.settled() {
		return 1
	}
	return min(a.frameCounter.cyclesToIRQ(), a.dmc.cyclesToRequest())
}

// settled は、数サイクルあとに効くものがもう残っていないか。残りうるのは、$4017 の書き込み・$4015 の読み書き・1 サイクルだけの DMA。
// 遅れて効くものを足したら、ここにも足す。
func (a *apu) settled() bool {
	return a.frameCounter.writeDelay == 0 && !a.frameCounter.irqClearPending &&
		a.dmc.loadDelay == 0 && a.dmc.disableDelay == 0 && !a.dmc.oneCycleDMA
}

// run は cpuCycles CPU サイクル進める。
func (a *apu) run(cpuCycles int) {
	for cpuCycles > 0 {
		if n := min(cpuCycles, a.quietCycles()); n > 0 {
			a.skip(n)
			cpuCycles -= n
			continue
		}
		a.step()
		cpuCycles--
	}
	a.updateIRQ()
	a.deferLimit = a.cyclesToNextEvent()
}

// quietCycles は、いまから何サイクルのあいだ、チャンネルの出力が変わらず、フレームカウンタも刻まないかを返す（変わるサイクルは含まない）。
func (a *apu) quietCycles() int {
	if !a.settled() {
		return 0
	}
	n := min(a.frameCounter.quietCycles(), a.triangle.quietCycles(), a.noise.quietCycles(), a.dmc.quietCycles())
	// 矩形波のタイマーは奇数のサイクルに進む。t 回進むのは、次が奇数のサイクルなら 2t サイクル、偶数なら 2t + 1 サイクルのあいだ
	odd := int(a.cycles % 2)
	for _, p := range [...]*apuPulse{a.pulse1, a.pulse2} {
		if clocks := p.quietClocks(); clocks != neverChanges {
			n = min(n, clocks*2+1-odd)
		}
	}
	return n
}

// skip は cycles サイクルを一度に進める。quietCycles の範囲で呼ぶ。
func (a *apu) skip(cycles int) {
	a.frameCounter.cycle += cycles
	a.triangle.skip(cycles)
	a.noise.skip(cycles)
	a.dmc.skip(cycles)
	end := a.cycles + uint64(cycles)
	pulseClocks := int(end/2 - a.cycles/2) // 奇数のサイクルの数
	a.pulse1.skip(pulseClocks)
	a.pulse2.skip(pulseClocks)
	if a.sampler != nil {
		a.sampler.addMany(a.mix(), cycles)
	}
	a.cycles = end
}

// skipTimer は、period 回に 1 回 0 から戻るダウンカウンタ（値 value、戻したときの値 period - 1）を clocks 回進めたあとの値と、戻した回数を返す。
// 矩形波と三角波のレジスタの周期 t は「t から 0 まで」なので t + 1 を、ノイズと DMC の周期の表は回数そのものなので表の値を渡す。
func skipTimer(value, period uint16, clocks int) (next uint16, reloads int) {
	if clocks <= int(value) {
		return value - uint16(clocks), 0
	}
	clocks -= int(value) + 1 // 最初に戻したところまで
	p := int(period)
	if p == 0 {
		// ゲームからは 0 にならないが、壊れたステートで 0 になると、1 ずつ減らしたときと同じく 16 ビットで一周する
		p = math.MaxUint16 + 1
	}
	return uint16(p - 1 - clocks%p), 1 + clocks/p
}

// cyclesToIRQ は、フレーム割り込みの線が変わりうるサイクルを終えるまでのサイクル数を返す。
func (f *apuFrameCounter) cyclesToIRQ() int {
	end := frameFourStepIRQ1Cycle
	if f.fiveStep {
		end = frameFiveStepEndCycle
	}
	return max(end-f.cycle, 1)
}

// quietCycles は、いまから何サイクルのあいだ刻みも割り込みフラグの変化も無いかを返す。
func (f *apuFrameCounter) quietCycles() int {
	for _, c := range [...]int{frameStep1Cycle, frameStep2Cycle, frameStep3Cycle} {
		if f.cycle < c {
			return c - f.cycle - 1
		}
	}
	end := frameFourStepIRQ1Cycle
	if f.fiveStep {
		end = frameFiveStepStep5Cycle
	}
	return max(end-f.cycle-1, 0)
}

// quietClocks は、いまからタイマーを何回進めるあいだ出力が変わらないかを返す。
func (p *apuPulse) quietClocks() int {
	if !p.length.isActive() || p.envelope.output() == 0 || p.isMuted() {
		return neverChanges
	}
	return int(p.timerValue)
}

// skip はタイマーを clocks 回進める。
func (p *apuPulse) skip(clocks int) {
	next, reloads := skipTimer(p.timerValue, p.timerPeriod+1, clocks)
	p.timerValue = next
	p.step = byte((int(p.step) + reloads) & 0x07)
}

// running は、タイマーが 0 から戻るときにシーケンサが進むか。
func (t *apuTriangle) running() bool {
	return t.linearValue > 0 && t.length.isActive()
}

// quietCycles は、いまから何サイクルのあいだ出力が変わらないかを返す。
func (t *apuTriangle) quietCycles() int {
	if !t.running() || t.isUltrasonic() {
		return neverChanges
	}
	return int(t.timerValue)
}

// skip は cycles サイクルを一度に進める。
func (t *apuTriangle) skip(cycles int) {
	next, reloads := skipTimer(t.timerValue, t.timerPeriod+1, cycles)
	t.timerValue = next
	if t.running() {
		t.step = byte((int(t.step) + reloads) & 0x1F)
	}
}

// quietCycles は、いまから何サイクルのあいだ出力が変わらないかを返す。
func (n *apuNoise) quietCycles() int {
	if !n.length.isActive() || n.envelope.output() == 0 {
		return neverChanges
	}
	return int(n.timerValue)
}

// skip は cycles サイクルを一度に進める。
func (n *apuNoise) skip(cycles int) {
	next, reloads := skipTimer(n.timerValue, n.timerPeriod, cycles)
	n.timerValue = next
	for range reloads {
		n.clockShift()
	}
}

// cyclesToRequest は、DMA の要求が変わりうるサイクルを終えるまでのサイクル数を返す。
// 要求が変わるのは、出力サイクルが終わって（次に入れ直すまでと、残りのビット数 - 1 回の周期のあと）、サンプルバッファが空になるか 1 サイクルだけの DMA を頼むとき。
func (d *apuDMC) cyclesToRequest() int {
	if !d.bufferFilled && !d.implicitAbortArmed {
		return neverChanges
	}
	return int(d.timerValue) + 1 + int(d.bitsRemaining-1)*int(d.timerPeriod)
}

// quietCycles は、いまから何サイクルのあいだ、出力もサンプルバッファも変わらないかを返す。
func (d *apuDMC) quietCycles() int {
	if d.silence && !d.bufferFilled && !d.implicitAbortArmed {
		return neverChanges
	}
	return int(d.timerValue)
}

// skip は cycles サイクルを一度に進める。
func (d *apuDMC) skip(cycles int) {
	next, reloads := skipTimer(d.timerValue, d.timerPeriod, cycles)
	d.timerValue = next
	// 最後のサイクルでちょうど入れ直したか
	d.timerReloaded = reloads > 0 && next == d.timerPeriod-1
	// 入れ直すのは出力を変えないときだけ（quietCycles）なので、シフトレジスタとビット数だけを進める
	d.shift >>= reloads
	// 残りのビット数は 8, 7, …, 1 とくり返す。進んだ数（8 - 残り）で数えて 8 で割った余りにする
	d.bitsRemaining = 8 - byte((8-int(d.bitsRemaining)+reloads)%8)
}

// addMany は、同じ出力 v が続く cycles サイクルぶんを足す。
//
// add を cycles 回呼ぶのと 1 ビットも違わない。v は仮数 24 ビットの float32 で、1 サンプルぶん（数十〜数百回）を足しても
// float64 の仮数 53 ビットに収まり、足し算でもかけ算でも丸めが起きないため（position も 1 ずつ減らすだけなので同じ）。
func (s *apuSampler) addMany(v float32, cycles int) {
	for cycles > 0 {
		n := min(cycles, int(math.Ceil(s.position)))
		cycles -= n
		s.sum += float64(v) * float64(n)
		s.count += n
		s.position -= float64(n)
		if s.position <= 0 {
			s.emit()
		}
	}
}
