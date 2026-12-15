package nes

import (
	"fmt"
	"math"
	"reflect"
	"testing"
)

// testSampleRate は音のサンプルを確かめるテストのサンプルレート。
const testSampleRate = 48000

// apuWrite は APU のレジスタへの書き込み。
type apuWrite struct {
	addr uint16
	data byte
}

// fakeAPUBus は APU からの呼び出しを順に残すバス。runAPUWithDMC で DMC が読むと sample を渡す。
type fakeAPUBus struct {
	sample byte
	calls  []string
}

// runAPUWithDMC は cycles サイクル進め、1 サイクルごとに DMC がサンプルを待っていればバスの DMA の代わりに sample を渡す。
func runAPUWithDMC(t *testing.T, a *apu, cycles int) {
	t.Helper()

	b, ok := a.bus.(*fakeAPUBus)
	if !ok {
		t.Fatalf("failed to run APU, bus is not *fakeAPUBus: %T", a.bus)
	}
	for range cycles {
		a.run(1)
		if addr, ok := a.dmcRequest(); ok {
			b.calls = append(b.calls, fmt.Sprintf("read $%04X", addr))
			a.dmcFill(b.sample)
		}
	}
}

func (b *fakeAPUBus) sendIRQ(active bool) {
	b.calls = append(b.calls, fmt.Sprintf("irq %v", active))
}

// runAPUAudio は 4 サイクルずつ cycles サイクル進め、作ったサンプルを返す。
func runAPUAudio(a *apu, cycles float64) []float32 {
	for c := 0.0; c < cycles; c += 4 {
		a.run(4)
	}
	return a.takeAudio()
}

func TestAPUReadStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		cyclesBefore int // 書き込みの前に進める CPU サイクル数
		writes       []apuWrite
		cycles       int // 書き込みのあと進める CPU サイクル数
		want         byte
	}{
		{
			name: "when power on, return 0x00",
			want: 0x00,
		},
		{
			// 長さカウンタが 0 より大きいチャンネルのビットが立つ
			name: "when all channels are enabled and length counters are loaded, return 0x0F",
			writes: []apuWrite{
				{0x4015, 0x0F},
				{0x4003, 0x08}, {0x4007, 0x08}, {0x400B, 0x08}, {0x400F, 0x08},
			},
			want: 0x0F,
		},
		{
			// 無効なチャンネルの長さカウンタはロードされない
			name: "when only pulse 2 is enabled, return 0x02",
			writes: []apuWrite{
				{0x4015, 0x02},
				{0x4003, 0x08}, {0x4007, 0x08}, {0x400B, 0x08}, {0x400F, 0x08},
			},
			want: 0x02,
		},
		{
			// 無効にすると長さカウンタが 0 になる
			name: "when noise is disabled after load, return 0x00",
			writes: []apuWrite{
				{0x4015, 0x08},
				{0x400F, 0x08},
				{0x4015, 0x00},
			},
			want: 0x00,
		},
		{
			// 番号 0x03 は 2。半フレーム（4 ステップのモードで 14,913・29,829 サイクル目）で1ずつ減って 0 になる。
			// サイクル 0 からの STA $4017 は書き込みが奇数（put）サイクル（頭から 3 サイクル後）になるので、3 サイクル後に効く
			name: "when length counter is 2 and clocked twice by half frames, return 0x00",
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x01},
				{0x4003, 0x03 << 3},
			},
			cycles: 4 + 29829,
			want:   0x00,
		},
		{
			name: "when length counter is 2 and clocked once by half frame, return 0x01",
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x01},
				{0x4003, 0x03 << 3},
			},
			cycles: 4 + 14913,
			want:   0x01,
		},
		{
			// 停止フラグ（$4000 の bit 5）が立っていれば減らない
			name: "when length counter is halted, return 0x01 after half frames",
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x01},
				{0x4000, 0x20},
				{0x4003, 0x03 << 3},
			},
			cycles: 4 + 29829,
			want:   0x01,
		},
		{
			// 命令の頭が偶数サイクルなら書き込みは奇数（put）サイクルになり、3 サイクル後に効く。2回目の半フレームは 3 + 29,829 サイクル目
			name: "when write 0x4017 at put cycle, length counter is clocked twice after 3 + 29829 cycles",
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x01},
				{0x4003, 0x03 << 3},
			},
			cycles: 3 + 29829,
			want:   0x40, // I = 1 でも、29,828・29,829 サイクル目はフレーム割り込みフラグが立つ
		},
		{
			// 命令の頭が奇数サイクルなら書き込みは偶数（get）サイクルになり、4 サイクル後に効くので、3 + 29,829 サイクル目では2回目の半フレームがまだ来ていない
			name:         "when write 0x4017 at get cycle, length counter is clocked once after 3 + 29829 cycles",
			cyclesBefore: 1,
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x01},
				{0x4003, 0x03 << 3},
			},
			cycles: 3 + 29829,
			want:   0x41, // I = 1 でも、29,828・29,829 サイクル目はフレーム割り込みフラグが立つ
		},
		{
			// 矩形波 2 の停止フラグは $4004 の bit 5
			name: "when pulse 2 length counter is halted by 0x4004 bit 5, return 0x02 after half frames",
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x02},
				{0x4004, 0x20},
				{0x4007, 0x03 << 3},
			},
			cycles: 4 + 29829,
			want:   0x02,
		},
		{
			// ノイズの停止フラグは $400C の bit 5
			name: "when noise length counter is halted by 0x400C bit 5, return 0x08 after half frames",
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x08},
				{0x400C, 0x20},
				{0x400F, 0x03 << 3},
			},
			cycles: 4 + 29829,
			want:   0x08,
		},
		{
			// 三角波の停止フラグは $4008 の bit 7
			name: "when triangle length counter is halted by 0x4008 bit 7, return 0x04 after half frames",
			writes: []apuWrite{
				{0x4017, 0x40},
				{0x4015, 0x04},
				{0x4008, 0x80},
				{0x400B, 0x03 << 3},
			},
			cycles: 4 + 29829,
			want:   0x04,
		},
		{
			// 4 ステップのモードで割り込みが許可されていれば、29,828 サイクル目にフレーム割り込みフラグが立つ
			name:   "when frame IRQ flag is set, return 0x40",
			cycles: 29828,
			want:   0x40,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newAPU(&fakeAPUBus{}, 0)
			a.run(tt.cyclesBefore)
			for _, w := range tt.writes {
				a.writeRegister(w.addr, w.data)
			}
			a.run(tt.cycles)

			if got := a.readStatus(); got != tt.want {
				t.Errorf("wrong status\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestAPUPeekStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		read     func(a *apu) byte
		want     byte
		wantFlag bool // 読んだあとにフレーム割り込みフラグが立っているか
	}{
		{name: "when status is peeked, keep the frame IRQ flag", read: (*apu).peekStatus, want: 0x40, wantFlag: true},
		{name: "when status is read, clear the frame IRQ flag at the next get cycle", read: (*apu).readStatus, want: 0x40, wantFlag: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newAPU(&fakeAPUBus{}, 0)
			a.run(frameFourStepEndCycle) // フラグが立つ 3 サイクルを過ぎたところ
			if got := tt.read(a); got != tt.want {
				t.Errorf("wrong status\nwant:%#v\ngot :%#v", tt.want, got)
			}
			a.run(2) // 次の get サイクルの頭を過ぎる
			if got := a.frameCounter.irqFlagSet(); got != tt.wantFlag {
				t.Errorf("wrong frame IRQ flag\nwant:%v\ngot :%v", tt.wantFlag, got)
			}
		})
	}
}

func TestAPUFrameIRQ(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		operate func(a *apu)
		want    []string // バスへの呼び出し
	}{
		{
			name:    "when frame IRQ flag is set, send IRQ to bus",
			operate: func(a *apu) { a.run(29828) },
			want:    []string{"irq true"},
		},
		{
			name:    "when frame IRQ flag is not set yet, not send IRQ",
			operate: func(a *apu) { a.run(29827) },
			want:    nil,
		},
		{
			// IRQ はレベルなので、フラグが立ち続けているあいだは送り直さない
			name: "when frame IRQ flag stays set, send IRQ only once",
			operate: func(a *apu) {
				a.run(29828)
				a.run(100)
			},
			want: []string{"irq true"},
		},
		{
			// $4015 を読むと、次の get サイクルの頭でフラグが下り、IRQ も下りる
			name: "when read status after frame IRQ, clear IRQ at the next get cycle",
			operate: func(a *apu) {
				a.run(frameFourStepEndCycle)
				a.readStatus()
				a.run(2)
			},
			want: []string{"irq true", "irq false"},
		},
		{
			// $4017 に I = 1 を書くとフラグが下り、IRQ も下りる
			name: "when write 0x40 to 0x4017 after frame IRQ, clear IRQ",
			operate: func(a *apu) {
				a.run(29828)
				a.writeRegister(0x4017, 0x40)
			},
			want: []string{"irq true", "irq false"},
		},
		{
			// 5 ステップのモードではフレーム割り込みを出さない
			name: "when 5-step mode, not send IRQ",
			operate: func(a *apu) {
				a.writeRegister(0x4017, 0x80)
				a.run(37282 * 2)
			},
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := &fakeAPUBus{}
			a := newAPU(b, 0)
			tt.operate(a)
			if !reflect.DeepEqual(b.calls, tt.want) {
				t.Errorf("wrong bus calls\nwant:%#v\ngot :%#v", tt.want, b.calls)
			}
		})
	}
}

func TestAPUChannelSound(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		writes   []apuWrite
		wantFreq int     // 1 秒間に 0 を上向きにまたぐ回数（0 なら無音を期待する）
		wantPeak float32 // サンプルの絶対値の最大がこれ以上（無音のときはこれ未満）
	}{
		{
			// 周期 t = 253 なら 1,789,773 ÷ (16 × 254) ≒ 440 Hz
			name: "when pulse 1 plays timer 253 with duty 50% and volume 15, output about 440 Hz",
			writes: []apuWrite{
				{0x4015, 0x01},
				{0x4000, 0xBF},
				{0x4002, 253},
				{0x4003, 0x08},
			},
			wantFreq: 440,
			wantPeak: 0.05,
		},
		{
			// 矩形波 2 も同じ式。t = 126 なら 1,789,773 ÷ (16 × 127) ≒ 881 Hz
			name: "when pulse 2 plays timer 126, output about 881 Hz",
			writes: []apuWrite{
				{0x4015, 0x02},
				{0x4004, 0xBF},
				{0x4006, 126},
				{0x4007, 0x08},
			},
			wantFreq: 881,
			wantPeak: 0.05,
		},
		{
			// 三角波は 32 ステップで、タイマーは CPU クロック。t = 126 なら 1,789,773 ÷ (32 × 127) ≒ 440 Hz
			name: "when triangle plays timer 126, output about 440 Hz",
			writes: []apuWrite{
				{0x4015, 0x04},
				{0x4008, 0xFF},
				{0x400A, 126},
				{0x400B, 0x08},
			},
			wantFreq: 440,
			wantPeak: 0.05,
		},
		{
			// 線形カウンタのリロード値が 0 なら、三角波は止まって鳴らない
			name: "when triangle linear counter is 0, output silence",
			writes: []apuWrite{
				{0x4015, 0x04},
				{0x4008, 0x80},
				{0x400A, 126},
				{0x400B, 0x08},
			},
			wantFreq: 0,
			wantPeak: 0.001,
		},
		{
			// $4015 で有効にしていないチャンネルは鳴らない
			name: "when pulse 1 is not enabled, output silence",
			writes: []apuWrite{
				{0x4000, 0xBF},
				{0x4002, 253},
				{0x4003, 0x08},
			},
			wantFreq: 0,
			wantPeak: 0.001,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newAPU(&fakeAPUBus{}, testSampleRate)
			for _, w := range tt.writes {
				a.writeRegister(w.addr, w.data)
			}
			samples := runAPUAudio(a, cpuClockHz)

			if len(samples) < 47000 {
				t.Fatalf("wrong number of samples\nwant:about 48000\ngot :%v", len(samples))
			}

			// フィルタが落ち着くまでの最初の 0.1 秒は見ない
			samples = samples[4800:]
			var peak float32
			crossings := 0
			for i, v := range samples {
				if v > peak {
					peak = v
				}
				if -v > peak {
					peak = -v
				}
				if i > 0 && samples[i-1] < 0 && v >= 0 {
					crossings++
				}
			}
			// 見たサンプルの長さ（秒）で割って 1 秒あたりに直す
			freq := int(math.Round(float64(crossings) / (float64(len(samples)) / float64(testSampleRate))))

			if tt.wantFreq == 0 {
				if peak >= tt.wantPeak {
					t.Errorf("wrong peak\nwant:less than %v\ngot :%v", tt.wantPeak, peak)
				}
				return
			}
			if peak < tt.wantPeak {
				t.Errorf("wrong peak\nwant:at least %v\ngot :%v", tt.wantPeak, peak)
			}
			if freq < tt.wantFreq-3 || freq > tt.wantFreq+3 {
				t.Errorf("wrong frequency\nwant:%v Hz\ngot :%v Hz", tt.wantFreq, freq)
			}
		})
	}
}

func TestAPUNoiseSound(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		writes     []apuWrite
		wantSilent bool
		// 0.25 秒で 0 を上向きにまたぐ回数の範囲（周期が短いほど多い）。wantSilent なら見ない
		minCrossings, maxCrossings int
	}{
		{
			// P = 4 は 64 CPU サイクルごと（約 28 kHz）にシフトレジスタが進むので、細かく揺れる
			name: "when noise period is short, output sound with many crossings",
			writes: []apuWrite{
				{0x4015, 0x08},
				{0x400C, 0x3F},
				{0x400E, 0x04},
				{0x400F, 0x08},
			},
			minCrossings: 500,
			maxCrossings: 6000,
		},
		{
			// P = 15 は 4068 CPU サイクルごと（約 440 Hz）にしか進まないので、またぐ回数は少ない
			name: "when noise period is long, output sound with few crossings",
			writes: []apuWrite{
				{0x4015, 0x08},
				{0x400C, 0x3F},
				{0x400E, 0x0F},
				{0x400F, 0x08},
			},
			minCrossings: 3,
			maxCrossings: 150,
		},
		{
			// $4015 で有効にしていないと長さカウンタがロードされず、鳴らない
			name: "when noise is not enabled, output silence",
			writes: []apuWrite{
				{0x400C, 0x3F},
				{0x400E, 0x04},
				{0x400F, 0x08},
			},
			wantSilent: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newAPU(&fakeAPUBus{}, testSampleRate)
			for _, w := range tt.writes {
				a.writeRegister(w.addr, w.data)
			}
			samples := runAPUAudio(a, cpuClockHz/4)

			var peak float32
			crossings := 0
			samples = samples[2400:]
			for i, v := range samples {
				peak = max(peak, v, -v)
				if i > 0 && samples[i-1] < 0 && v >= 0 {
					crossings++
				}
			}
			if tt.wantSilent {
				if peak >= 0.001 {
					t.Errorf("wrong peak\nwant:less than 0.001\ngot :%v", peak)
				}
				return
			}
			if peak < 0.02 {
				t.Errorf("wrong peak\nwant:at least 0.02\ngot :%v", peak)
			}
			// 見たサンプルは 0.2 秒ぶん（最初の 0.05 秒を除く）なので、0.25 秒あたりに直す
			crossings = crossings * 12000 / len(samples)
			if crossings < tt.minCrossings || crossings > tt.maxCrossings {
				t.Errorf("wrong crossings per 0.25 s\nwant:%v to %v\ngot :%v", tt.minCrossings, tt.maxCrossings, crossings)
			}
		})
	}
}

func TestAPUFrameClocks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		writes []apuWrite
		// wantDecay が true なら、後半のピークが前半のピークより小さいことを期待する
		wantDecay bool
		// wantSilentEnd が true なら、最後の 0.1 秒がほぼ無音であることを期待する
		wantSilentEnd bool
	}{
		{
			// 音量固定なしなら、四分フレームごとにエンベロープが減衰して音が小さくなる（V = 15 で 16 四分フレームごとに 1 下がる）
			name: "when envelope is not constant, volume decays by quarter frames",
			writes: []apuWrite{
				{0x4015, 0x01},
				{0x4000, 0xAF},
				{0x4002, 253},
				{0x4003, 0x08},
			},
			wantDecay: true,
		},
		{
			// 長さカウンタを停止しなければ、半フレームごとに減って 0 になり無音になる（番号 0x03 は 2、約 2 半フレーム）
			name: "when length counter is not halted, sound stops after length counter reaches 0",
			writes: []apuWrite{
				{0x4015, 0x01},
				{0x4000, 0x9F},
				{0x4002, 253},
				{0x4003, 0x03 << 3},
			},
			wantSilentEnd: true,
		},
		{
			// 三角波の線形カウンタは四分フレームで減る。リロード値 3 なら 4 四分フレームで止まり、無音になる
			name: "when triangle linear counter runs out by quarter frames, sound stops",
			writes: []apuWrite{
				{0x4015, 0x04},
				{0x4008, 0x03},
				{0x400A, 126},
				{0x400B, 0x08},
			},
			wantSilentEnd: true,
		},
		{
			// ノイズも音量固定なしなら、四分フレームごとにエンベロープが減衰する
			name: "when noise envelope is not constant, volume decays by quarter frames",
			writes: []apuWrite{
				{0x4015, 0x08},
				{0x400C, 0x2F},
				{0x400E, 0x04},
				{0x400F, 0x08},
			},
			wantDecay: true,
		},
		{
			// ノイズの長さカウンタも半フレームで減り、0 になると無音になる
			name: "when noise length counter is not halted, sound stops after length counter reaches 0",
			writes: []apuWrite{
				{0x4015, 0x08},
				{0x400C, 0x1F},
				{0x400E, 0x04},
				{0x400F, 0x03 << 3},
			},
			wantSilentEnd: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newAPU(&fakeAPUBus{}, testSampleRate)
			for _, w := range tt.writes {
				a.writeRegister(w.addr, w.data)
			}
			samples := runAPUAudio(a, cpuClockHz)

			peak := func(samples []float32) float32 {
				var p float32
				for _, v := range samples {
					p = max(p, v, -v)
				}
				return p
			}
			n := len(samples)
			first := peak(samples[2400 : n/2])
			second := peak(samples[n/2:])
			last := peak(samples[n-4800:])

			if tt.wantDecay && !(second < first*0.8) {
				t.Errorf("wrong decay\nwant:second half is smaller\ngot :first half peak %v, second half peak %v", second, first)
			}
			if tt.wantSilentEnd && last > 0.001 {
				t.Errorf("wrong silence\nwant:less than 0.001\ngot :last peak %v", last)
			}
		})
	}
}

func TestAPUTakeAudio(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		sampleRate int
		takes      int
		want       int // 最後に受け取ったサンプル数
	}{
		// サンプルレートが 0 ならサンプルを作らない
		{name: "when sample rate is 0, return no samples", sampleRate: 0, takes: 1, want: 0},
		// 10000 サイクル ≒ 268 サンプル（48 kHz）
		{name: "when taken once, return samples made so far", sampleRate: testSampleRate, takes: 1, want: 268},
		{name: "when taken twice, second take returns no samples", sampleRate: testSampleRate, takes: 2, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newAPU(&fakeAPUBus{}, tt.sampleRate)
			a.run(10000)
			var got []float32
			for range tt.takes {
				got = a.takeAudio()
			}
			if len(got) != tt.want {
				t.Errorf("wrong number of samples\nwant:%v\ngot :%v", tt.want, len(got))
			}
		})
	}
}

func TestAPUFrameIRQClearTiming(t *testing.T) {
	t.Parallel()

	// $4015 を読んでもフレーム割り込みフラグはすぐには下りず、次の get サイクルの頭で下りる
	// （AccuracyCoin の Frame Counter IRQ のコメント）
	tests := []struct {
		name      string
		readCycle uint64 // $4015 を読む CPU サイクル（偶数が get）
		want      []bool // 読んだ次のサイクルから 1 サイクルずつ進めたときの、各サイクルの読み書きの時点のフラグ
	}{
		{name: "when $4015 is read on a get cycle, keep the flag on the next put cycle", readCycle: 100, want: []bool{true, false}},
		{name: "when $4015 is read on a put cycle, clear the flag on the next get cycle", readCycle: 101, want: []bool{false, false}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newAPU(&fakeAPUBus{}, 0)
			a.frameCounter.irqFlag = true
			// バスは読み書きの前に APU を 1 サイクル進めるので、読むときの cycles は読むサイクルの次の番号
			a.cycles = tt.readCycle + 1
			a.readStatus()
			var got []bool
			for range tt.want {
				a.run(1)
				got = append(got, a.frameCounter.irqFlagSet())
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong frame IRQ flags\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestAPUDMCLoadDelay(t *testing.T) {
	t.Parallel()

	// $4015 で始めてからロード DMA を頼むまでの CPU サイクル数。put サイクルから get サイクルへ移る区切りを、
	// 書いたサイクルの終わりから数えて 2 回待つ（TriCNES の DMCDMADelay と同じ）
	tests := []struct {
		name       string
		startCycle uint64 // $4015 を書く CPU サイクル（偶数が get）
		want       int    // 書いてから、DMA を頼むまでに進める CPU サイクル数
	}{
		{name: "when $4015 is written on a get cycle, request the load DMA after 3 CPU cycles", startCycle: 100, want: 3},
		{name: "when $4015 is written on a put cycle, request the load DMA after 2 CPU cycles", startCycle: 101, want: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newAPU(&fakeAPUBus{}, 0)
			// バスは読み書きの前に APU を 1 サイクル進めるので、書き込みのときの cycles は書き込みのサイクルの次の番号
			a.cycles = tt.startCycle + 1
			a.writeRegister(0x4015, 0x10)
			got := 0
			for {
				if _, ok := a.dmcRequest(); ok {
					break
				}
				if got > dmcLoadDelay*2 {
					t.Fatalf("failed to request the load DMA within %d cycles", got)
				}
				a.run(1)
				got++
			}
			checkEqual(t, "cycles until the load DMA", tt.want, got)
		})
	}
}

func TestAPUDMC(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		operate    func(t *testing.T, a *apu)
		wantCalls  []string // バスへの呼び出し
		wantStatus byte     // 最後に読む $4015
	}{
		{
			// $4015 で始めると、APU サイクルの区切りを 2 回待ってからサンプルバッファを埋める（ロード DMA。CPU を止めるサイクルはバスが数える）
			name: "when DMC is enabled, read first byte from bus",
			operate: func(t *testing.T, a *apu) {
				t.Helper()

				a.writeRegister(0x4012, 0x01) // $C040
				a.writeRegister(0x4013, 0x01) // 17 バイト
				a.writeRegister(0x4015, 0x10)
				runAPUWithDMC(t, a, dmcLoadCycles)
			},
			wantCalls:  []string{"read $C040"},
			wantStatus: 0x10,
		},
		{
			// 再生中の読み出し（リロード DMA）。レート $F（54 サイクル）で 8 刻みすると 2 バイト目を読む
			name: "when DMC needs next byte while playing, read it",
			operate: func(t *testing.T, a *apu) {
				t.Helper()

				a.writeRegister(0x4010, 0x0F)
				a.writeRegister(0x4013, 0x01)
				a.writeRegister(0x4015, 0x10)
				runAPUWithDMC(t, a, 54*7+1)
			},
			wantCalls:  []string{"read $C000", "read $C001"},
			wantStatus: 0x10,
		},
		{
			// IRQ が有効なら、最後のバイトを読んだときに DMC の割り込みフラグが立ち、IRQ を送る。$4015 の bit 7 で読め、読んでも下りない
			name: "when DMC sample ends with IRQ enabled, send IRQ and set bit 7",
			operate: func(t *testing.T, a *apu) {
				t.Helper()

				a.writeRegister(0x4010, 0x8F)
				a.writeRegister(0x4013, 0x00) // 1 バイト
				a.writeRegister(0x4015, 0x10)
				runAPUWithDMC(t, a, dmcLoadCycles)
				a.readStatus()
			},
			wantCalls:  []string{"read $C000", "irq true"},
			wantStatus: 0x80,
		},
		{
			// $4015 を書くと DMC の割り込みフラグが下り、IRQ を取り下げる
			name: "when $4015 is written, clear DMC IRQ and release IRQ",
			operate: func(t *testing.T, a *apu) {
				t.Helper()

				a.writeRegister(0x4010, 0x8F)
				a.writeRegister(0x4013, 0x00)
				a.writeRegister(0x4015, 0x10)
				runAPUWithDMC(t, a, dmcLoadCycles)
				a.writeRegister(0x4015, 0x00)
			},
			wantCalls:  []string{"read $C000", "irq true", "irq false"},
			wantStatus: 0x00,
		},
		{
			// $4010 で IRQ を無効にしても DMC の割り込みフラグが下り、IRQ を取り下げる
			name: "when IRQ is disabled by $4010, clear DMC IRQ and release IRQ",
			operate: func(t *testing.T, a *apu) {
				t.Helper()

				a.writeRegister(0x4010, 0x8F)
				a.writeRegister(0x4013, 0x00)
				a.writeRegister(0x4015, 0x10)
				runAPUWithDMC(t, a, dmcLoadCycles)
				a.writeRegister(0x4010, 0x0F)
			},
			wantCalls:  []string{"read $C000", "irq true", "irq false"},
			wantStatus: 0x00,
		},
		{
			// 最後のバイトがサンプルバッファに残っているうちに $4015 で始め直すと、その場では読まない。
			// 次の読み出しはバッファが空になってからのリロード DMA
			name: "when DMC is restarted while sample buffer is filled, read after the buffer empties",
			operate: func(t *testing.T, a *apu) {
				t.Helper()

				a.writeRegister(0x4010, 0x0F)
				a.writeRegister(0x4013, 0x00) // 1 バイト
				a.writeRegister(0x4015, 0x10)
				runAPUWithDMC(t, a, dmcLoadCycles) // 1 バイト目を読んで終わる（バッファには残っている）
				a.writeRegister(0x4015, 0x10)      // 始め直す
				runAPUWithDMC(t, a, 54*7)          // 8 刻み目でバッファが空になり、読む（1 バイトなのでまた終わる）
			},
			wantCalls:  []string{"read $C000", "read $C000"},
			wantStatus: 0x00,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := &fakeAPUBus{}
			a := newAPU(b, 0)
			tt.operate(t, a)
			if !reflect.DeepEqual(b.calls, tt.wantCalls) {
				t.Errorf("wrong bus calls\nwant:%#v\ngot :%#v", tt.wantCalls, b.calls)
			}
			if got := a.readStatus(); got != tt.wantStatus {
				t.Errorf("wrong status\nwant:%#02x\ngot :%#02x", tt.wantStatus, got)
			}
		})
	}
}

func TestAPUDMCSound(t *testing.T) {
	t.Parallel()

	// $FF を流すと出力レベルが +2 ずつ上がり、$00 を流すと -2 ずつ下がる。出力の変化がミキサーへ届くことを確かめる
	tests := []struct {
		name   string
		sample byte
		wantUp bool // 出力（サンプル）が最初より大きくなるか
	}{
		{name: "when sample bits are all 1, output rises", sample: 0xFF, wantUp: true},
		{name: "when sample bits are all 0, output falls", sample: 0x00, wantUp: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newAPU(&fakeAPUBus{sample: tt.sample}, testSampleRate)
			a.writeRegister(0x4011, 64)
			a.writeRegister(0x4010, 0x0F)
			a.writeRegister(0x4013, 0xFF)
			a.writeRegister(0x4015, 0x10)
			// フィルタを通す前の変化を見るため、最初の数サンプルと、少し進めたあとのサンプルを比べる（90 Hz のハイパスが効く前）
			runAPUWithDMC(t, a, 2000)
			samples := a.takeAudio()
			first := samples[0]
			last := samples[len(samples)-1]
			if got := last > first; got != tt.wantUp {
				t.Errorf("wrong direction\nwant:rises = %v\ngot :first %v, last %v", tt.wantUp, first, last)
			}
		})
	}
}

func TestAPUCPUCycles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		runs []int // run に渡す CPU サイクル数
		want uint64
	}{
		{name: "when power on, return 0", want: 0},
		{name: "when run several times, return total cycles", runs: []int{7, 2, 513}, want: 522},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newAPU(&fakeAPUBus{}, 0)
			for _, c := range tt.runs {
				a.run(c)
			}
			if got := a.cpuCycles(); got != tt.want {
				t.Errorf("wrong cycles\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestAPUDMCDisableDelay(t *testing.T) {
	t.Parallel()

	// $4015 で無効にしてから残りバイトが 0 になるまでの CPU サイクル数。$4015 の bit 4 はすぐ 0 になる。
	// 書いたのと同じ APU サイクルでタイマーが周期を入れ直すときは、さらに 1 APU サイクル遅れる（Explicit DMA Abort）
	tests := []struct {
		name          string
		writeCycle    uint64 // $4015 を書く CPU サイクル（偶数が get）
		timerValue    uint16 // 書いたサイクルのあとのタイマー（0 なら次のサイクルで入れ直す。周期 54 で入れ直すと 53、その次のサイクルで 52）
		timerReloaded bool   // 書いたサイクルでタイマーが入れ直したか
		want          int
	}{
		{name: "when $4015 is written on a get cycle, clear bytes remaining after 3 CPU cycles", writeCycle: 100, timerValue: 20, want: 3},
		{name: "when $4015 is written on a put cycle, clear bytes remaining after 2 CPU cycles", writeCycle: 101, timerValue: 20, want: 2},
		{name: "when the timer reloads on the next put cycle, clear bytes remaining after 5 CPU cycles", writeCycle: 100, timerValue: 0, want: 5},
		{name: "when the timer reloaded on the written get cycle, clear bytes remaining after 5 CPU cycles", writeCycle: 100, timerValue: 53, timerReloaded: true, want: 5},
		{name: "when the timer reloaded on the previous get cycle, clear bytes remaining after 4 CPU cycles", writeCycle: 101, timerValue: 52, want: 4},
		{name: "when the timer reloads two cycles after a put cycle, clear bytes remaining after 2 CPU cycles", writeCycle: 101, timerValue: 1, want: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newAPU(&fakeAPUBus{}, 0)
			a.writeRegister(0x4010, 0x0F) // 周期 54
			a.dmc.bytesRemaining, a.dmc.bufferFilled = 10, true
			a.dmc.timerValue, a.dmc.timerReloaded = tt.timerValue, tt.timerReloaded
			// バスは読み書きの前に APU を 1 サイクル進めるので、書き込みのときの cycles は書き込みのサイクルの次の番号
			a.cycles = tt.writeCycle + 1
			a.writeRegister(0x4015, 0x00)
			checkEqual(t, "$4015 bit 4 right after the write", byte(0), a.peekStatus()&0x10)
			got := 0
			for a.dmc.bytesRemaining > 0 {
				if got > 10 {
					t.Fatalf("wrong cycles until bytes remaining is cleared\nwant:%d\ngot :over %d", tt.want, got)
				}
				a.run(1)
				got++
			}
			checkEqual(t, "cycles until bytes remaining is cleared", tt.want, got)
		})
	}
}

func TestAPUDMCReenableCancelsDisable(t *testing.T) {
	t.Parallel()

	// 無効にするのを待っているあいだに有効にし直すと、待ちは取り消され、残りバイトは 0 にならない
	a := newAPU(&fakeAPUBus{}, 0)
	a.dmc.bytesRemaining, a.dmc.bufferFilled, a.dmc.timerValue = 10, true, 20
	a.cycles = 101 // 書き込みのサイクルは 100（get）
	a.writeRegister(0x4015, 0x00)
	a.run(1)
	a.writeRegister(0x4015, 0x10)
	a.run(dmcDisableDelayGet + dmcDisableDelayOnTimerReload)
	checkEqual(t, "bytes remaining", uint16(10), a.dmc.bytesRemaining)
	checkEqual(t, "$4015 bit 4", byte(0x10), a.peekStatus()&0x10)
}

func TestAPUDMCImplicitAbort(t *testing.T) {
	t.Parallel()

	// 1 バイトのサンプルを、タイマーが入れ直す 4 APU サイクル前に $4015 で始める。ロード DMA で読み終えたあと、
	// その入れ直しで出力サイクルが終わると、読み出しをしない 1 サイクルだけの DMA を頼む（Implicit DMA Abort）
	tests := []struct {
		name        string
		writeCycle  uint64 // $4015 を書く CPU サイクル（偶数が get）
		untilReload uint16 // 書いたサイクルのあと、タイマーが入れ直すまでの CPU サイクル数
		loop        bool
		// want は、書いてから i 回目の CPU サイクルの前（バスが DMA を見る時点）に 1 サイクルだけの DMA を頼んでいた i。
		// 入れ直すサイクルのタイマーで頼むので、その次のサイクルの前（untilReload + 1）になる
		want []int
	}{
		{name: "when written on a get cycle 8 cycles before the reload, request a one-cycle DMA", writeCycle: 100, untilReload: 8, want: []int{9}},
		{name: "when written on a put cycle 7 cycles before the reload, request a one-cycle DMA", writeCycle: 101, untilReload: 7, want: []int{8}},
		{name: "when written on a get cycle 9 cycles before the reload, request no DMA", writeCycle: 100, untilReload: 9},
		{name: "when written on a put cycle 8 cycles before the reload, request no DMA", writeCycle: 101, untilReload: 8},
		{name: "when the sample loops, request no one-cycle DMA", writeCycle: 100, untilReload: 8, loop: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newAPU(&fakeAPUBus{}, 0)
			control := byte(0x0F) // 周期 54
			if tt.loop {
				control |= 0x40
			}
			a.writeRegister(0x4010, control)
			a.writeRegister(0x4013, 0x00) // 1 バイト
			a.dmc.bitsRemaining = 1       // 次の入れ直しで出力サイクルが終わる
			a.dmc.timerValue = tt.untilReload - 1
			a.cycles = tt.writeCycle + 1
			a.writeRegister(0x4015, 0x10)
			var got []int
			for i := 1; i <= 12; i++ {
				if _, ok := a.dmcRequest(); ok {
					if a.dmc.oneCycleDMA {
						got = append(got, i)
					} else {
						a.dmcFill(0x00) // ロード DMA・リロード DMA はすぐ読む
					}
				}
				a.run(1)
			}
			if !reflect.DeepEqual(tt.want, got) {
				t.Errorf("wrong one-cycle DMA requests\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
