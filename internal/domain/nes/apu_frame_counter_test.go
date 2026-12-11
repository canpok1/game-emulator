package nes

import (
	"reflect"
	"testing"
)

// frameEvents は、フレームカウンタを進めたときに刻みが出た・割り込みフラグが立ったサイクル（1 始まり）
type frameEvents struct {
	quarter []int
	half    []int
	irq     []int // 割り込みフラグが下りている状態から立ったサイクル
}

// runFrameCounter は cycles サイクル進め、刻みとフラグが立ったサイクルを集める。
// 割り込みフラグは $4015 を読んだのと同じように、立ったら毎回下ろす
func runFrameCounter(f *apuFrameCounter, cycles int) frameEvents {
	var e frameEvents
	for c := 1; c <= cycles; c++ {
		clock := f.step()
		if clock.quarter {
			e.quarter = append(e.quarter, c)
		}
		if clock.half {
			e.half = append(e.half, c)
		}
		if f.irqRaised() {
			e.irq = append(e.irq, c)
			f.clearIRQFlag()
		}
	}
	return e
}

func TestAPUFrameCounter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		write  *byte // 進める前に $4017 へ書く値。nil なら書かない（電源投入時の状態）
		get    bool  // get サイクルで書いたか
		cycles int
		want   frameEvents
	}{
		{
			// 4 ステップのモード：1周 29,830 サイクル。29,828〜29,830 の3サイクル続けてフラグが立つ
			name:   "when power on (4-step, IRQ enabled), clock and set IRQ flag at 4-step timings",
			cycles: 29830 * 2,
			want: frameEvents{
				quarter: []int{7457, 14913, 22371, 29829, 29830 + 7457, 29830 + 14913, 29830 + 22371, 29830 + 29829},
				half:    []int{14913, 29829, 29830 + 14913, 29830 + 29829},
				irq:     []int{29828, 29829, 29830, 29830 + 29828, 29830 + 29829, 29830 + 29830},
			},
		},
		{
			// I = 1 ならフラグは立たない。刻みは同じ（書き込みが効く 3 サイクル後からステップを数え直す）
			name:   "when write 0x40 (4-step, IRQ inhibited), not set IRQ flag",
			write:  ptr(0x40),
			cycles: 3 + 29830,
			want: frameEvents{
				quarter: []int{3 + 7457, 3 + 14913, 3 + 22371, 3 + 29829},
				half:    []int{3 + 14913, 3 + 29829},
			},
		},
		{
			// get サイクルで書いたときは 4 サイクル後に効く
			name:   "when write 0x40 at get cycle, reset steps 4 cycles later",
			write:  ptr(0x40),
			get:    true,
			cycles: 4 + 14913,
			want: frameEvents{
				quarter: []int{4 + 7457, 4 + 14913},
				half:    []int{4 + 14913},
			},
		},
		{
			// 5 ステップのモード：1周 37,282 サイクル。書き込みが効いたときに1回駆動し、フラグは立たない
			name:   "when write 0x80 (5-step), clock immediately and never set IRQ flag",
			write:  ptr(0x80),
			cycles: 3 + 37282 + 7457,
			want: frameEvents{
				quarter: []int{3, 3 + 7457, 3 + 14913, 3 + 22371, 3 + 37281, 3 + 37282 + 7457},
				half:    []int{3, 3 + 14913, 3 + 37281},
			},
		},
		{
			// 5 ステップのモードも、get サイクルで書いたときは 4 サイクル後に効く
			name:   "when write 0x80 (5-step) at get cycle, clock 4 cycles later",
			write:  ptr(0x80),
			get:    true,
			cycles: 4 + 7457,
			want: frameEvents{
				quarter: []int{4, 4 + 7457},
				half:    []int{4},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newAPUFrameCounter()
			if tt.write != nil {
				f.write(*tt.write, tt.get)
			}
			got := runFrameCounter(f, tt.cycles)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong events\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestAPUFrameCounterIRQFlag(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		operate func(f *apuFrameCounter)
		want    bool
	}{
		{
			name: "when IRQ flag is set, it stays set until cleared",
			operate: func(f *apuFrameCounter) {
				for i := 0; i < 29828+100; i++ {
					f.step()
				}
			},
			want: true,
		},
		{
			name: "when IRQ flag is cleared, it is false",
			operate: func(f *apuFrameCounter) {
				for i := 0; i < 29828; i++ {
					f.step()
				}
				f.clearIRQFlag()
			},
			want: false,
		},
		{
			// I = 1 で書くと、書いた時点でフラグが下りる
			name: "when write 0x40 while IRQ flag is set, IRQ flag is cleared immediately",
			operate: func(f *apuFrameCounter) {
				for i := 0; i < 29828; i++ {
					f.step()
				}
				f.write(0x40, false)
			},
			want: false,
		},
		{
			// I = 0 で書いてもフラグは下りない
			name: "when write 0x00 while IRQ flag is set, IRQ flag stays set",
			operate: func(f *apuFrameCounter) {
				for i := 0; i < 29828; i++ {
					f.step()
				}
				f.write(0x00, false)
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := newAPUFrameCounter()
			tt.operate(f)
			if got := f.irqRaised(); got != tt.want {
				t.Errorf("wrong IRQ flag\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func ptr(v byte) *byte {
	return &v
}
