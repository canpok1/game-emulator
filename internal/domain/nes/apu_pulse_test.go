package nes

import (
	"reflect"
	"testing"
)

// newTestPulse は、長さカウンタを有効にした矩形波を返す
func newTestPulse(onesComplement bool) *apuPulse {
	l := newAPULengthCounter()
	l.setEnabled(true)
	return newAPUPulse(onesComplement, l)
}

// pulseWaveform は、タイマーの周期 period（t）で、ステップ 0〜7 の出力を集める。
// 最初の clockTimer でタイマーが 0 から t に戻ってステップ 1 へ進み、そのあとは t + 1 回ごとに1つ進む
func pulseWaveform(p *apuPulse, period int) []byte {
	got := []byte{p.output()}
	p.clockTimer()
	for step := 1; step < 8; step++ {
		got = append(got, p.output())
		for i := 0; i <= period; i++ {
			p.clockTimer()
		}
	}
	return got
}

func TestAPUPulseWaveform(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		control byte // $4000：DDLC VVVV（音量固定 15、長さカウンタ停止）
		timer   int  // 11 ビットの周期
		want    []byte
	}{
		{
			name:    "when duty 0 (12.5%), output 0 1 0 0 0 0 0 0 pattern",
			control: 0x3F,
			timer:   8,
			want:    []byte{0, 15, 0, 0, 0, 0, 0, 0},
		},
		{
			name:    "when duty 1 (25%), output 0 1 1 0 0 0 0 0 pattern",
			control: 0x7F,
			timer:   8,
			want:    []byte{0, 15, 15, 0, 0, 0, 0, 0},
		},
		{
			name:    "when duty 2 (50%), output 0 1 1 1 1 0 0 0 pattern",
			control: 0xBF,
			timer:   8,
			want:    []byte{0, 15, 15, 15, 15, 0, 0, 0},
		},
		{
			name:    "when duty 3 (25% negated), output 1 0 0 1 1 1 1 1 pattern",
			control: 0xFF,
			timer:   8,
			want:    []byte{15, 0, 0, 15, 15, 15, 15, 15},
		},
		{
			// タイマーの周期が 8 未満なら無音
			name:    "when timer is less than 8, output 0",
			control: 0xBF,
			timer:   7,
			want:    []byte{0, 0, 0, 0, 0, 0, 0, 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := newTestPulse(true)
			p.writeControl(tt.control)
			p.writeTimerLow(byte(tt.timer))
			p.writeTimerHigh(byte(tt.timer>>8) | 0x08)
			got := pulseWaveform(p, tt.timer)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong waveform\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestAPUPulseOutputGate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		operate func(p *apuPulse)
		want    byte
	}{
		{
			// デューティ 3 のステップ 0 は 1 なので、書いた直後に音量が出る
			name: "when duty 3 at step 0 with constant volume 9, output 9",
			operate: func(p *apuPulse) {
				p.writeControl(0xF9)
				p.writeTimerLow(0x00)
				p.writeTimerHigh(0x09)
			},
			want: 9,
		},
		{
			// スイープが無効でも、目標の周期が $7FF を超えれば無音（周期 $400 をシフト 0 で足すと $800）
			name: "when sweep target exceeds 0x7FF, output 0 even if sweep is disabled",
			operate: func(p *apuPulse) {
				p.writeControl(0xF9)
				p.writeSweep(0x00)
				p.writeTimerLow(0x00)
				p.writeTimerHigh(0x0C)
			},
			want: 0,
		},
		{
			// 負方向なら目標は $7FF を超えないので鳴る
			name: "when sweep is negate, not muted by target",
			operate: func(p *apuPulse) {
				p.writeControl(0xF9)
				p.writeSweep(0x08)
				p.writeTimerLow(0x00)
				p.writeTimerHigh(0x0C)
			},
			want: 9,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := newTestPulse(true)
			tt.operate(p)
			if got := p.output(); got != tt.want {
				t.Errorf("wrong output\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// 長さカウンタは APU が持ち、矩形波には参照を渡す。長さカウンタが 0 になれば矩形波は無音になる
func TestAPUPulseLengthCounterGate(t *testing.T) {
	t.Parallel()

	l := newAPULengthCounter()
	l.setEnabled(true)
	p := newAPUPulse(true, l)
	p.writeControl(0xF9)
	p.writeTimerLow(0x00)
	p.writeTimerHigh(0x09)

	l.setEnabled(false)

	if got := p.output(); got != 0 {
		t.Errorf("wrong output when length counter is 0\nwant:%v\ngot :%v", 0, got)
	}
}

func TestAPUPulseSweep(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		onesComplement bool
		sweep          byte // $4001：EPPP NSSS
		timer          uint16
		halfFrames     int
		wantTimers     []uint16 // 半フレームごとの、駆動した直後のタイマーの周期
	}{
		{
			// 周期 P = 0 なら毎半フレーム更新する。0x100 + (0x100 >> 1) = 0x180
			name:           "when sweep up with shift 1, period increases by period >> 1",
			onesComplement: true,
			sweep:          0x81,
			timer:          0x100,
			halfFrames:     2,
			wantTimers:     []uint16{0x180, 0x240},
		},
		{
			// 矩形波 1 は 1 の補数：0x100 - 0x80 - 1 = 0x7F
			name:           "when pulse 1 sweeps down, use ones' complement",
			onesComplement: true,
			sweep:          0x89,
			timer:          0x100,
			halfFrames:     1,
			wantTimers:     []uint16{0x7F},
		},
		{
			// 矩形波 2 は 2 の補数：0x100 - 0x80 = 0x80
			name:           "when pulse 2 sweeps down, use two's complement",
			onesComplement: false,
			sweep:          0x89,
			timer:          0x100,
			halfFrames:     1,
			wantTimers:     []uint16{0x80},
		},
		{
			// シフト量が 0 なら周期は変わらない
			name:           "when shift is 0, period does not change",
			onesComplement: true,
			sweep:          0x88,
			timer:          0x100,
			halfFrames:     2,
			wantTimers:     []uint16{0x100, 0x100},
		},
		{
			// 分周器の周期 P = 1 なら、リロードの次は 1 回待ってから更新する（2 半フレームに 1 回）
			name:           "when divider period is 1, period changes every 2 half frames",
			onesComplement: false,
			sweep:          0x99,
			timer:          0x100,
			halfFrames:     4,
			wantTimers:     []uint16{0x80, 0x80, 0x40, 0x40},
		},
		{
			// 無効なら周期は変わらない
			name:           "when sweep is disabled, period does not change",
			onesComplement: true,
			sweep:          0x01,
			timer:          0x100,
			halfFrames:     1,
			wantTimers:     []uint16{0x100},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := newTestPulse(tt.onesComplement)
			p.writeControl(0xBF)
			p.writeTimerLow(byte(tt.timer))
			p.writeTimerHigh(byte(tt.timer >> 8))
			p.writeSweep(tt.sweep)
			var got []uint16
			for i := 0; i < tt.halfFrames; i++ {
				p.clockHalfFrame()
				got = append(got, p.timerPeriod)
			}
			if !reflect.DeepEqual(got, tt.wantTimers) {
				t.Errorf("wrong timer periods\nwant:%#v\ngot :%#v", tt.wantTimers, got)
			}
		})
	}
}

func TestAPUPulseclockQuarterFrame(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		control byte // $4000：DDLC VVVV（デューティ 2）
		clocks  int  // 四分フレームの回数
		want    byte
	}{
		{name: "when clocked once after restart, output decay level 15", control: 0x80, clocks: 1, want: 15},
		{name: "when clocked 3 times with V 0, output decay level 13", control: 0x80, clocks: 3, want: 13},
		{name: "when constant volume, output V regardless of clocks", control: 0x95, clocks: 3, want: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := newTestPulse(true)
			p.writeControl(tt.control)
			p.writeTimerLow(0x10)
			p.writeTimerHigh(0x08)
			// シーケンサをステップ 1（デューティ 2 で 1 を出す位置）へ進める
			p.clockTimer()
			for range tt.clocks {
				p.clockQuarterFrame()
			}
			if got := p.output(); got != tt.want {
				t.Errorf("wrong output\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
