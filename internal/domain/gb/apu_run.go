package gb

import "math"

// 音をまとめて進める。バスは音の計算を先送りし（deferred）、CPU が音に触る前・DIV-APU が進む前・音を取り出す前に catchUp でまとめて計算する。
// run は、チャンネルの出力が変わらないあいだ（quietCycles）を skip で一度に進める。結果は tick を 1 M サイクルずつ呼ぶのと同じになる（machine_run_test.go で比べる）。

// neverChanges は、レジスタの書き込みや DIV-APU が無いかぎり、出力が変わらないことを表す M サイクル数。
const neverChanges = math.MaxInt

// catchUp は先送りした分を計算し、音の状態を今の時刻に合わせる。
func (a *apu) catchUp() {
	n := a.deferred
	a.deferred = 0
	for n > 0 {
		if !a.power {
			a.addSamples(n)
			return
		}
		if quiet := min(n, a.quietCycles()); quiet > 0 {
			a.ch1.skip(quiet)
			a.ch2.skip(quiet)
			a.ch3.skip(quiet)
			a.ch4.skip(quiet)
			a.addSamples(quiet)
			n -= quiet
			continue
		}
		a.tick(true)
		n--
	}
}

// quietCycles は、いまから何 M サイクルのあいだ、どのチャンネルの出力も変わらないかを返す（変わる M サイクルは含まない）。
func (a *apu) quietCycles() int {
	return min(a.ch1.quietCycles(), a.ch2.quietCycles(), a.ch3.quietCycles(), a.ch4.quietCycles())
}

// addSamples は、いまの出力が cycles M サイクル続いたぶんのサンプルを作る。
func (a *apu) addSamples(cycles int) {
	if a.sampler == nil {
		return
	}
	left, right, anyDAC := a.mix()
	a.sampler.addMany(left, right, anyDAC, cycles)
}

// quietCycles は、いまから何 M サイクルのあいだ出力が変わらないかを返す。
func (p *apuPulse) quietCycles() int {
	if p.clocking && p.timer == 0 {
		return 0 // 壊れたステートを読み込んだときだけ。tick で 16 ビットで一周させる
	}
	if !p.clocking || !p.active || p.envelope.volume == 0 {
		return neverChanges
	}
	return int(p.timer) - 1
}

// skip は cycles M サイクルを一度に進める。
func (p *apuPulse) skip(cycles int) {
	if !p.clocking {
		return
	}
	next, reloads := skipTimer(int(p.timer), int(periodTimer(p.period)), cycles)
	p.timer = uint16(next)
	if reloads > 0 {
		p.step = byte((int(p.step) + reloads) & 7)
		p.silent = false
	}
}

// skipTimer は、0 になると period に戻るダウンカウンタ（値 value、1 以上）を clocks 回進めたあとの値と、戻した回数を返す。
func skipTimer(value, period, clocks int) (next, reloads int) {
	if clocks < value {
		return value - clocks, 0
	}
	clocks -= value // 最初に戻したところまで
	return period - clocks%period, 1 + clocks/period
}

// quietCycles は、いまから何 M サイクルのあいだ、波形 RAM を読まないかを返す。
func (w *apuWave) quietCycles() int {
	if !w.active {
		return neverChanges
	}
	return (int(w.timer) - 1) / waveTicksPerMCycle
}

// skip は cycles M サイクル（1 以上、quietCycles の範囲）を一度に進める。
func (w *apuWave) skip(cycles int) {
	w.readNow = false
	if w.active {
		w.timer -= uint16(cycles * waveTicksPerMCycle)
	}
}

// quietCycles は、いまから何 M サイクルのあいだ LFSR を進めないかを返す。
func (n *apuNoise) quietCycles() int {
	if !n.active {
		return neverChanges
	}
	return int(n.timer) - 1
}

// skip は cycles M サイクル（quietCycles の範囲）を一度に進める。
func (n *apuNoise) skip(cycles int) {
	if n.active {
		n.timer -= uint32(cycles)
	}
}

// addMany は、同じ出力が続く cycles M サイクルぶんを足す（add を cycles 回呼ぶのと同じ）。
// 出力は 2 進数で割り切れず、掛け算でまとめると丸めが変わるので、合計は 1 回ずつ足す。
func (s *apuSampler) addMany(left, right float64, anyDAC bool, cycles int) {
	step := dotsPerMCycle * s.rate
	for cycles > 0 {
		// 次のサンプルができる手前まで足し、できる M サイクルは add に任せる
		n := min(cycles, max((clockHz-1-s.phase)/step, 0))
		if anyDAC {
			sumL, sumR := s.sumL, s.sumR
			for range n {
				sumL += left
				sumR += right
			}
			s.sumL, s.sumR, s.anyDAC = sumL, sumR, true
		}
		s.count += n
		s.phase += n * step
		cycles -= n
		if cycles > 0 {
			s.add(left, right, anyDAC)
			cycles--
		}
	}
}
