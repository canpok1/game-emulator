package nes

import (
	"math"
	"testing"
)

func TestAPUSampler(t *testing.T) {
	t.Parallel()

	const (
		cpuClock   = 1789773.0
		sampleRate = 48000
	)

	tests := []struct {
		name string
		// input は CPU サイクル c の入力
		input       func(c int) float32
		cycles      int
		wantSamples int
		// check は出力のサンプルを確かめる
		check func(t *testing.T, samples []float32)
	}{
		{
			// 1 秒ぶんの CPU サイクルで、サンプルレートと同じ数のサンプルができる（端数は溜めて持ち越す）
			name:        "when 1 second of cycles is added, make sampleRate samples",
			input:       func(c int) float32 { return 0 },
			cycles:      int(cpuClock),
			wantSamples: sampleRate,
		},
		{
			// 直流はハイパスで消える。0.5 を入れ続けても、1 秒後にはほぼ 0 になる
			name:        "when constant input, high-pass filter removes DC",
			input:       func(c int) float32 { return 0.5 },
			cycles:      int(cpuClock),
			wantSamples: sampleRate,
			check: func(t *testing.T, samples []float32) {
				t.Helper()
				if last := samples[len(samples)-1]; math.Abs(float64(last)) > 0.001 {
					t.Errorf("wrong last sample\nwant:about 0\ngot :%v", last)
				}
			},
		},
		{
			// 440 Hz の矩形波を入れると、出力も 440 Hz（1 秒で 0 を上向きに 440 回またぐ）
			name: "when 440 Hz square wave, output keeps 440 Hz",
			input: func(c int) float32 {
				if int(float64(c)*440*2/cpuClock)%2 == 0 {
					return 0.25
				}
				return 0
			},
			cycles:      int(cpuClock),
			wantSamples: sampleRate,
			check: func(t *testing.T, samples []float32) {
				t.Helper()
				crossings := 0
				for i := 1; i < len(samples); i++ {
					if samples[i-1] < 0 && samples[i] >= 0 {
						crossings++
					}
				}
				if crossings < 438 || crossings > 442 {
					t.Errorf("wrong frequency\nwant:440 Hz\ngot :%v Hz", crossings)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := newAPUSampler(cpuClock, sampleRate)
			for c := 0; c < tt.cycles; c++ {
				s.add(tt.input(c))
			}
			samples := s.take()
			if len(samples) < tt.wantSamples-1 || len(samples) > tt.wantSamples+1 {
				t.Fatalf("wrong number of samples\nwant:%v\ngot :%v", tt.wantSamples, len(samples))
			}
			if tt.check != nil {
				tt.check(t, samples)
			}
			if s.len() != 0 {
				t.Errorf("wrong length after take\nwant:0\ngot :%v", s.len())
			}
		})
	}
}
