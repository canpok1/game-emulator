package nes

import (
	"testing"
)

// newTestNoise は、長さカウンタを有効にし、音量固定 15・長さカウンタを読み込んだノイズを返す
func newTestNoise(period byte) *apuNoise {
	l := newAPULengthCounter()
	l.setEnabled(true)
	n := newAPUNoise(l)
	n.writeControl(0x3F)
	n.writePeriod(period)
	n.writeLength(0x08)
	return n
}

// noiseSequenceLength は、シフトレジスタを1つずつ進めて、出力（鳴る/鳴らない）の並びが何ステップで繰り返すかを返す。
// 周期 0（4 CPU サイクル）なので、clockTimer 4 回で1ステップ進む
func noiseSequenceLength(n *apuNoise, warmup int, max int) int {
	step := func() bool {
		for i := 0; i < 4; i++ {
			n.clockTimer()
		}
		return n.output() > 0
	}
	for i := 0; i < warmup; i++ {
		step()
	}
	var seq []bool
	for i := 0; i < max*2; i++ {
		seq = append(seq, step())
	}
	for p := 1; p <= max; p++ {
		ok := true
		for i := 0; i+p < len(seq); i++ {
			if seq[i] != seq[i+p] {
				ok = false
				break
			}
		}
		if ok {
			return p
		}
	}
	return 0
}

func TestAPUNoiseSequence(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		period byte // $400E
		want   int  // 繰り返しの長さ
	}{
		{
			// 帰還が bit 0 XOR bit 1 なら 32767 ステップで繰り返す
			name:   "when mode is clear, sequence repeats every 32767 steps",
			period: 0x00,
			want:   32767,
		},
		{
			// 帰還が bit 0 XOR bit 6 なら 93 ステップ（シフトレジスタが 1 から始まるとき）
			name:   "when mode is set, sequence repeats every 93 steps",
			period: 0x80,
			want:   93,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNoise(tt.period)
			if got := noiseSequenceLength(n, 100, 32767); got != tt.want {
				t.Errorf("wrong sequence length\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestAPUNoisePeriod(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		period byte // $400E の P
		want   int  // シフトレジスタが進む間隔（CPU サイクル）
	}{
		// docs/spec/nes/apu.md の「ノイズ」の周期表
		{name: "when P is 0, shift every 4 CPU cycles", period: 0x00, want: 4},
		{name: "when P is 1, shift every 8 CPU cycles", period: 0x01, want: 8},
		{name: "when P is 2, shift every 16 CPU cycles", period: 0x02, want: 16},
		{name: "when P is 3, shift every 32 CPU cycles", period: 0x03, want: 32},
		{name: "when P is 4, shift every 64 CPU cycles", period: 0x04, want: 64},
		{name: "when P is 5, shift every 96 CPU cycles", period: 0x05, want: 96},
		{name: "when P is 6, shift every 128 CPU cycles", period: 0x06, want: 128},
		{name: "when P is 7, shift every 160 CPU cycles", period: 0x07, want: 160},
		{name: "when P is 8, shift every 202 CPU cycles", period: 0x08, want: 202},
		{name: "when P is 9, shift every 254 CPU cycles", period: 0x09, want: 254},
		{name: "when P is 10, shift every 380 CPU cycles", period: 0x0A, want: 380},
		{name: "when P is 11, shift every 508 CPU cycles", period: 0x0B, want: 508},
		{name: "when P is 12, shift every 762 CPU cycles", period: 0x0C, want: 762},
		{name: "when P is 13, shift every 1016 CPU cycles", period: 0x0D, want: 1016},
		{name: "when P is 14, shift every 2034 CPU cycles", period: 0x0E, want: 2034},
		{name: "when P is 15, shift every 4068 CPU cycles", period: 0x0F, want: 4068},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNoise(tt.period)
			// シフトレジスタは 1 から始まり、bit 0 が 1 のあいだは無音。最初の clockTimer ですぐ進み 0x4000 になる（鳴る）。
			// そこから 14 回進むまで bit 0 は 0 のまま（鳴る）、15 回目で 1 になる（無音）
			n.clockTimer()
			if n.output() == 0 {
				t.Fatalf("wrong output after first shift\nwant:15\ngot :0")
			}
			cycles := 0
			for n.output() > 0 {
				n.clockTimer()
				cycles++
				if cycles > 14*tt.want+1 {
					t.Fatalf("wrong output after %v cycles\nwant:0\ngot :%v", cycles, n.output())
				}
			}
			if cycles != 14*tt.want {
				t.Errorf("wrong cycles until bit 0 becomes 1\nwant:%v (14 shifts x %v)\ngot :%v", 14*tt.want, tt.want, cycles)
			}
		})
	}
}

func TestAPUNoiseOutput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		disableLength bool // $4015 で無効にして長さカウンタを 0 にするか
		noShift       bool // シフトレジスタを進めない（電源投入時の 1 のまま）
		want          byte
	}{
		{
			// 電源投入時のシフトレジスタは 1 で、bit 0 が 1 なので無音
			name:    "when bit 0 is 1, output 0",
			noShift: true,
			want:    0,
		},
		{
			// シフトレジスタの bit 0 が 0 なら、エンベロープの音量を出す
			name:          "when bit 0 is 0 and length counter is nonzero, output volume",
			disableLength: false,
			want:          15,
		},
		{
			// 長さカウンタが 0 なら、シフトレジスタの bit 0 が 0 でも無音
			name:          "when length counter is 0, output 0",
			disableLength: true,
			want:          0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l := newAPULengthCounter()
			l.setEnabled(true)
			n := newAPUNoise(l)
			n.writeControl(0x3F)
			n.writeLength(0x08)
			if !tt.noShift {
				n.clockTimer() // 1 → 0x4000：bit 0 が 0
			}
			if tt.disableLength {
				l.setEnabled(false)
			}
			if got := n.output(); got != tt.want {
				t.Errorf("wrong output\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestAPUNoiseClockQuarterFrame(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		control byte // $400C：--LC VVVV
		clocks  int  // 四分フレームの回数
		want    byte
	}{
		{name: "when clocked once after restart, output decay level 15", control: 0x00, clocks: 1, want: 15},
		{name: "when clocked 3 times with V 0, output decay level 13", control: 0x00, clocks: 3, want: 13},
		{name: "when constant volume, output V regardless of clocks", control: 0x15, clocks: 3, want: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l := newAPULengthCounter()
			l.setEnabled(true)
			n := newAPUNoise(l)
			n.writeControl(tt.control)
			n.writeLength(0x08)
			// シフトレジスタを 1 回進めて bit 0 を 0 にする（電源投入時は 1 で無音）
			n.clockTimer()
			for range tt.clocks {
				n.clockQuarterFrame()
			}
			if got := n.output(); got != tt.want {
				t.Errorf("wrong output\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
