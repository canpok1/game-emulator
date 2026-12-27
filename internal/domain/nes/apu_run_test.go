package nes

import (
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
)

// stepByCycle は advance と同じ 1 CPU サイクルを、先送りせずに step で進める。
func stepByCycle(a *apu) {
	a.step()
	a.updateIRQ()
}

// checkSameAPU は 2 つの APU の状態と、作った音のサンプルが（1 ビットも違わずに）同じかを確かめる。違えば false を返す。
func checkSameAPU(t *testing.T, want, got *apu) bool {
	t.Helper()
	wantAudio, gotAudio := want.takeAudio(), got.takeAudio()
	if w, g := want.state(), got.state(); !reflect.DeepEqual(w, g) {
		t.Errorf("wrong state\nwant:%#v\ngot :%#v", w, g)
		return false
	}
	if want.dmc.timerReloaded != got.dmc.timerReloaded {
		t.Errorf("wrong DMC timer reloaded\nwant:%v\ngot :%v", want.dmc.timerReloaded, got.dmc.timerReloaded)
		return false
	}
	bits := func(samples []float32) []uint32 {
		b := make([]uint32, 0, len(samples))
		for _, v := range samples {
			b = append(b, math.Float32bits(v))
		}
		return b
	}
	if w, g := bits(wantAudio), bits(gotAudio); !slices.Equal(w, g) {
		t.Errorf("wrong audio samples\nwant:%v\ngot :%v", wantAudio, gotAudio)
		return false
	}
	return true
}

// TestAPUAdvance は、まとめて進めた結果が 1 サイクルずつ進めた結果と同じになるかを確かめる。
func TestAPUAdvance(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// setup はレジスタを乱数で書く前に書く値
		setup []apuWrite
		// addrs は乱数の値を書くレジスタ
		addrs []uint16
		// interval はレジスタを読み書きする間隔の最大（CPU サイクル）
		interval int
	}{
		{name: "when registers are not written, match cycle by cycle", interval: 200000},
		{name: "when 5-step mode runs without writes, match cycle by cycle", setup: []apuWrite{{addr: 0x4017, data: 0x80}}, interval: 200000},
		{
			name:     "when pulses are written, match cycle by cycle",
			setup:    []apuWrite{{addr: 0x4015, data: 0x03}},
			addrs:    []uint16{0x4000, 0x4001, 0x4002, 0x4003, 0x4004, 0x4005, 0x4006, 0x4007},
			interval: 5000,
		},
		{
			name:     "when triangle and noise are written, match cycle by cycle",
			setup:    []apuWrite{{addr: 0x4015, data: 0x0C}},
			addrs:    []uint16{0x4008, 0x400A, 0x400B, 0x400C, 0x400E, 0x400F},
			interval: 5000,
		},
		{
			name:     "when DMC plays, match cycle by cycle",
			setup:    []apuWrite{{addr: 0x4013, data: 0x01}, {addr: 0x4015, data: 0x10}},
			addrs:    []uint16{0x4010, 0x4011, 0x4015},
			interval: 3000,
		},
		{
			name:     "when all registers are accessed often, match cycle by cycle",
			setup:    []apuWrite{{addr: 0x4015, data: 0x1F}},
			addrs:    []uint16{0x4000, 0x4002, 0x4003, 0x4008, 0x400A, 0x400B, 0x400C, 0x400E, 0x400F, 0x4010, 0x4011, 0x4012, 0x4013, 0x4015, 0x4017},
			interval: 40,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			for seed := range uint64(4) {
				wantBus, gotBus := &fakeAPUBus{}, &fakeAPUBus{}
				want, got := newAPU(wantBus, testSampleRate), newAPU(gotBus, testSampleRate)
				for _, w := range tt.setup {
					want.writeRegister(w.addr, w.data)
					got.writeRegister(w.addr, w.data)
				}
				r := rand.New(rand.NewPCG(seed, 0))
				untilAccess, untilFill := r.IntN(tt.interval), 0
				for cycle := range 200000 {
					stepByCycle(want)
					got.advance()

					// CPU へ知らせるもの（割り込みの線・DMA の要求）は、先送りしていても毎サイクル同じ
					if !slices.Equal(wantBus.calls, gotBus.calls) {
						t.Fatalf("wrong IRQ line; seed: %d, cycle: %d\nwant:%v\ngot :%v", seed, cycle, wantBus.calls, gotBus.calls)
					}
					wantAddr, wantRequest := want.dmcRequest()
					gotAddr, gotRequest := got.dmcRequest()
					if wantAddr != gotAddr || wantRequest != gotRequest {
						t.Fatalf("wrong DMC request; seed: %d, cycle: %d\nwant:%#x, %v\ngot :%#x, %v", seed, cycle, wantAddr, wantRequest, gotAddr, gotRequest)
					}
					if want.cpuCycles() != got.cpuCycles() {
						t.Fatalf("wrong CPU cycles; seed: %d, cycle: %d\nwant:%v\ngot :%v", seed, cycle, want.cpuCycles(), got.cpuCycles())
					}
					if wantRequest && !want.dmc.oneCycleDMA {
						// DMA と同じく、要求から数サイクル遅れて渡す
						if untilFill++; untilFill >= 4 {
							untilFill = 0
							data := byte(r.Uint32())
							want.dmcFill(data)
							got.dmcFill(data)
						}
					}

					if untilAccess > 0 {
						untilAccess--
						continue
					}
					untilAccess = r.IntN(tt.interval)
					if len(tt.addrs) == 0 || r.IntN(8) == 0 {
						if w, g := want.readStatus(), got.readStatus(); w != g {
							t.Fatalf("wrong status; seed: %d, cycle: %d\nwant:%#v\ngot :%#v", seed, cycle, w, g)
						}
						continue
					}
					addr, data := tt.addrs[r.IntN(len(tt.addrs))], byte(r.Uint32())
					if addr == 0x4015 && r.IntN(4) != 0 {
						// 音が止まったままにならないよう、たいていは全チャンネルを有効にする
						data = 0x1F
					}
					want.writeRegister(addr, data)
					got.writeRegister(addr, data)
				}
				if !checkSameAPU(t, want, got) {
					t.Fatalf("APU differs; seed: %d", seed)
				}
			}
		})
	}
}

// TestAPUAdvanceAfterSetState は、状態を戻すと先送りしてよい長さを決め直すかを確かめる。
func TestAPUAdvanceAfterSetState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		remaining int // 戻す状態で、割り込みフラグが立つまでの残りのサイクル数
	}{
		{name: "when the loaded state is 1 cycle before frame IRQ, raise IRQ after 1 cycle", remaining: 1},
		{name: "when the loaded state is 100 cycles before frame IRQ, raise IRQ after 100 cycles", remaining: 100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			src := newAPU(&fakeAPUBus{}, 0)
			src.run(frameFourStepIRQ1Cycle - tt.remaining)
			b := &fakeAPUBus{}
			a := newAPU(b, 0)
			a.advance() // 次の割り込みまで長く先送りできるようにする
			a.setState(src.state())

			got := 0
			for len(b.calls) == 0 && got < frameFourStepIRQ1Cycle {
				a.advance()
				got++
			}
			checkEqual(t, "cycles to IRQ", tt.remaining, got)
		})
	}
}

func TestSkipTimer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		value       uint16
		period      uint16
		clocks      int
		wantNext    uint16
		wantReloads int
	}{
		{name: "when clocks do not pass 0, only decrease", value: 5, period: 10, clocks: 5, wantNext: 0, wantReloads: 0},
		{name: "when clocks pass 0 once, reload to period - 1", value: 5, period: 10, clocks: 6, wantNext: 9, wantReloads: 1},
		{name: "when clocks pass 0 many times, count every reload", value: 5, period: 10, clocks: 6 + 25, wantNext: 4, wantReloads: 3},
		{name: "when period is 1, reload every clock", value: 0, period: 1, clocks: 7, wantNext: 0, wantReloads: 7},
		{name: "when period is 0, wrap around 16 bits", value: 0, period: 0, clocks: 2, wantNext: 0xFFFE, wantReloads: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			next, reloads := skipTimer(tt.value, tt.period, tt.clocks)
			checkEqual(t, "next value", tt.wantNext, next)
			checkEqual(t, "reloads", tt.wantReloads, reloads)
		})
	}
}
