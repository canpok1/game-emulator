package gba

import "github.com/canpok1/game-emulator/internal/domain/machine"

// 仕様: docs/spec/gba/apu.md の「まとめて出す」

const (
	// mixScale は、音を足すときの大きさの細かさ（音量 8 段階 × 割合 4 段階を整数で計算するため）
	mixScale = 32
	// soundMax は、出せる音の大きさの上限（10 ビット）
	soundMax = 0x3FF
)

// sampler は、音の大きさを 1 サンプルのあいだで平均して、指定のサンプルレートのサンプルにする。
type sampler struct {
	// rate はサンプルレート。0 以下ならサンプルを作らない
	rate int
	// phase は、次のサンプルまでにたまった量（clockHz で 1 サンプル）
	phase int64
	// sumL・sumR は、いまのサンプルの、音の大きさ（mixScale 倍）× サイクル数の合計、cycles はそのサイクル数
	sumL, sumR, cycles int64
	samples            []machine.StereoSample
}

// remaining は、いまのサンプルが終わるまでのサイクル数を返す。
func (s *sampler) remaining() int64 {
	rate := int64(s.rate)
	return (clockHz - s.phase + rate - 1) / rate
}

// add は、cycles（remaining 以下）のあいだの音の合計を足す。サンプルが終わったら、bias を真ん中にして作る。
func (s *sampler) add(left, right, cycles, bias int64) {
	s.sumL += left
	s.sumR += right
	s.cycles += cycles
	s.phase += cycles * int64(s.rate)
	if s.phase < clockHz {
		return
	}
	s.phase -= clockHz
	s.samples = append(s.samples, machine.StereoSample{L: s.level(s.sumL, bias), R: s.level(s.sumR, bias)})
	s.sumL, s.sumR, s.cycles = 0, 0, 0
}

// level は、合計 sum を平均して −1〜1 にする。bias を足して 10 ビットからはみ出すぶんは切り、bias だけのときを 0 とする。
func (s *sampler) level(sum, bias int64) float32 {
	level := float32(sum) / float32(s.cycles*mixScale)
	low, high := float32(-bias), float32(soundMax-bias)
	return min(max(level, low), high) / soundBiasInitial
}

// take は、たまったサンプルを返して空にする。返すスライスは次の add で上書きされる。
func (s *sampler) take() []machine.StereoSample {
	out := s.samples
	s.samples = s.samples[:0]
	return out
}
