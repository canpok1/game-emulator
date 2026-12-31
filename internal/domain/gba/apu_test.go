package gba

import (
	"slices"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

const (
	// testRate は、16 サイクルで 1 サンプルになるサンプルレート。いちばん高い矩形波でも、波の形の 1 つぶんが 1 サンプルになる
	testRate         = clockHz / testSampleCycles
	testSampleCycles = 16
	// testSoundOn は、SOUNDCNT_X で音を動かす値、testVolumeMax は、SOUNDCNT_L で全部を最大の音量にする値
	testSoundOn   = 0x80
	testVolumeMax = 0xFF77
	// testFrequency は、波の形が 16 サイクルで 1 つ進む周波数
	testFrequency = 0x7FF
	// testLength は、長さを使う設定で鳴らし始める値
	testLength = soundTrigger | soundUseLength
)

// newTestSound は、チャンネル 1〜4 を最大の音量で左右に出す設定にして、writes を書いた bus を作る。CPU は動かさず、advance で進める。
func newTestSound(writes ...memoryWrite) *bus {
	b := newGBA(&cartridge{rom: newTestROM()}, testRate).bus
	b.clk.now += testSampleCycles - b.clk.now%testSampleCycles // サンプルの始まりにそろえる
	b.apu.takeSamples(b.clk.now)
	b.writeAll([]memoryWrite{{0x04000084, testSoundOn}, {0x04000080, testVolumeMax}, {0x04000082, 2}})
	b.writeAll(writes)
	return b
}

// allChannels は、チャンネル 1〜4 を鳴らす書き込みを返す。鳴らし始めの大きさは、1・2 が 120、3・4 が −120。
func allChannels() []memoryWrite {
	return []memoryWrite{
		{0x04000062, 0xF000}, {0x04000064, soundTrigger},
		{0x04000068, 0xF000}, {0x0400006C, soundTrigger},
		{0x04000070, wavePlay}, {0x04000072, 1 << 13}, {0x04000074, soundTrigger},
		{0x04000078, 0xF000}, {0x0400007C, soundTrigger | 7},
	}
}

// levels は、samples の左の音の大きさを、10 ビットの単位で返す。
func levels(samples []machine.StereoSample) []int {
	out := make([]int, len(samples))
	for i, s := range samples {
		out[i] = int(s.L * soundBiasInitial)
	}
	return out
}

// play は、n サンプルぶん進めて、音の大きさを返す。
func (b *bus) play(n int64) []int {
	b.advance(n * testSampleCycles)
	return levels(b.apu.takeSamples(b.clk.now))
}

// TestAPURegister は、音のレジスタに全部のビットを書いて、読める値を確かめる。
func TestAPURegister(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		addr uint32
		want uint32
	}{
		{"when SOUND1CNT_L, sweep bits", 0x04000060, 0x007F},
		{"when SOUND1CNT_H, no length", 0x04000062, 0xFFC0},
		{"when SOUND1CNT_X, only length flag", 0x04000064, 0x4000},
		{"when unused, 0", 0x04000066, 0},
		{"when SOUND2CNT_L, no length", 0x04000068, 0xFFC0},
		{"when SOUND2CNT_H, only length flag", 0x0400006C, 0x4000},
		{"when SOUND3CNT_L, bank and play bits", 0x04000070, 0x00E0},
		{"when SOUND3CNT_H, no length", 0x04000072, 0xE000},
		{"when SOUND3CNT_X, only length flag", 0x04000074, 0x4000},
		{"when SOUND4CNT_L, no length", 0x04000078, 0xFF00},
		{"when SOUND4CNT_H, no trigger", 0x0400007C, 0x40FF},
		{"when SOUNDCNT_L, volumes and routes", 0x04000080, 0xFF77},
		{"when SOUNDCNT_H, no reset", 0x04000082, 0x770F},
		{"when SOUNDCNT_X, channels are read only", 0x04000084, 0x0080},
		{"when SOUNDBIAS, level and resolution", 0x04000088, 0xC3FE},
		{"when wave RAM, all bits", 0x04000090, 0xFFFF},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestSound()
			b.write16(tt.addr, 0xFFFF)
			if got := b.read16(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#04x\ngot :%#04x", tt.want, got)
			}
		})
	}
}

// TestAPURegisterOpenBus は、読めないレジスタで、CPU が先読みした命令が見えることを確かめる。
func TestAPURegisterOpenBus(t *testing.T) {
	t.Parallel()

	for _, addr := range []uint32{0x0400008C, 0x040000A0, 0x040000A4} {
		b := newTestSound()
		if got, want := b.read32(addr), b.openBus(); got != want {
			t.Errorf("wrong value; addr: %#x\nwant:%#x\ngot :%#x", addr, want, got)
		}
	}
}

// TestAPUMaster は、音全体を止めたときの、レジスタと音を確かめる。
func TestAPUMaster(t *testing.T) {
	t.Parallel()

	b := newTestSound(append(allChannels(), memoryWrite{0x04000090, 0x1234})...)
	if got, want := b.read16(0x04000084), uint32(testSoundOn|0xF); got != want {
		t.Fatalf("wrong SOUNDCNT_X before turning off\nwant:%#x\ngot :%#x", want, got)
	}
	b.write16(0x04000084, 0)
	b.write16(0x04000068, 0xF080)
	b.write16(0x04000082, 0x000E)

	reads := []struct {
		name string
		addr uint32
		want uint32
	}{
		{"channel register", 0x04000068, 0},
		{"SOUNDCNT_L", 0x04000080, 0},
		{"SOUNDCNT_H", 0x04000082, 0x000E},
		{"SOUNDCNT_X", 0x04000084, 0},
		{"SOUNDBIAS", 0x04000088, soundBiasInitial},
		{"wave RAM", 0x04000090, 0x1234},
	}
	for _, r := range reads {
		if got := b.read16(r.addr); got != r.want {
			t.Errorf("wrong value; register: %s\nwant:%#x\ngot :%#x", r.name, r.want, got)
		}
	}
	if got, want := b.play(4), []int{0, 0, 0, 0}; !slices.Equal(got, want) {
		t.Errorf("wrong sound\nwant:%v\ngot :%v", want, got)
	}
	b.write16(0x04000084, testSoundOn)
	if got, want := b.read16(0x04000084), uint32(testSoundOn); got != want {
		t.Errorf("wrong SOUNDCNT_X after turning on again\nwant:%#x\ngot :%#x", want, got)
	}
}

// TestAPUWaveform は、チャンネル 1〜4 の波の形を確かめる。
func TestAPUWaveform(t *testing.T) {
	t.Parallel()

	const (
		low, high = -15 * psgLevel, 15 * psgLevel
		trigger   = soundTrigger | testFrequency
		// 波形は 8 サイクルで値が 1 つ進むので、周波数を 1 つ下げて 16 サイクルにする
		waveTrigger = soundTrigger | (testFrequency - 1)
	)
	// 値 $0, $1, …, $7 を面 0 に、$F, $E, … を面 1 に置く（残りは 0）。鳴らす面と逆の面に書かれる
	wave := []memoryWrite{
		{0x04000070, waveBank1}, {0x04000090, 0x2301}, {0x04000092, 0x6745},
		{0x04000070, 0}, {0x04000090, 0xDCFE}, {0x04000092, 0x98BA},
	}
	digits := func(values ...int) []int {
		out := make([]int, len(values))
		for i, v := range values {
			out[i] = (2*v - 15) * psgLevel
		}
		return out
	}
	tests := []struct {
		name   string
		writes []memoryWrite
		skip   int64
		want   []int
	}{
		{"when duty 12.5%, high for 1 of 8", []memoryWrite{{0x04000062, 0xF000}, {0x04000064, trigger}}, 0, []int{high, low, low, low, low, low, low, low, high}},
		{"when duty 25%, high for 2 of 8", []memoryWrite{{0x04000062, 0xF040}, {0x04000064, trigger}}, 0, []int{high, high, low, low, low, low, low, low, high}},
		{"when duty 50%, high for 4 of 8", []memoryWrite{{0x04000062, 0xF080}, {0x04000064, trigger}}, 0, []int{high, high, high, high, low, low, low, low, high}},
		{"when duty 75%, high for 6 of 8", []memoryWrite{{0x04000062, 0xF0C0}, {0x04000064, trigger}}, 0, []int{high, high, high, high, high, high, low, low, high}},
		{"when channel 2, same as channel 1", []memoryWrite{{0x04000068, 0xF000}, {0x0400006C, trigger}}, 0, []int{high, low}},
		{"when half frequency, twice as long", []memoryWrite{{0x04000068, 0xF000}, {0x0400006C, trigger - 1}}, 0, []int{high, high, low}},
		{"when volume 1, small", []memoryWrite{{0x04000068, 0x1000}, {0x0400006C, trigger}}, 0, []int{psgLevel, -psgLevel}},
		{"when volume 0 and decrease, silent", []memoryWrite{{0x04000068, 0x0000}, {0x0400006C, trigger}}, 0, []int{0, 0}},
		{"when written by bytes, trigger with both", []memoryWrite{{0x04000068, 0xF000}, {0x0400006C, 0xFF}, {0x0400006C, trigger}}, 0, []int{high, low}},

		{"when wave bank 0, upper 4 bits first", append(wave, memoryWrite{0x04000070, wavePlay}, memoryWrite{0x04000072, 1 << 13},
			memoryWrite{0x04000074, waveTrigger}), 0, digits(0, 1, 2, 3, 4, 5, 6, 7, 0)},
		{"when wave bank 0 ends, repeat", append(wave, memoryWrite{0x04000070, wavePlay}, memoryWrite{0x04000072, 1 << 13},
			memoryWrite{0x04000074, waveTrigger}), 32, digits(0, 1, 2)},
		{"when wave bank 1, its own data", append(wave, memoryWrite{0x04000070, wavePlay | waveBank1}, memoryWrite{0x04000072, 1 << 13},
			memoryWrite{0x04000074, waveTrigger}), 0, digits(15, 14, 13)},
		{"when two banks and bank 0 ends, bank 1", append(wave, memoryWrite{0x04000070, wavePlay | waveTwoBanks}, memoryWrite{0x04000072, 1 << 13},
			memoryWrite{0x04000074, waveTrigger}), 32, digits(15, 14, 13)},
		{"when two banks and both end, bank 0", append(wave, memoryWrite{0x04000070, wavePlay | waveTwoBanks}, memoryWrite{0x04000072, 1 << 13},
			memoryWrite{0x04000074, waveTrigger}), 64, digits(0, 1, 2)},
		{"when wave volume 0, silent", append(wave, memoryWrite{0x04000070, wavePlay}, memoryWrite{0x04000074, waveTrigger}), 0, []int{0, 0}},
		{"when wave volume 50%, half", append(wave, memoryWrite{0x04000070, wavePlay}, memoryWrite{0x04000072, 2 << 13},
			memoryWrite{0x04000074, waveTrigger}), 0, []int{-60, -52}},
		{"when wave volume 25%, quarter", append(wave, memoryWrite{0x04000070, wavePlay}, memoryWrite{0x04000072, 3 << 13},
			memoryWrite{0x04000074, waveTrigger}), 0, []int{-30, -26}},
		{"when wave volume 75% is forced, three quarters", append(wave, memoryWrite{0x04000070, wavePlay}, memoryWrite{0x04000072, waveForce75},
			memoryWrite{0x04000074, waveTrigger}), 0, []int{-90, -78}},
		{"when wave is not set to play, silent", append(wave, memoryWrite{0x04000072, 1 << 13}, memoryWrite{0x04000074, waveTrigger}), 0, []int{0, 0}},

		// 分周 0 は 32 サイクル（2 サンプル）ごと。$40 から始まるので 7 回目に初めて 1 が出て、$60 との XOR で、その 6 回あとから 2 回 1 が出る
		{"when noise is 7 bits, short sequence", []memoryWrite{{0x04000078, 0xF000}, {0x0400007C, soundTrigger | noiseShort}}, 12,
			[]int{low, low, high, high, low, low, low, low, low, low, low, low, low, low, high, high, high, high, low}},
		{"when noise is 15 bits, long sequence", []memoryWrite{{0x04000078, 0xF000}, {0x0400007C, soundTrigger}}, 28,
			[]int{low, low, high, high, low, low}},
		{"when noise divisor is 1 and shift is 1, 8 samples each", []memoryWrite{{0x04000078, 0xF000}, {0x0400007C, soundTrigger | noiseShort | 1<<4 | 1}}, 7*8 - 1,
			[]int{low, high}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestSound(tt.writes...)
			b.play(tt.skip)
			if got := b.play(int64(len(tt.want))); !slices.Equal(got, tt.want) {
				t.Errorf("wrong sound\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestAPULength は、長さが切れたときに、鳴っているチャンネルのビット（SOUNDCNT_X）が 0 になることを確かめる。
// 長さは 1/256 秒ごとに減る。
func TestAPULength(t *testing.T) {
	t.Parallel()

	const tick = clockHz / 256
	tests := []struct {
		name   string
		writes []memoryWrite
		// before・after は、2 つぶんの長さの直前と直後のビット
		before, after uint32
	}{
		{"when channel 1, stop", []memoryWrite{{0x04000062, 0xF000 | 62}, {0x04000064, testLength}}, 1, 0},
		{"when channel 2, stop", []memoryWrite{{0x04000068, 0xF000 | 62}, {0x0400006C, testLength}}, 2, 0},
		{"when channel 3, stop", []memoryWrite{{0x04000070, wavePlay}, {0x04000072, 254}, {0x04000074, testLength}}, 4, 0},
		{"when channel 4, stop", []memoryWrite{{0x04000078, 0xF000 | 62}, {0x0400007C, testLength}}, 8, 0},
		{"when length is not used, keep playing", []memoryWrite{{0x04000068, 0xF000 | 62}, {0x0400006C, soundTrigger}}, 2, 2},
		{"when length is used later for channel 3, stop", []memoryWrite{{0x04000070, wavePlay}, {0x04000072, 254}, {0x04000074, soundTrigger}, {0x04000074, soundUseLength}}, 4, 0},
		{"when length is used later for channel 4, stop", []memoryWrite{{0x04000078, 0xF000 | 62}, {0x0400007C, soundTrigger}, {0x0400007C, soundUseLength}}, 8, 0},
		{"when envelope is cleared, stop at once", []memoryWrite{{0x04000068, 0xF000}, {0x0400006C, soundTrigger}, {0x04000068, 0}}, 0, 0},
		{"when noise envelope is cleared, stop at once", []memoryWrite{{0x04000078, 0xF000}, {0x0400007C, soundTrigger}, {0x04000078, 0}}, 0, 0},
		{"when wave is turned off, stop at once", []memoryWrite{{0x04000070, wavePlay}, {0x04000074, soundTrigger}, {0x04000070, 0}}, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestSound(tt.writes...)
			b.advance(tick) // 1 回目は 1/512 秒、2 回目は 3/512 秒
			before := b.read16(0x04000084) &^ testSoundOn
			b.advance(tick)
			after := b.read16(0x04000084) &^ testSoundOn
			if before != tt.before || after != tt.after {
				t.Errorf("wrong playing channels\nwant:%#x, %#x\ngot :%#x, %#x", tt.before, tt.after, before, after)
			}
		})
	}
}

// TestAPULengthRestart は、長さが切れたあとに鳴らし始めると、最大の長さ（limit）になることを確かめる。
func TestAPULengthRestart(t *testing.T) {
	t.Parallel()

	const tick = clockHz / 256
	tests := []struct {
		name            string
		setup           []memoryWrite
		length, control memoryWrite
		limit           int64
		bit             uint32
	}{
		{"when channel 1, 64", nil, memoryWrite{0x04000062, 0xF000 | 63}, memoryWrite{0x04000064, testLength}, 64, 1},
		{"when channel 2, 64", nil, memoryWrite{0x04000068, 0xF000 | 63}, memoryWrite{0x0400006C, testLength}, 64, 2},
		{"when channel 3, 256", []memoryWrite{{0x04000070, wavePlay}}, memoryWrite{0x04000072, 255}, memoryWrite{0x04000074, testLength}, 256, 4},
		{"when channel 4, 64", nil, memoryWrite{0x04000078, 0xF000 | 63}, memoryWrite{0x0400007C, testLength}, 64, 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestSound(append(tt.setup, tt.length, tt.control)...)
			b.advance(2 * tick)
			if got, want := b.read16(0x04000084), uint32(testSoundOn); got != want {
				t.Fatalf("wrong SOUNDCNT_X before restart\nwant:%#x\ngot :%#x", want, got)
			}
			b.writeAll([]memoryWrite{tt.control})
			b.advance((tt.limit - 1) * tick)
			if got, want := b.read16(0x04000084), testSoundOn|tt.bit; got != want {
				t.Errorf("wrong SOUNDCNT_X before the end\nwant:%#x\ngot :%#x", want, got)
			}
			b.advance(tick)
			if got, want := b.read16(0x04000084), uint32(testSoundOn); got != want {
				t.Errorf("wrong SOUNDCNT_X after the end\nwant:%#x\ngot :%#x", want, got)
			}
		})
	}
}

// TestAPUUpperByte は、上位のバイトだけを書いても、下位のバイト（長さ・波形 RAM）が変わらないことを確かめる。
func TestAPUUpperByte(t *testing.T) {
	t.Parallel()

	b := newTestSound(memoryWrite{0x04000062, 62}, memoryWrite{0x04000068, 62}, memoryWrite{0x04000072, 254},
		memoryWrite{0x04000078, 62}, memoryWrite{0x04000090, 0x1234})
	for _, addr := range []uint32{0x04000063, 0x04000069, 0x04000073, 0x04000079, 0x04000091} {
		b.write8(addr, 0x56)
	}
	a := &b.apu
	got := [...]uint16{a.pulse1.length.left, a.pulse2.length.left, a.wave.length.left, a.noise.length.left}
	if want := [...]uint16{2, 2, 2, 2}; got != want {
		t.Errorf("wrong lengths\nwant:%v\ngot :%v", want, got)
	}
	if got, want := b.read16(0x04000090), uint32(0x5634); got != want {
		t.Errorf("wrong wave RAM\nwant:%#x\ngot :%#x", want, got)
	}
}

// TestAPUSequencer は、長さ・スイープ・エンベロープが、512 Hz の何回目で初めて進むかを確かめる。
func TestAPUSequencer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		step          int64
		value         func(a *apu) int64
		before, after int64
	}{
		{"when length, 1st", 1, func(a *apu) int64 { return int64(a.pulse1.length.left) }, 3, 2},
		{"when sweep, 3rd", 3, func(a *apu) int64 { return int64(a.pulse1.frequency) }, 400, 600},
		{"when envelope, 7th", 7, func(a *apu) int64 { return a.pulse1.envelope.volume }, 8, 7},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestSound(memoryWrite{0x04000060, 1<<4 | 1}, memoryWrite{0x04000062, 0x8100 | 61}, memoryWrite{0x04000064, testLength | 400})
			at := tt.step * sequencerCycles
			b.apu.catchUp(at - 1)
			before := tt.value(&b.apu)
			b.apu.catchUp(at)
			if after := tt.value(&b.apu); before != tt.before || after != tt.after {
				t.Errorf("wrong value\nwant:%d, %d\ngot :%d, %d", tt.before, tt.after, before, after)
			}
		})
	}
}

// TestAPUEnvelope は、1/64 秒ごとに変わる音量を確かめる。
func TestAPUEnvelope(t *testing.T) {
	t.Parallel()

	const tick = clockHz / 64
	tests := []struct {
		name     string
		envelope uint32
		ticks    int64
		want     int64
	}{
		{"when decrease, lower", 0x8100, 3, 5},
		{"when increase, higher", 0x8900, 3, 11},
		{"when interval is 2, every 2 ticks", 0x8200, 3, 7},
		{"when interval is 0, keep", 0x8000, 3, 8},
		{"when it reaches 0, stop", 0x2100, 5, 0},
		{"when it reaches 15, stop", 0xD900, 5, 15},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestSound(memoryWrite{0x04000068, tt.envelope}, memoryWrite{0x0400006C, soundTrigger},
				memoryWrite{0x04000078, tt.envelope}, memoryWrite{0x0400007C, soundTrigger})
			b.advance(tt.ticks * tick)
			b.apu.catchUp(b.clk.now)
			if got := b.apu.pulse2.envelope.volume; got != tt.want {
				t.Errorf("wrong volume of channel 2\nwant:%d\ngot :%d", tt.want, got)
			}
			if got := b.apu.noise.envelope.volume; got != tt.want {
				t.Errorf("wrong volume of channel 4\nwant:%d\ngot :%d", tt.want, got)
			}
		})
	}
}

// TestAPUSweep は、1/128 秒ごとに変わるチャンネル 1 の周波数を確かめる。
func TestAPUSweep(t *testing.T) {
	t.Parallel()

	const tick = clockHz / 128
	tests := []struct {
		name      string
		sweep     uint32
		frequency uint32
		ticks     int64
		want      uint16
		wantOn    bool
	}{
		{"when increase, add half each time", 1<<4 | 1, 400, 2, 900, true},
		{"when decrease, subtract half each time", 1<<4 | sweepDown | 1, 400, 2, 100, true},
		{"when interval is 2, every 2 ticks", 2<<4 | 1, 400, 3, 600, true},
		{"when interval is 0, keep", 1, 400, 3, 400, true},
		{"when shift is 0, keep", 1 << 4, 400, 3, 400, true},
		{"when interval and shift are 0, keep", 0, 400, 3, 400, true},
		{"when next is over the limit, stop at trigger", 1<<4 | 1, 1500, 0, 1500, false},
		{"when later one is over the limit, stop", 1<<4 | 1, 1000, 1, 1500, false},
		{"when shift is 0 and twice is over the limit, stop", 1 << 4, 1500, 1, 1500, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestSound(memoryWrite{0x04000060, tt.sweep}, memoryWrite{0x04000062, 0xF000},
				memoryWrite{0x04000064, soundTrigger | tt.frequency})
			b.advance(tt.ticks * tick)
			b.apu.catchUp(b.clk.now)
			if got := b.apu.pulse1.frequency; got != tt.want {
				t.Errorf("wrong frequency\nwant:%d\ngot :%d", tt.want, got)
			}
			if got := b.apu.pulse1.on; got != tt.wantOn {
				t.Errorf("wrong playing state\nwant:%v\ngot :%v", tt.wantOn, got)
			}
		})
	}
}

// TestAPUMix は、チャンネルの割り当て・音量・上限を確かめる。チャンネル 2（大きさ 120）と、FIFO A（値 100）を鳴らす。
func TestAPUMix(t *testing.T) {
	t.Parallel()

	const (
		rightA, leftA = fifoRight, fifoLeft
		fullA         = 1 << 2
	)
	type stereo struct{ left, right int }
	tests := []struct {
		name            string
		volume, control uint32
		bias            uint32
		want            stereo
	}{
		{"when channel 2 and 100%, full", 0x2277, 2, 0x200, stereo{120, 120}},
		{"when channel 2 and 50%, half", 0x2277, 1, 0x200, stereo{60, 60}},
		{"when channel 2 and 25%, quarter", 0x2277, 0, 0x200, stereo{30, 30}},
		{"when channel 2 only right, no left", 0x0277, 2, 0x200, stereo{0, 120}},
		{"when channel 2 only left, no right", 0x2077, 2, 0x200, stereo{120, 0}},
		{"when master volumes are 0 and 3, 1/8 and 4/8", 0x2203, 2, 0x200, stereo{15, 60}},
		{"when A only right and 50%, twice the value", 0, rightA, 0x200, stereo{0, 200}},
		{"when A only left and 100%, 4 times the value", 0, leftA | fullA, 0x200, stereo{400, 0}},
		{"when both, add", 0x2277, leftA | 2, 0x200, stereo{320, 120}},
		{"when over the upper limit, cut", 0x2277, leftA | fullA | 2, 0x200, stereo{511, 120}},
		{"when bias is higher, cut earlier", 0x2277, leftA | 2, 0x300, stereo{255, 120}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestSound(memoryWrite{0x04000068, 0xF000}, memoryWrite{0x0400006C, soundTrigger},
				memoryWrite{0x04000080, tt.volume}, memoryWrite{0x04000082, tt.control}, memoryWrite{0x04000088, tt.bias})
			b.apu.fifo[0].sample = 100
			b.advance(testSampleCycles)
			s := b.apu.takeSamples(b.clk.now)[0]
			if got := (stereo{int(s.L * soundBiasInitial), int(s.R * soundBiasInitial)}); got != tt.want {
				t.Errorf("wrong level\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestAPURoute は、チャンネル 1〜4 を 1 つずつ、左か右だけに出せることを確かめる。
func TestAPURoute(t *testing.T) {
	t.Parallel()

	for i, level := range []float32{120, 120, -120, -120} {
		b := newTestSound(allChannels()...)
		b.write16(0x04000080, 0x77|1<<(8+i))
		b.advance(testSampleCycles)
		b.write16(0x04000080, 0x77|1<<(12+i))
		b.advance(testSampleCycles)

		level /= soundBiasInitial
		want := []machine.StereoSample{{R: level}, {L: level}}
		if got := b.apu.takeSamples(b.clk.now); !slices.Equal(got, want) {
			t.Errorf("wrong sound of channel %d\nwant:%v\ngot :%v", i+1, want, got)
		}
	}
}

// TestAPUAverage は、1 サンプルの途中で変わった音の大きさが平均されることを確かめる。
func TestAPUAverage(t *testing.T) {
	t.Parallel()

	b := newTestSound(memoryWrite{0x04000082, fifoLeft | 1<<2})
	b.apu.fifo[0].sample = 100
	b.advance(testSampleCycles / 4)
	b.write16(0x04000082, 0)
	b.advance(testSampleCycles * 3 / 4)
	if got, want := levels(b.apu.takeSamples(b.clk.now)), []int{100}; !slices.Equal(got, want) {
		t.Errorf("wrong sound\nwant:%v\ngot :%v", want, got)
	}
}

// TestAPULowerLimit は、下の限界を越える音が切られることを確かめる。
func TestAPULowerLimit(t *testing.T) {
	t.Parallel()

	b := newTestSound(memoryWrite{0x04000082, fifoLeft | 1<<2}, memoryWrite{0x04000088, 0x100})
	b.apu.fifo[0].sample = -100
	if got, want := b.play(1), []int{-0x100}; !slices.Equal(got, want) {
		t.Errorf("wrong sound\nwant:%v\ngot :%v", want, got)
	}
}

// TestSoundFIFO は、FIFO に書いた値が、タイマーがあふれるたびに 1 つずつ出ることを確かめる。タイマーは 1 サンプルごとにあふれる。
func TestSoundFIFO(t *testing.T) {
	t.Parallel()

	const (
		outA     = fifoLeft | 1<<2
		outB     = fifoLeft<<4 | 1<<3
		reload   = timerPeriod - testSampleCycles
		timer0   = 0x04000100
		timer1   = 0x04000104
		startNow = timerEnable
	)
	// levelOf は、FIFO の値 v の、100% のときの大きさ
	levelOf := func(values ...int) []int {
		out := make([]int, len(values))
		for i, v := range values {
			out[i] = v * 4
		}
		return out
	}
	tests := []struct {
		name    string
		control uint32
		timer   uint32
		write   func(b *bus)
		want    []int
	}{
		{"when 32 bits, lowest byte first", outA, timer0, func(b *bus) { b.write32(0x040000A0, 0x04FE0201) }, levelOf(0, 1, 2, -2, 4)},
		{"when empty, keep the last", outA, timer0, func(b *bus) { b.write16(0x040000A0, 0x0201) }, levelOf(0, 1, 2, 2, 2)},
		{"when 8 bits, add one", outA, timer0, func(b *bus) {
			b.write8(0x040000A0, 1)
			b.write8(0x040000A3, 2)
		}, levelOf(0, 1, 2)},
		{"when B, use its own data", outB, timer0, func(b *bus) { b.write32(0x040000A4, 0x0201) }, levelOf(0, 1, 2)},
		{"when A uses timer 1", outA | fifoTimer1, timer1, func(b *bus) { b.write32(0x040000A0, 0x0201) }, levelOf(0, 1, 2)},
		{"when A uses timer 0 and timer 1 runs, no change", outA, timer1, func(b *bus) { b.write32(0x040000A0, 0x0201) }, levelOf(0, 0, 0)},
		{"when B uses timer 1, follow it", outB | fifoTimer1<<4, timer1, func(b *bus) { b.write32(0x040000A4, 0x0201) }, levelOf(0, 1, 2)},
		{"when timer 1 counts overflows of timer 0, follow it", outA | fifoTimer1, timer0, func(b *bus) {
			b.write32(0x040000A0, 0x0201)
			b.write32(timer1, (timerEnable|timerCascade)<<16|(timerPeriod-2))
		}, levelOf(0, 0, 1, 1, 2)},
		{"when reset, empty", outA, timer0, func(b *bus) {
			b.write32(0x040000A0, 0x0201)
			b.write16(0x04000082, outA|fifoReset)
		}, levelOf(0, 0, 0)},
		{"when B is reset, keep A", outA, timer0, func(b *bus) {
			b.write32(0x040000A0, 0x0201)
			b.write16(0x04000082, outA|fifoReset<<4)
		}, levelOf(0, 1, 2)},
		{"when sound is off, silent", outA, timer0, func(b *bus) {
			b.write32(0x040000A0, 0x0201)
			b.write16(0x04000084, 0)
		}, levelOf(0, 0, 0)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestSound(memoryWrite{0x04000082, tt.control})
			tt.write(b)
			b.write32(tt.timer, startNow<<16|reload)
			if got := b.play(int64(len(tt.want))); !slices.Equal(got, tt.want) {
				t.Errorf("wrong sound\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestSoundFIFOLate は、CPU が、タイマーのあふれる時刻を過ぎてから音のレジスタを読み書きしたときも、あふれた時刻に FIFO が進んでいることを確かめる。
func TestSoundFIFOLate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		access     func(b *bus)
		want       []int
		wantSample int8
		wantCount  int
	}{
		{"when read, change at the overflow", func(b *bus) { b.read16(0x04000084) }, []int{0, 4}, 1, 0},
		{"when written, new value is not used yet", func(b *bus) { b.write8(0x040000A0, 9) }, []int{0, 4}, 1, 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestSound(memoryWrite{0x04000082, fifoLeft | 1<<2})
			b.write8(0x040000A0, 1)
			b.write32(0x04000100, timerEnable<<16|(timerPeriod-testSampleCycles))
			b.clk.now += 2*testSampleCycles - 1 // 1 回あふれたあと
			tt.access(b)
			f := &b.apu.fifo[0]
			if f.sample != tt.wantSample || f.count != tt.wantCount {
				t.Errorf("wrong FIFO\nwant:%d, %d\ngot :%d, %d", tt.wantSample, tt.wantCount, f.sample, f.count)
			}
			if got := levels(b.apu.takeSamples(b.clk.now + 1)); !slices.Equal(got, tt.want) {
				t.Errorf("wrong sound\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestSoundOffFIFO は、音全体が止まっているあいだ、FIFO が進まず、DMA も始まらないことを確かめる。
func TestSoundOffFIFO(t *testing.T) {
	t.Parallel()

	b := newTestSound()
	b.write32(0x040000A0, 0x04030201)
	b.setDMA(1, testDMASource, 0x040000A0, 1, dmaEnable|dmaRepeat|dmaSpecial<<12)
	b.write16(0x04000084, 0)
	b.write32(0x04000100, timerEnable<<16|(timerPeriod-testSampleCycles))
	b.advance(4 * testSampleCycles)
	if got, want := b.apu.fifo[0].count, 4; got != want {
		t.Errorf("wrong count\nwant:%d\ngot :%d", want, got)
	}
}

// TestSoundDMAYield は、CPU が動いているあいだに FIFO が続きを頼んだら、CPU がすぐ止まって DMA に譲ることを確かめる。
func TestSoundDMAYield(t *testing.T) {
	t.Parallel()

	b := newTestSound()
	b.setDMA(1, testDMASource, 0x040000A0, 1, dmaEnable|dmaRepeat|dmaSpecial<<12)
	b.write32(0x04000100, timerEnable<<16|(timerPeriod-testSampleCycles))
	b.processEvents()
	b.clk.now += testSampleCycles
	b.clk.next = b.clk.now + 1000
	b.read16(0x04000084)
	if b.clk.next > b.clk.now {
		t.Errorf("CPU keeps running; now: %d, next: %d", b.clk.now, b.clk.next)
	}
}

// TestSoundFIFOFull は、いっぱいの FIFO に書いた値が捨てられることを確かめる。
func TestSoundFIFOFull(t *testing.T) {
	t.Parallel()

	var f soundFIFO
	for i := range uint16(fifoSize/2 + 1) {
		f.write(i, 0xFFFF)
	}
	if got, want := f.count, fifoSize; got != want {
		t.Errorf("wrong count\nwant:%d\ngot :%d", want, got)
	}
	f.next()
	f.next()
	f.next()
	if got, want := f.sample, int8(1); got != want {
		t.Errorf("wrong sample\nwant:%d\ngot :%d", want, got)
	}
}

// TestSoundDMA は、FIFO の残りが減ると、DMA が続きの 16 バイトを写すことを確かめる。写し元には 1 バイトずつ 1, 2, 3, … と置く。
func TestSoundDMA(t *testing.T) {
	t.Parallel()

	const (
		special = dmaEnable | dmaRepeat | dmaSpecial<<12
		reload  = timerPeriod - 1024
		fifoA   = 0x040000A0
		fifoB   = 0x040000A4
	)
	tests := []struct {
		name    string
		channel uint32
		dest    uint32
		control uint32
		clocks  int64
		// want は、残りの数と、出している値
		wantCount  int
		wantSample int8
		wantIRQ    uint32
	}{
		{"when empty, request 16 bytes", 1, fifoA, special, 1, 16, 0, 0},
		{"when 16 or less are left, request again", 1, fifoA, special, 2, 31, 1, 0},
		{"when more than 16 are left, wait", 1, fifoA, special, 16, 17, 15, 0},
		{"when 16 are left, request", 1, fifoA, special, 17, 32, 16, 0},
		{"when DMA2, same as DMA1", 2, fifoA, special, 17, 32, 16, 0},
		{"when source is fixed, same 4 bytes", 1, fifoA, special | dmaFixed<<7, 17, 32, 4, 0},
		{"when dest is not I/O, nothing", 1, 0x020000A0, special, 17, 0, 0, 0},
		{"when IRQ is on, request it", 1, fifoA, special | dmaIRQ, 1, 16, 0, intDMA0 << 1},
		{"when dest is B, A gets nothing", 1, fifoB, special, 17, 0, 0, 0},
		{"when DMA3, not for sound", 3, fifoA, special, 17, 0, 0, 0},
		{"when DMA is off, nothing", 1, fifoA, special &^ dmaEnable, 17, 0, 0, 0},
		{"when no repeat, only once", 1, fifoA, special &^ dmaRepeat, 17, 0, 16, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestSound()
			for i := range uint32(64) {
				b.write8(testDMASource+i, i+1)
			}
			b.setDMA(tt.channel, testDMASource, tt.dest, 1, tt.control)
			b.write32(0x04000100, timerEnable<<16|reload)
			b.advance(tt.clocks*1024 + 512)

			f := &b.apu.fifo[0]
			if f.count != tt.wantCount || f.sample != tt.wantSample {
				t.Errorf("wrong FIFO\nwant:%d, %d\ngot :%d, %d", tt.wantCount, tt.wantSample, f.count, f.sample)
			}
			if got := b.read16(0x04000202) & (0xF * intDMA0); got != tt.wantIRQ {
				t.Errorf("wrong IF\nwant:%#x\ngot :%#x", tt.wantIRQ, got)
			}
		})
	}
}
