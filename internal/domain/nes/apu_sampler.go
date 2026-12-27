package nes

// 仕様: docs/spec/nes/apu.md

import "math"

// フィルタの遮断周波数。実機（NES）の DAC のあとの回路に合わせる（docs/spec/nes/apu.md の「ミキサー」）
const (
	highPassCutoff = 90.0    // Hz
	lowPassCutoff  = 14000.0 // Hz
)

// apuSampler は CPU サイクルごとのミキサーの出力を、指定したサンプルレートに間引く。
// 1 サンプルぶんの CPU サイクルの出力を平均し（平均がそのまま粗いアンチエイリアシングになる）、
// 1 次のハイパス（90 Hz）とローパス（14 kHz）を通す
type apuSampler struct {
	cyclesPerSample float64 // 1 サンプルあたりの CPU サイクル数（端数あり）

	sum      float64
	count    int
	position float64 // いまのサンプルの区切りまでの残りサイクル

	highPassAlpha float64
	highPassPrevX float64
	highPassPrevY float64
	lowPassAlpha  float64
	lowPassPrevY  float64

	samples []float32
}

// newAPUSampler は間引きを作る。cpuClock は CPU のクロック（Hz）、sampleRate は出力のサンプルレート（Hz）
func newAPUSampler(cpuClock float64, sampleRate int) *apuSampler {
	dt := 1.0 / float64(sampleRate)
	hpRC := 1.0 / (2 * math.Pi * highPassCutoff)
	lpRC := 1.0 / (2 * math.Pi * lowPassCutoff)
	s := &apuSampler{
		cyclesPerSample: cpuClock / float64(sampleRate),
		highPassAlpha:   hpRC / (hpRC + dt),
		lowPassAlpha:    dt / (lpRC + dt),
	}
	s.position = s.cyclesPerSample
	return s
}

// add は 1 CPU サイクルぶんのミキサーの出力を足す
func (s *apuSampler) add(v float32) {
	s.sum += float64(v)
	s.count++
	s.position--
	if s.position <= 0 {
		s.emit()
	}
}

// emit は 1 サンプルぶん足し終えたところで、平均してフィルタを通し、サンプルを 1 つ作る
func (s *apuSampler) emit() {
	s.position += s.cyclesPerSample

	x := s.sum / float64(s.count)
	s.sum = 0
	s.count = 0

	// 1 次のハイパス：y[n] = a × (y[n-1] + x[n] - x[n-1])
	hp := s.highPassAlpha * (s.highPassPrevY + x - s.highPassPrevX)
	s.highPassPrevX = x
	s.highPassPrevY = hp
	// 1 次のローパス：y[n] = y[n-1] + a × (x[n] - y[n-1])
	s.lowPassPrevY += s.lowPassAlpha * (hp - s.lowPassPrevY)

	s.samples = append(s.samples, float32(s.lowPassPrevY))
}

// len は溜まっているサンプル数
func (s *apuSampler) len() int {
	return len(s.samples)
}

// take は溜まったサンプルを返して空にする
func (s *apuSampler) take() []float32 {
	out := s.samples
	s.samples = make([]float32, 0, cap(out))
	return out
}
