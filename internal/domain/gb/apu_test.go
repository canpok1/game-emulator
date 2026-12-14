package gb

import (
	"math"
	"reflect"
	"testing"
)

// apuWrite は APU のレジスタへの 1 回の書き込み。
type apuWrite struct {
	addr uint16
	v    byte
}

// newTestAPU は電源投入後の APU に writes を順に書いたものを返す（サンプルは作らない）。
func newTestAPU(t *testing.T, writes []apuWrite) *apu {
	t.Helper()
	a := newAPU(0)
	for _, w := range writes {
		a.write(w.addr, w.v)
	}
	return a
}

// runAPU は APU を mCycles M サイクル進め、M サイクルごとの digital 出力を ch（1〜4）について返す。
func runAPU(a *apu, ch, mCycles int) []byte {
	out := make([]byte, mCycles)
	for i := range out {
		a.tick(true)
		switch ch {
		case 1:
			out[i] = a.ch1.output()
		case 2:
			out[i] = a.ch2.output()
		case 3:
			out[i] = a.ch3.output()
		default:
			out[i] = a.ch4.output()
		}
	}
	return out
}

// divEvents は DIV-APU を n 回進める。
func divEvents(a *apu, n int) {
	for range n {
		a.divEvent()
	}
}

func TestAPURegisters(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		writes []apuWrite
		addr   uint16
		want   byte
	}{
		{name: "when power on, NR52 reports power and CH1", addr: nr52Addr, want: 0xF1},
		{name: "when power on, NR11 reads duty only", addr: nr11Addr, want: 0xBF},
		{name: "when power on, NR50 is 0x77", addr: nr50Addr, want: 0x77},
		{name: "when reading NR13, return 0xFF (write-only)", writes: []apuWrite{{nr13Addr, 0x12}}, addr: nr13Addr, want: 0xFF},
		{name: "when NR14 length enable is written, read bit 6 only", writes: []apuWrite{{nr14Addr, 0x47}}, addr: nr14Addr, want: 0xFF},
		{name: "when NR32 is written, read level bits", writes: []apuWrite{{nr32Addr, 0x40}}, addr: nr32Addr, want: 0xDF},
		{name: "when NR43 is written, read it back", writes: []apuWrite{{nr43Addr, 0x5A}}, addr: nr43Addr, want: 0x5A},
		{name: "when reading unused $FF27, return 0xFF", addr: 0xFF27, want: 0xFF},
		{name: "when power off, NR52 reads 0x70", writes: []apuWrite{{nr52Addr, 0x00}}, addr: nr52Addr, want: 0x70},
		{name: "when power off, registers are cleared", writes: []apuWrite{{nr52Addr, 0x00}}, addr: nr50Addr, want: 0x00},
		{name: "when power off, writes are ignored", writes: []apuWrite{{nr52Addr, 0x00}, {nr12Addr, 0xF0}}, addr: nr12Addr, want: 0x00},
		{name: "when power off, wave RAM keeps and can be written", writes: []apuWrite{{0xFF30, 0x12}, {nr52Addr, 0x00}, {0xFF31, 0x34}}, addr: 0xFF31, want: 0x34},
		{name: "when power off and on, wave RAM keeps", writes: []apuWrite{{0xFF30, 0x12}, {nr52Addr, 0x00}, {nr52Addr, 0x80}}, addr: 0xFF30, want: 0x12},
		{name: "when DAC is turned off, channel stops", writes: []apuWrite{{nr12Addr, 0x07}}, addr: nr52Addr, want: 0xF0},
		{name: "when triggering with DAC off, channel stays off", writes: []apuWrite{{nr22Addr, 0x00}, {nr24Addr, 0x80}}, addr: nr52Addr, want: 0xF1},
		{name: "when triggering CH4 with DAC on, channel turns on", writes: []apuWrite{{nr42Addr, 0xF0}, {nr44Addr, 0x80}}, addr: nr52Addr, want: 0xF9},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestAPU(t, tt.writes)
			if got := a.read(tt.addr); got != tt.want {
				t.Errorf("wrong value of $%04X\nwant:$%02X\ngot :$%02X", tt.addr, tt.want, got)
			}
		})
	}
}

func TestAPULength(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		writes     []apuWrite
		retrigger  bool // 先に DIV-APU を 2 回進めて長さを切らし、トリガーし直す
		divs       int  // DIV-APU を進める回数（2 回で長さを 1 進める）
		wantActive bool
	}{
		{name: "when length 62 of 64 is used, still on after 1 clock", writes: []apuWrite{{nr22Addr, 0xF0}, {nr21Addr, 62}, {nr24Addr, 0xC0}}, divs: 2, wantActive: true},
		{name: "when length 62 of 64 is used, stop after 2 clocks", writes: []apuWrite{{nr22Addr, 0xF0}, {nr21Addr, 62}, {nr24Addr, 0xC0}}, divs: 4, wantActive: false},
		{name: "when length is not used, keep playing", writes: []apuWrite{{nr22Addr, 0xF0}, {nr21Addr, 63}, {nr24Addr, 0x80}}, divs: 16, wantActive: true},
		{name: "when length expired and retriggered, reload 64", writes: []apuWrite{{nr22Addr, 0xF0}, {nr21Addr, 63}, {nr24Addr, 0xC0}}, retrigger: true, divs: 2 * 63, wantActive: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestAPU(t, nil)
			// 次の DIV-APU が長さを進める回から始める
			a.divAPU = 0
			for _, w := range tt.writes {
				a.write(w.addr, w.v)
			}
			if tt.retrigger {
				divEvents(a, 2)
				a.write(nr24Addr, 0xC0)
			}
			divEvents(a, tt.divs)
			if a.ch2.active != tt.wantActive {
				t.Errorf("wrong CH2 active\nwant:%v\ngot :%v", tt.wantActive, a.ch2.active)
			}
		})
	}
}

func TestAPULengthExtraClock(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		divAPU     byte
		writes     []apuWrite
		wantRemain int
		wantActive bool
	}{
		{name: "when next step clocks length, enabling length does not clock", divAPU: 0, writes: []apuWrite{{nr21Addr, 62}, {nr24Addr, 0x40}}, wantRemain: 2, wantActive: true},
		{name: "when next step does not clock length, enabling length clocks once", divAPU: 1, writes: []apuWrite{{nr21Addr, 62}, {nr24Addr, 0x40}}, wantRemain: 1, wantActive: true},
		{name: "when extra clock reaches 0 without trigger, channel stops", divAPU: 1, writes: []apuWrite{{nr21Addr, 63}, {nr24Addr, 0x40}}, wantRemain: 0, wantActive: false},
		{name: "when triggering with expired length on such step, reload 63", divAPU: 1, writes: []apuWrite{{nr21Addr, 63}, {nr24Addr, 0xC0}}, wantRemain: 63, wantActive: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestAPU(t, []apuWrite{{nr22Addr, 0xF0}, {nr24Addr, 0x80}})
			a.divAPU = tt.divAPU
			for _, w := range tt.writes {
				a.write(w.addr, w.v)
			}
			if a.ch2.length.remain != tt.wantRemain || a.ch2.active != tt.wantActive {
				t.Errorf("wrong CH2 length\nwant:remain %d, active %v\ngot :remain %d, active %v", tt.wantRemain, tt.wantActive, a.ch2.length.remain, a.ch2.active)
			}
		})
	}
}

func TestAPUEnvelope(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		nr22       byte
		envClocks  int // エンベロープを進める回数（DIV-APU 8 回ごと）
		wantVolume byte
	}{
		{name: "when pace is 1 and decreasing, lower by 1 per clock", nr22: 0xA1, envClocks: 3, wantVolume: 7},
		{name: "when pace is 2 and increasing, raise by 1 per 2 clocks", nr22: 0x2A, envClocks: 4, wantVolume: 4},
		{name: "when volume reaches 0, stay 0", nr22: 0x21, envClocks: 5, wantVolume: 0},
		{name: "when volume reaches 15, stay 15", nr22: 0xE9, envClocks: 5, wantVolume: 15},
		{name: "when pace is 0, do not change", nr22: 0x58, envClocks: 16, wantVolume: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestAPU(t, nil)
			a.divAPU = 0 // 次の DIV-APU はエンベロープを進めない回
			a.write(nr22Addr, tt.nr22)
			a.write(nr24Addr, 0x80)
			divEvents(a, 8*tt.envClocks-1) // エンベロープは divAPU が 7 になる回に進む
			if a.ch2.envelope.volume != tt.wantVolume {
				t.Errorf("wrong volume\nwant:%d\ngot :%d", tt.wantVolume, a.ch2.envelope.volume)
			}
		})
	}
}

func TestAPUSweep(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		nr10       byte
		period     uint16
		sweeps     int        // スイープを進める回数（DIV-APU 4 回ごと）
		after      []apuWrite // スイープのあとに書く
		wantPeriod uint16
		wantActive bool
	}{
		{name: "when increasing by 1/2 each time, update period", nr10: 0x11, period: 0x100, sweeps: 2, wantPeriod: 0x240, wantActive: true},
		{name: "when decreasing by 1/4, update period", nr10: 0x1A, period: 0x400, sweeps: 1, wantPeriod: 0x300, wantActive: true},
		{name: "when trigger check overflows, stop at once", nr10: 0x11, period: 0x700, sweeps: 0, wantPeriod: 0x700, wantActive: false},
		{name: "when the next sweep would overflow, stop after writing", nr10: 0x11, period: 0x500, sweeps: 1, wantPeriod: 0x780, wantActive: false},
		{name: "when pace is 0, do not change period", nr10: 0x01, period: 0x100, sweeps: 4, wantPeriod: 0x100, wantActive: true},
		{name: "when direction becomes up after decreasing, stop", nr10: 0x1A, period: 0x400, sweeps: 1, after: []apuWrite{{nr10Addr, 0x12}}, wantPeriod: 0x300, wantActive: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestAPU(t, nil)
			a.divAPU = 0
			a.write(nr10Addr, tt.nr10)
			a.write(nr12Addr, 0xF0)
			a.write(nr13Addr, byte(tt.period))
			a.write(nr14Addr, 0x80|byte(tt.period>>8))
			divEvents(a, 4*tt.sweeps)
			for _, w := range tt.after {
				a.write(w.addr, w.v)
			}
			if a.ch1.period != tt.wantPeriod || a.ch1.active != tt.wantActive {
				t.Errorf("wrong CH1\nwant:period $%03X, active %v\ngot :period $%03X, active %v", tt.wantPeriod, tt.wantActive, a.ch1.period, a.ch1.active)
			}
		})
	}
}

func TestAPUPulseWaveform(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		nr21 byte
		want []byte // 1 歩 2 M サイクル（周期の値 $7FE）で、トリガーから 18 M サイクルの出力
	}{
		// トリガーから 2 M サイクルで 1 歩目に進む（電源を入れて最初の 0 歩目は 0 を出す）
		{name: "when duty is 12.5%, output one step of 8", nr21: 0x00, want: []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 15, 15, 0, 0, 0}},
		{name: "when duty is 50%, output four steps of 8", nr21: 0x80, want: []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 15, 15, 15, 15, 15, 15, 15, 15, 0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestAPU(t, []apuWrite{{nr21Addr, tt.nr21}, {nr22Addr, 0xF0}, {nr23Addr, 0xFE}, {nr24Addr, 0x87}})
			if got := runAPU(a, 2, len(tt.want)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong output\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestAPUWave(t *testing.T) {
	t.Parallel()

	ram := []apuWrite{{0xFF30, 0x12}, {0xFF31, 0x34}, {0xFF32, 0x56}}
	tests := []struct {
		name string
		nr32 byte
		want []byte // 1 サンプル 1 M サイクル（周期の値 $7FE）
	}{
		{name: "when level is 100%, start from sample 1", nr32: 0x20, want: []byte{2, 3, 4, 5, 6}},
		{name: "when level is 50%, shift right once", nr32: 0x40, want: []byte{1, 1, 2, 2, 3}},
		{name: "when level is 0%, output 0", nr32: 0x00, want: []byte{0, 0, 0, 0, 0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			writes := append(append([]apuWrite{}, ram...), apuWrite{nr30Addr, 0x80}, apuWrite{nr32Addr, tt.nr32}, apuWrite{nr33Addr, 0xFE}, apuWrite{nr34Addr, 0x87})
			a := newTestAPU(t, writes)
			if got := runAPU(a, 3, len(tt.want)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong output\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestAPUWaveRAMWhilePlaying(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		period uint16 // 周期の値。$7FF は毎 M サイクル 2 回読む、$7F0 は 8 M サイクルに 1 回
		ticks  int
		want   byte
	}{
		{name: "when CH3 read in this cycle, return the byte it read", period: 0x7FF, ticks: 1, want: 0x34},
		{name: "when CH3 did not read in this cycle, return 0xFF", period: 0x7F0, ticks: 1, want: 0xFF},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestAPU(t, []apuWrite{{0xFF30, 0x12}, {0xFF31, 0x34}, {nr30Addr, 0x80}, {nr33Addr, byte(tt.period)}, {nr34Addr, 0x80 | byte(tt.period>>8)}})
			for range tt.ticks {
				a.tick(true)
			}
			// $7FF なら 1 M サイクルでサンプル 1・2 を読む（バイト 1）
			if got := a.read(0xFF3F); got != tt.want {
				t.Errorf("wrong wave RAM read\nwant:$%02X\ngot :$%02X", tt.want, got)
			}
		})
	}
}

func TestAPUNoise(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		nr43 byte
		want []byte // 分周 0（2 M サイクルに 1 回）の出力
	}{
		// LFSR は 0 から。bit 0 と bit 1 が同じなので bit 15 に 1 が入り、ずらすと bit 14。16 回目に初めて 1 が押し出される（32 M サイクル目）
		{name: "when 15-bit, first 1 is shifted out at 16th clock", nr43: 0x00, want: append(make([]byte, 31), 15)},
		// 7 ビットのときは bit 7 にも入る（ずらすと bit 6）ので 8 回目に 1 が押し出される
		{name: "when 7-bit, first 1 is shifted out at 8th clock", nr43: 0x08, want: append(make([]byte, 15), 15)},
		{name: "when shift is 14, never clock", nr43: 0xE0, want: make([]byte, 40)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestAPU(t, []apuWrite{{nr42Addr, 0xF0}, {nr43Addr, tt.nr43}, {nr44Addr, 0x80}})
			if got := runAPU(a, 4, len(tt.want)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong output\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestDIVAPUFromTimer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		counter uint16 // 始めのシステムカウンタ
		write   bool   // DIV に書く
		ticks   int
		want    byte // DIV-APU のカウンタ
	}{
		{name: "when DIV bit 4 falls by counting, advance", counter: 0x07FF, ticks: 1, want: 1},
		{name: "when DIV bit 4 rises, do not advance", counter: 0x03FF, ticks: 1, want: 0},
		{name: "when writing DIV with bit 4 set, advance", counter: 0x0400, write: true, want: 1},
		{name: "when writing DIV with bit 4 clear, do not advance", counter: 0x0200, write: true, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, modelDMG)
			b.timer.counter = tt.counter
			b.apu.divAPU = 0
			if tt.write {
				b.write(divAddr, 0)
			}
			for range tt.ticks {
				b.tick()
			}
			if b.apu.divAPU != tt.want {
				t.Errorf("wrong DIV-APU\nwant:%d\ngot :%d", tt.want, b.apu.divAPU)
			}
		})
	}
}

func TestAPUSampler(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		writes []apuWrite
		frames int
		// 最後のフレームのサンプルの絶対値の最大（ピーク）が wantPeakMin〜wantPeakMax か
		wantPeakMin float64
		wantPeakMax float64
	}{
		// 電源投入時は CH1 の DAC が入っていて音量 0（直流）なので、ハイパスフィルタで 0 に近づく
		{name: "when only DC, high-pass filter pulls it to 0", frames: 60, wantPeakMax: 0.001},
		{name: "when all DACs are off, output 0", writes: []apuWrite{{nr12Addr, 0x00}}, frames: 1, wantPeakMax: 0},
		{name: "when a tone is playing, output is not silent", writes: []apuWrite{{nr21Addr, 0x80}, {nr22Addr, 0xF0}, {nr23Addr, 0x00}, {nr24Addr, 0x87}}, frames: 2, wantPeakMin: 0.1, wantPeakMax: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newAPU(48000)
			for _, w := range tt.writes {
				a.write(w.addr, w.v)
			}
			var peak float64
			for range tt.frames {
				for range mCyclesPerFrame {
					a.tick(true)
				}
				peak = 0
				for _, s := range a.sampler.take() {
					peak = max(peak, math.Abs(float64(s.L)), math.Abs(float64(s.R)))
				}
			}
			if peak > tt.wantPeakMax || peak < tt.wantPeakMin {
				t.Errorf("wrong peak\nwant:%v to %v\ngot :%v", tt.wantPeakMin, tt.wantPeakMax, peak)
			}
		})
	}
}

func TestAPUToneFrequency(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		writes []apuWrite
		want   int // 1 秒のサンプルで、負から 0 以上に変わった回数
	}{
		// 131072 ÷ (2048 − 1750) = 439.8 Hz
		{name: "when CH2 period is 1750, play about 440 Hz", writes: []apuWrite{{nr21Addr, 0x80}, {nr22Addr, 0xF0}, {nr23Addr, 0xD6}, {nr24Addr, 0x86}}, want: 440},
		// 65536 ÷ (2048 − 1899) = 439.8 Hz（波形 RAM は前半 0・後半 15 の矩形）
		{name: "when CH3 period is 1899, play about 440 Hz", writes: []apuWrite{
			{0xFF38, 0xFF}, {0xFF39, 0xFF}, {0xFF3A, 0xFF}, {0xFF3B, 0xFF}, {0xFF3C, 0xFF}, {0xFF3D, 0xFF}, {0xFF3E, 0xFF}, {0xFF3F, 0xFF},
			{nr30Addr, 0x80}, {nr32Addr, 0x20}, {nr33Addr, 0x6B}, {nr34Addr, 0x87},
		}, want: 440},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newAPU(48000)
			a.write(nr12Addr, 0x00) // 電源投入時の CH1 を切る
			for _, w := range tt.writes {
				a.write(w.addr, w.v)
			}
			for range clockHz / dotsPerMCycle {
				a.tick(true)
			}
			samples := a.sampler.take()
			crossings := 0
			for i := 1; i < len(samples); i++ {
				if samples[i-1].L < 0 && samples[i].L >= 0 {
					crossings++
				}
			}
			if d := crossings - tt.want; d < -2 || d > 2 {
				t.Errorf("wrong frequency\nwant:%d Hz (±2)\ngot :%d Hz", tt.want, crossings)
			}
		})
	}
}

func TestAPUMix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		writes    []apuWrite
		wantLeft  float64
		wantRight float64
		wantDAC   bool
	}{
		// CH1（DAC だけ入って止まっている）は 0 を出し、DAC で +1 になる。NR50 は 0（左右とも 1 倍）
		{name: "when CH1 goes left only, add it to left", writes: []apuWrite{{nr51Addr, 0x10}, {nr50Addr, 0x00}}, wantLeft: 1, wantRight: 0, wantDAC: true},
		{name: "when CH1 goes right only, add it to right", writes: []apuWrite{{nr51Addr, 0x01}, {nr50Addr, 0x00}}, wantLeft: 0, wantRight: 1, wantDAC: true},
		{name: "when NR50 is left 7 and right 3, multiply by 8 and 4", writes: []apuWrite{{nr51Addr, 0x11}, {nr50Addr, 0x73}}, wantLeft: 8, wantRight: 4, wantDAC: true},
		// CH2 を音量 15 で鳴らし、波形の 1 の歩（デジタル 15）を出すと −1
		{name: "when CH2 outputs 15, DAC gives -1", writes: []apuWrite{{nr12Addr, 0x00}, {nr51Addr, 0x22}, {nr50Addr, 0x00}, {nr21Addr, 0xC0}, {nr22Addr, 0xF0}, {nr24Addr, 0x80}}, wantLeft: -1, wantRight: -1, wantDAC: true},
		{name: "when all DACs are off, output 0 and no DAC", writes: []apuWrite{{nr12Addr, 0x00}}, wantLeft: 0, wantRight: 0, wantDAC: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestAPU(t, tt.writes)
			if tt.writes[len(tt.writes)-1].addr == nr24Addr {
				// 電源を入れて最初の 0 歩目は 0 を出すので、75% の 1 の歩（1 歩目）まで進める
				a.ch2.step, a.ch2.silent = 1, false
			}
			left, right, dac := a.mix()
			if left != tt.wantLeft || right != tt.wantRight || dac != tt.wantDAC {
				t.Errorf("wrong mix\nwant:L %v, R %v, DAC %v\ngot :L %v, R %v, DAC %v", tt.wantLeft, tt.wantRight, tt.wantDAC, left, right, dac)
			}
		})
	}
}

func TestAPULengthWhilePoweredOff(t *testing.T) {
	t.Parallel()

	a := newTestAPU(t, []apuWrite{{nr52Addr, 0x00}, {nr21Addr, 0xC0 | 60}, {nr52Addr, 0x80}})
	want := apuLength{max: 64, remain: 4}
	if a.ch2.length != want || a.ch2.duty != 0 {
		t.Errorf("wrong CH2 after writing length while powered off\nwant:%#v, duty 0\ngot :%#v, duty %d", want, a.ch2.length, a.ch2.duty)
	}
}

func TestAPUEnvelopeTriggerExtra(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		divAPU    byte
		wantTimer byte
	}{
		{name: "when next step clocks envelope, timer is one more", divAPU: 6, wantTimer: 4},
		{name: "when next step does not clock envelope, timer is the pace", divAPU: 5, wantTimer: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestAPU(t, nil)
			a.divAPU = tt.divAPU
			a.write(nr22Addr, 0xF3)
			a.write(nr24Addr, 0x80)
			if a.ch2.envelope.timer != tt.wantTimer {
				t.Errorf("wrong envelope timer\nwant:%d\ngot :%d", tt.wantTimer, a.ch2.envelope.timer)
			}
		})
	}
}

func TestAPUWaveControl(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		writes     []apuWrite
		wantActive bool
		wantRAM0   byte
	}{
		{name: "when NR30 turns DAC off, CH3 stops", writes: []apuWrite{{nr30Addr, 0x80}, {nr34Addr, 0x80}, {nr30Addr, 0x00}}, wantActive: false},
		{name: "when CH3 is not playing, CPU writes wave RAM", writes: []apuWrite{{0xFF30, 0xAB}}, wantActive: false, wantRAM0: 0xAB},
		{name: "when CH3 is playing and did not read this cycle, CPU write is ignored", writes: []apuWrite{{nr30Addr, 0x80}, {nr33Addr, 0x00}, {nr34Addr, 0x80}, {0xFF30, 0xAB}}, wantActive: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestAPU(t, tt.writes)
			if a.ch3.active != tt.wantActive || a.ch3.ram[0] != tt.wantRAM0 {
				t.Errorf("wrong CH3\nwant:active %v, RAM[0] $%02X\ngot :active %v, RAM[0] $%02X", tt.wantActive, tt.wantRAM0, a.ch3.active, a.ch3.ram[0])
			}
		})
	}
}

func TestBusAPU(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		writes []apuWrite
		ticks  int
		addr   uint16
		peek   bool // MemoryReader と同じ peek で読む
		want   byte
	}{
		{name: "when reading NR52 through bus, return power-on value", addr: nr52Addr, want: 0xF1},
		{name: "when writing NR50 through bus, read it back", writes: []apuWrite{{nr50Addr, 0x35}}, addr: nr50Addr, want: 0x35},
		{name: "when reading unused $FF15 through bus, return 0xFF", addr: 0xFF15, want: 0xFF},
		{name: "when CH3 is playing, CPU reads 0xFF from wave RAM", writes: []apuWrite{{0xFF30, 0x12}, {nr30Addr, 0x80}, {nr34Addr, 0x80}}, ticks: 1, addr: 0xFF30, want: 0xFF},
		{name: "when CH3 is playing, peek returns wave RAM contents", writes: []apuWrite{{0xFF30, 0x12}, {nr30Addr, 0x80}, {nr34Addr, 0x80}}, ticks: 1, addr: 0xFF30, peek: true, want: 0x12},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, modelDMG)
			for _, w := range tt.writes {
				b.write(w.addr, w.v)
			}
			for range tt.ticks {
				b.tick()
			}
			got := b.read(tt.addr)
			if tt.peek {
				got = b.peek(tt.addr)
			}
			if got != tt.want {
				t.Errorf("wrong value of $%04X\nwant:$%02X\ngot :$%02X", tt.addr, tt.want, got)
			}
		})
	}
}

func TestAPUWhileStopped(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		stopped     bool
		wantSamples int  // 1 秒と 1 M サイクルで 48000 サンプル
		wantMoved   bool // CH2 の周期のカウンタが進んだか
	}{
		{name: "when running, channels move and samples are made", stopped: false, wantSamples: 48000, wantMoved: true},
		{name: "when stopped, channels stay but samples are still made", stopped: true, wantSamples: 48000, wantMoved: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 48000, modelDMG)
			for _, w := range []apuWrite{{nr22Addr, 0xF0}, {nr23Addr, 0x00}, {nr24Addr, 0x80}} {
				b.write(w.addr, w.v)
			}
			b.stopped = tt.stopped
			timer := b.apu.ch2.timer
			// 1 秒（周期の値 0 では波形がちょうど 64 周してカウンタが戻る）より 1 M サイクル多く進める
			for range clockHz/dotsPerMCycle + 1 {
				b.tick()
			}
			if got := len(b.apu.sampler.take()); got != tt.wantSamples {
				t.Errorf("wrong number of samples\nwant:%d\ngot :%d", tt.wantSamples, got)
			}
			if moved := b.apu.ch2.timer != timer || b.apu.ch2.step != 0; moved != tt.wantMoved {
				t.Errorf("wrong CH2 movement\nwant:%v\ngot :%v", tt.wantMoved, moved)
			}
		})
	}
}
