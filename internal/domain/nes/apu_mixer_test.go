package nes

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestAPUMix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                                 string
		pulse1, pulse2, triangle, noise, dmc byte
		want                                 float64
	}{
		{name: "when all channels are 0, return 0", want: 0},
		// pulse_table[30] = 95.52 / (8128 / 30 + 100)
		{name: "when both pulses are 15, return pulse_table[30]", pulse1: 15, pulse2: 15, want: 95.52 / (8128.0/30 + 100)},
		// tnd_table[3*15 + 2*15 + 127] = tnd_table[202]
		{name: "when triangle, noise and dmc are max, return tnd_table[202]", triangle: 15, noise: 15, dmc: 127, want: 163.67 / (24329.0/202 + 100)},
		{name: "when only pulse 2 is 15, return pulse_table[15]", pulse2: 15, want: 95.52 / (8128.0/15 + 100)},
		// noise は係数 2、dmc は係数 1
		{name: "when only noise is 15, return tnd_table[30]", noise: 15, want: 163.67 / (24329.0/30 + 100)},
		{name: "when only dmc is 127, return tnd_table[127]", dmc: 127, want: 163.67 / (24329.0/127 + 100)},
		{name: "when pulse 1 is 8 and triangle is 4, return pulse_table[8] + tnd_table[12]", pulse1: 8, triangle: 4, want: 95.52/(8128.0/8+100) + 163.67/(24329.0/12+100)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := mixAPU(tt.pulse1, tt.pulse2, tt.triangle, tt.noise, tt.dmc)
			if math.Abs(float64(got)-tt.want) > 1e-6 {
				t.Errorf("wrong output\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestAPUMixReuse は、出力が変わらないあいだ使い回す mix の値が、毎サイクル混ぜ直した値と同じかを確かめる。
func TestAPUMixReuse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// prepare は APU を鳴らす準備をする
		prepare func(a *apu)
	}{
		{name: "when registers are written at random, match the freshly mixed value", prepare: func(*apu) {}},
		{
			name: "when state is loaded after mixing, match the freshly mixed value",
			prepare: func(a *apu) {
				src := newAPU(&fakeAPUBus{}, 0)
				src.writeRegister(0x4011, 0x55)
				a.mix()
				a.setState(src.state())
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newAPU(&fakeAPUBus{}, 0)
			a.writeRegister(0x4015, 0x0F)
			tt.prepare(a)
			r := rand.New(rand.NewPCG(1, 2))
			for cycle := range 300000 {
				if cycle > 0 && r.IntN(500) == 0 {
					a.writeRegister(0x4000+uint16(r.IntN(0x14)), byte(r.Uint32()))
				}
				want := mixAPU(a.pulse1.output(), a.pulse2.output(), a.triangle.output(), a.noise.output(), a.dmc.output())
				if got := a.mix(); got != want {
					t.Fatalf("wrong mixed output; cycle: %d\nwant:%v\ngot :%v", cycle, want, got)
				}
				a.run(1)
			}
		})
	}
}
