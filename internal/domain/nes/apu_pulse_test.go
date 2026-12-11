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

	tests := []struct {
		name          string
		disableLength bool // $4015 で無効にして長さカウンタを 0 にするか
		want          byte
	}{
		{name: "when length counter is nonzero, output volume", disableLength: false, want: 9},
		{name: "when length counter is 0, output 0", disableLength: true, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l := newAPULengthCounter()
			l.setEnabled(true)
			p := newAPUPulse(true, l)
			p.writeControl(0xF9)
			p.writeTimerLow(0x00)
			p.writeTimerHigh(0x09)
			if tt.disableLength {
				l.setEnabled(false)
			}
			if got := p.output(); got != tt.want {
				t.Errorf("wrong output\nwant:%v\ngot :%v", tt.want, got)
			}
		})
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
			// 目標の周期 $400 + $400 = $800 は $7FF を超えるので無音になり、周期は変わらない
			name:           "when sweep target exceeds 0x7FF, period does not change",
			onesComplement: true,
			sweep:          0x80,
			timer:          0x400,
			halfFrames:     1,
			wantTimers:     []uint16{0x400},
		},
		{
			// 周期が 8 未満なら無音になり、周期は変わらない
			name:           "when period is less than 8, period does not change",
			onesComplement: true,
			sweep:          0x81,
			timer:          0x007,
			halfFrames:     1,
			wantTimers:     []uint16{0x007},
		},
		{
			// 矩形波 1・シフト 1 の負方向：8 - 4 - 1 = 3。次は 3 < 8 で無音なので変わらない
			name:           "when sweeping down reaches below 8, stop changing period",
			onesComplement: true,
			sweep:          0x89,
			timer:          0x008,
			halfFrames:     2,
			wantTimers:     []uint16{0x003, 0x003},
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

func TestAPUPulseClockQuarterFrame(t *testing.T) {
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

func TestAPUPulseWriteRegisters(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		operate    func(p *apuPulse)
		wantPeriod uint16
		wantStep   byte
		wantVolume byte // エンベロープの音量
	}{
		{
			name: "when timer low and high are written, combine 11 bit period",
			operate: func(p *apuPulse) {
				p.writeTimerLow(0xAB)
				p.writeTimerHigh(0xFD) // 上位 3 ビットは 5
			},
			wantPeriod: 0x5AB,
		},
		{
			name: "when timer high is written, reset sequencer step and restart envelope",
			operate: func(p *apuPulse) {
				p.writeControl(0x80) // デューティ 2・エンベロープ
				p.writeTimerLow(0x10)
				p.writeTimerHigh(0x08)
				p.clockTimer() // ステップ 1
				for range 5 {
					p.clockQuarterFrame() // 減衰レベル 11
				}
				p.writeTimerHigh(0x08)
				p.clockQuarterFrame() // リスタートで 15
			},
			wantPeriod: 0x010,
			wantStep:   0,
			wantVolume: 15,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := newTestPulse(true)
			tt.operate(p)
			if p.timerPeriod != tt.wantPeriod {
				t.Errorf("wrong period\nwant:%#v\ngot :%#v", tt.wantPeriod, p.timerPeriod)
			}
			if p.step != tt.wantStep {
				t.Errorf("wrong step\nwant:%v\ngot :%v", tt.wantStep, p.step)
			}
			if got := p.envelope.output(); got != tt.wantVolume {
				t.Errorf("wrong volume\nwant:%v\ngot :%v", tt.wantVolume, got)
			}
		})
	}
}

// 長さカウンタの停止フラグは各チャンネルのレジスタの bit で決まる
func TestAPUChannelsLengthHalt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		write func(l *apuLengthCounter)
		want  byte // 長さカウンタを 10 にしてから半フレームを 2 回進めたあとの値
	}{
		{name: "when pulse control bit 5 is 1, halt length counter", write: func(l *apuLengthCounter) { newAPUPulse(true, l).writeControl(0x20) }, want: 10},
		{name: "when pulse control bit 5 is 0, decrement length counter", write: func(l *apuLengthCounter) { newAPUPulse(true, l).writeControl(0xDF) }, want: 8},
		{name: "when triangle linear counter bit 7 is 1, halt length counter", write: func(l *apuLengthCounter) { newAPUTriangle(l).writeLinearCounter(0x80) }, want: 10},
		{name: "when triangle linear counter bit 7 is 0, decrement length counter", write: func(l *apuLengthCounter) { newAPUTriangle(l).writeLinearCounter(0x7F) }, want: 8},
		{name: "when noise control bit 5 is 1, halt length counter", write: func(l *apuLengthCounter) { newAPUNoise(l).writeControl(0x20) }, want: 10},
		{name: "when noise control bit 5 is 0, decrement length counter", write: func(l *apuLengthCounter) { newAPUNoise(l).writeControl(0xDF) }, want: 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l := newAPULengthCounter()
			l.setEnabled(true)
			l.load(0x00)
			tt.write(l)
			l.clock()
			l.clock()
			if got := l.value(); got != tt.want {
				t.Errorf("wrong length counter\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
