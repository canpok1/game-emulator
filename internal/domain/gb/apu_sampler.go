package gb

// 仕様: docs/spec/gb/apu.md の「DAC とミキサー」

import (
	"math"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

const (
	// apuHighPassCharge は、DMG のハイパスフィルタのコンデンサの係数（1 ドット = 4194304 Hz ごと。Audio Details の Obscure Behavior）。
	apuHighPassCharge = 0.999958
	// apuMixMax はミキサーの出力の最大（4 チャンネル × 音量 8 倍）。サンプルはこれで割って −1〜1 にする。
	apuMixMax = 32
)

// apuSampler は M サイクルごとのミキサーの出力を、指定したサンプルレートに間引く。
// 1 サンプルぶんの M サイクルの出力を平均し（平均がそのまま粗いアンチエイリアシングになる）、左右それぞれハイパスフィルタを通す。
//
// サンプル数は整数で数える（M サイクルごとに dotsPerMCycle × sampleRate を足し、clockHz を超えたら 1 サンプル）。
// 同じ M サイクル数からはいつも同じ数のサンプルができる。
type apuSampler struct {
	rate   int
	phase  int // 次のサンプルまでに貯めた量（clockHz で 1 サンプル）
	sumL   float64
	sumR   float64
	count  int
	anyDAC bool    // このサンプルの M サイクルのどこかで DAC が入っていた
	charge float64 // サンプルごとのコンデンサの係数（apuHighPassCharge の 4194304 ÷ sampleRate 乗）
	capL   float64
	capR   float64

	samples []machine.StereoSample
}

// newAPUSampler は sampleRate で間引く apuSampler を作る。
func newAPUSampler(sampleRate int) *apuSampler {
	return &apuSampler{
		rate:   sampleRate,
		charge: math.Pow(apuHighPassCharge, float64(clockHz)/float64(sampleRate)),
	}
}

// add は 1 M サイクルぶんのミキサーの出力（apu.mix の戻り値）を足す。
func (s *apuSampler) add(left, right float64, anyDAC bool) {
	s.sumL += left
	s.sumR += right
	s.anyDAC = s.anyDAC || anyDAC
	s.count++
	s.phase += dotsPerMCycle * s.rate
	if s.phase < clockHz {
		return
	}
	s.phase -= clockHz
	l := s.sumL / float64(s.count)
	r := s.sumR / float64(s.count)
	dac := s.anyDAC
	s.sumL, s.sumR, s.count, s.anyDAC = 0, 0, 0, false
	// DAC が 1 つも入っていなければ出力は 0（コンデンサもそのまま）
	var out machine.StereoSample
	if dac {
		out.L = s.highPass(l, &s.capL)
		out.R = s.highPass(r, &s.capR)
	}
	s.samples = append(s.samples, out)
}

// highPass は in をハイパスフィルタに通し、−1〜1 にしたサンプルを返す。capacitor はその側のコンデンサ。
func (s *apuSampler) highPass(in float64, capacitor *float64) float32 {
	out := in - *capacitor
	*capacitor = in - out*s.charge
	return float32(max(-1, min(1, out/apuMixMax)))
}

// take は溜まったサンプルを返して空にする。返すスライスは次の take のあとの add で上書きする（machine.Output と同じ）。
func (s *apuSampler) take() []machine.StereoSample {
	out := s.samples
	s.samples = s.samples[:0]
	return out
}
