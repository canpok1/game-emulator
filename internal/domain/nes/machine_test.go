package nes

import (
	"errors"
	"image"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// testProgram は NMI を有効にし、コントローラ 1 の A ボタンを $0010 へ、コントローラ 2 の A ボタンを
// $0011 へ写し続けるプログラム。NMI のたびに $0020 を 1 増やす。
var testProgram = []byte{
	0xA9, 0x80, // $8000 LDA #$80
	0x8D, 0x00, 0x20, // STA $2000（NMI を有効にする。電源投入直後は無視されるので、ループのたびに書く）
	0xA9, 0x01, // $8005 LDA #$01
	0x8D, 0x16, 0x40, // STA $4016（ストローブ）
	0xA9, 0x00, // LDA #$00
	0x8D, 0x16, 0x40, // STA $4016
	0xAD, 0x16, 0x40, // LDA $4016（A ボタン）
	0x29, 0x01, // AND #$01
	0x8D, 0x10, 0x00, // STA $0010
	0xAD, 0x17, 0x40, // LDA $4017（コントローラ 2 の A ボタン）
	0x29, 0x01, // AND #$01
	0x8D, 0x11, 0x00, // STA $0011
	0x4C, 0x00, 0x80, // JMP $8000
}

// testNMIHandler は $0020 を 1 増やして戻る（$8100 に置く）。
var testNMIHandler = []byte{0xEE, 0x20, 0x00, 0x40} // INC $0020; RTI

// buildProgramROM は testProgram を $8000、testNMIHandler を $8100 に置いた 32KB の ROM を作る。
func buildProgramROM(t *testing.T) []byte {
	t.Helper()

	rom := buildROM(t, 2, 1, 0, 0)
	prg := rom[16:]
	copy(prg[0x0000:], testProgram)
	copy(prg[0x0100:], testNMIHandler)
	// NMI → $8100、RESET → $8000、IRQ → $8100
	copy(prg[0x7FFA:], []byte{0x00, 0x81, 0x00, 0x80, 0x00, 0x81})
	return rom
}

func newTestNES(t *testing.T, sampleRate int) machine.Machine {
	t.Helper()

	m, err := Factory{}.New(buildProgramROM(t), machine.Options{SampleRate: sampleRate})
	if err != nil {
		t.Fatalf("failed to create NES: %v", err)
	}
	return m
}

func TestFactory(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		rom        func(t *testing.T) []byte
		fileName   string // 空なら game.nes
		wantDetect bool
		wantErr    bool
		wantErrIs  error // nil でなければ errors.Is で確かめる
	}{
		{name: "when ROM is iNES with mapper 0, detect it and create NES", rom: buildProgramROM, wantDetect: true},
		{
			// 判定は中身だけで、ファイル名（拡張子）は見ない
			name:       "when ROM is iNES with other extension, detect it and create NES",
			fileName:   "game.gb",
			rom:        buildProgramROM,
			wantDetect: true,
		},
		{
			name:       "when ROM is iNES with unsupported mapper, detect it but fail to create NES",
			rom:        func(t *testing.T) []byte { t.Helper(); return buildROM(t, 2, 1, 0x20, 0) },
			wantDetect: true,
			wantErr:    true,
			wantErrIs:  errUnsupportedMapper,
		},
		{
			name:       "when ROM is not iNES, do not detect it",
			rom:        func(*testing.T) []byte { return []byte("not a NES ROM") },
			wantDetect: false,
			wantErr:    true,
		},
		{
			name:       "when ROM is nil, do not detect it",
			rom:        func(*testing.T) []byte { return nil },
			wantDetect: false,
			wantErr:    true,
		},
		{
			// 判定は先頭の 4 バイトだけを見る。ヘッダが足りないことは作るときに分かる
			name:       "when ROM is shorter than iNES header, detect it but fail to create NES",
			rom:        func(*testing.T) []byte { return []byte("NES\x1a") },
			wantDetect: true,
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := Factory{}
			rom := tt.rom(t)
			checkEqual(t, "system", machine.SystemNES, f.System())
			name := tt.fileName
			if name == "" {
				name = "game.nes"
			}
			checkEqual(t, "detect", tt.wantDetect, f.Detect(name, rom))
			_, err := f.New(rom, machine.Options{})
			checkEqual(t, "error", tt.wantErr, err != nil)
			if tt.wantErrIs != nil && !errors.Is(err, tt.wantErrIs) {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErrIs, err)
			}
		})
	}
}

func TestNESRunFrame(t *testing.T) {
	t.Parallel()

	a := machine.Buttons(0).With(machine.ButtonA)
	tests := []struct {
		name     string
		inputs   [][2]machine.Buttons // RunFrame ごとのコントローラ 1・2 の入力
		wantA    [2]byte              // 最後の RunFrame のあとの $0010・$0011
		wantNMIs byte                 // 最後の RunFrame のあとの $0020
	}{
		// 最初の RunFrame は前のフレームが無いので入力を使わない
		{name: "when A is pressed only in first frame, ignore it", inputs: [][2]machine.Buttons{{a, a}}, wantA: [2]byte{0, 0}, wantNMIs: 0},
		// 電源投入直後の $2000 への書き込みは最初のプリレンダーラインまで無視されるので、最初の VBlank では NMI が出ない
		{name: "when pad 1 A is pressed in second frame, program reads it", inputs: [][2]machine.Buttons{{}, {a, 0}}, wantA: [2]byte{1, 0}, wantNMIs: 0},
		{name: "when pad 2 A is pressed in second frame, program reads it", inputs: [][2]machine.Buttons{{}, {0, a}}, wantA: [2]byte{0, 1}, wantNMIs: 0},
		{name: "when A is released in third frame, program reads it", inputs: [][2]machine.Buttons{{a, a}, {a, a}, {}}, wantA: [2]byte{0, 0}, wantNMIs: 1},
		// VBlank の NMI はスキャンライン 241 なので、画面を返した（ライン 240）あとの次の RunFrame の中で起きる
		{name: "when run 10 frames, NMI occurs once per frame after the first VBlank", inputs: make([][2]machine.Buttons, 10), wantA: [2]byte{0, 0}, wantNMIs: 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := newTestNES(t, 0)
			for _, in := range tt.inputs {
				m.RunFrame(machine.Input{Pads: [4]machine.Buttons{in[0], in[1]}})
			}
			mem := m.(machine.MemoryReader)
			checkEqual(t, "$0010", tt.wantA[0], mem.ReadMemory(0x0010))
			checkEqual(t, "$0011", tt.wantA[1], mem.ReadMemory(0x0011))
			checkEqual(t, "$0020", tt.wantNMIs, mem.ReadMemory(0x0020))
		})
	}
}

func TestNESOutput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		sampleRate int
		minSamples int // 2〜4 フレーム目の音のサンプル数の合計の範囲（48 kHz ÷ 60.0988 fps × 3 ≒ 2396）
		maxSamples int
	}{
		{name: "when sample rate is 0, return no audio", sampleRate: 0, minSamples: 0, maxSamples: 0},
		{name: "when sample rate is 48000, return about 799 samples per frame", sampleRate: 48000, minSamples: 2394, maxSamples: 2398},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := newTestNES(t, tt.sampleRate)
			m.RunFrame(machine.Input{})
			total := 0
			for range 3 {
				out := m.RunFrame(machine.Input{})
				checkEqual(t, "frame size", "(0,0)-(256,240)", out.Frame.Bounds().String())
				total += len(out.Audio)
				for _, s := range out.Audio {
					if s.L != s.R {
						t.Fatalf("wrong stereo sample\nwant:same left and right\ngot :%#v", s)
					}
				}
			}
			if total < tt.minSamples || total > tt.maxSamples {
				t.Errorf("wrong number of samples\nwant:%v to %v\ngot :%v", tt.minSamples, tt.maxSamples, total)
			}
		})
	}
}

func TestNESInfo(t *testing.T) {
	t.Parallel()

	want := machine.Info{System: machine.SystemNES, FPS: 60.0988, Visible: image.Rect(8, 8, 248, 232)}
	checkEqual(t, "info", want, newTestNES(t, 0).Info())
}

func TestNESReadMemory(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		prepare func(n *nes)
		addr    uint32
		want    byte
		check   func(t *testing.T, n *nes) // 読んだあとの状態を確かめる。nil なら確かめない
	}{
		{
			name:    "when RAM is read, return its value",
			prepare: func(n *nes) { n.bus.write(0x0123, 0x45) },
			addr:    0x0123,
			want:    0x45,
		},
		{
			name:    "when PRG-ROM is read, return its value",
			prepare: func(*nes) {},
			addr:    0x8000,
			want:    0xA9, // testProgram の先頭（LDA #$80）
		},
		{
			name:    "when address is out of CPU space, return 0",
			prepare: func(n *nes) { n.bus.write(0x0000, 0x45) },
			addr:    0x10000,
			want:    0,
		},
		{
			// 読み出しの副作用（VBlank フラグを下ろす）を起こさない
			name:    "when $2002 is read during VBlank, keep VBlank flag",
			prepare: func(n *nes) { n.ppu.status.vblank = true },
			addr:    0x2002,
			want:    0x00, // PPU のレジスタは読まずに 0 を返す
			check: func(t *testing.T, n *nes) {
				t.Helper()
				checkEqual(t, "VBlank flag", true, n.ppu.status.vblank)
			},
		},
		{
			// 読み出しの副作用（フレーム割り込みフラグを下ろす）を起こさない
			name:    "when $4015 is read after frame IRQ, keep IRQ",
			prepare: func(n *nes) { n.apu.run(frameFourStepIRQ1Cycle) },
			addr:    0x4015,
			want:    0x40, // フレーム割り込みフラグ（読んでも下ろさない）
			check: func(t *testing.T, n *nes) {
				t.Helper()
				checkEqual(t, "IRQ line", true, n.cpu.irqLine)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			tt.prepare(n)
			checkEqual(t, "value", tt.want, n.ReadMemory(tt.addr))
			if tt.check != nil {
				tt.check(t, n)
			}
		})
	}
}

// newTestNESInternal は buildProgramROM を差した電源投入直後の NES を、中を見られる形で作る。
func newTestNESInternal(t *testing.T) *nes {
	t.Helper()

	cart, err := newCartridge(buildProgramROM(t))
	if err != nil {
		t.Fatalf("failed to create cartridge: %v", err)
	}
	return newNES(cart, 0)
}

func TestNESInterruptWiring(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		operate func(n *nes)
		wantIRQ bool
		wantNMI bool
	}{
		{
			name:    "when nothing is done after power-on, CPU receives no interrupt",
			operate: func(*nes) {},
		},
		{
			// APU のフレーム割り込みはバスを通して CPU の IRQ の線に届く
			name:    "when frame IRQ flag is set, CPU receives IRQ via bus",
			operate: func(n *nes) { n.apu.run(frameFourStepIRQ1Cycle) },
			wantIRQ: true,
		},
		{
			// 実行ログ用の読み出しは APU の状態を変えない
			name: "when $4015 is peeked after frame IRQ, keep IRQ",
			operate: func(n *nes) {
				n.apu.run(frameFourStepIRQ1Cycle)
				n.bus.peek(0x4015)
			},
			wantIRQ: true,
		},
		{
			// フラグは読んだ次の get サイクルの頭で下りる。フラグが立つ 3 サイクルが過ぎてから読む
			name: "when $4015 is read after frame IRQ, CPU IRQ line is released at the next get cycle",
			operate: func(n *nes) {
				n.apu.run(frameFourStepEndCycle)
				n.bus.read(0x4015)
				n.apu.run(2)
			},
			wantIRQ: false,
		},
		{
			// PPU の NMI はバスを通して CPU の NMI の線に届く
			name: "when NMI is enabled during VBlank, CPU receives NMI via bus",
			operate: func(n *nes) {
				n.ppu.ignoreWrites = false
				n.ppu.status.vblank = true
				n.bus.write(0x2000, 0x80)
			},
			wantNMI: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			tt.operate(n)
			checkEqual(t, "IRQ line", tt.wantIRQ, n.cpu.irqLine)
			// NMI は線の状態を見る（割り込むかは CPU がサイクルの終わりに決める）
			checkEqual(t, "NMI line", tt.wantNMI, n.cpu.nmiLevel)
		})
	}
}

// ppuPosition は PPU の位置（スキャンライン・ドット）をフレームの頭からのドット数にする（比べるため）。
func ppuPosition(p *ppu) int {
	p.catchUp()
	return int(p.scanline)*(ppuDotsPerLine) + int(p.dot)
}

// movePPU は PPU の位置を変える。それまでに先送りした分は、変える前に計算しておく。
func movePPU(p *ppu, scanline, dot uint16) {
	p.catchUp()
	p.scanline, p.dot = scanline, dot
	p.deferLimit = 0 // 前の位置で決めた先送りの長さを捨てる
}

func TestNESTick(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		ppuDelayCycles int
		wantPPUDots    int // tick（読み書きの前）で進むドット数
		wantEndDots    int // tickEnd（読み書きのあと）で進むドット数
		wantDelay      int
	}{
		{name: "when PPU is running, advance PPU 2 dots and APU 1 cycle before access and 1 dot after", ppuDelayCycles: 0, wantPPUDots: 2, wantEndDots: 1, wantDelay: 0},
		{name: "when PPU is delayed after power-on, advance only APU and count down the delay", ppuDelayCycles: 2, wantPPUDots: 0, wantEndDots: 0, wantDelay: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			n.ppuDelayCycles = tt.ppuDelayCycles
			movePPU(n.ppu, 10, 0)
			before, apuBefore, cyclesBefore := ppuPosition(n.ppu), n.apu.cpuCycles(), n.cycles
			n.tick()
			checkEqual(t, "PPU dots", tt.wantPPUDots, ppuPosition(n.ppu)-before)
			checkEqual(t, "APU cycles", uint64(1), n.apu.cpuCycles()-apuBefore)
			checkEqual(t, "cycles", 1, n.cycles-cyclesBefore)
			checkEqual(t, "PPU delay", tt.wantDelay, n.ppuDelayCycles)
			n.tickEnd()
			checkEqual(t, "PPU dots after access", tt.wantPPUDots+tt.wantEndDots, ppuPosition(n.ppu)-before)
			checkEqual(t, "APU cycles after access", uint64(1), n.apu.cpuCycles()-apuBefore)
		})
	}
}

func TestNESStepCycles(t *testing.T) {
	t.Parallel()

	// 電源投入の RESET を済ませ、PC が LDA #$80（2 サイクル）を指す NES で 1 命令進める
	tests := []struct {
		name          string
		frameEnded    bool // 画面を描き終えたところか
		wantPPUDots   int
		wantAPUCycles uint64
	}{
		{name: "when an instruction runs, advance PPU and APU by the instruction cycles", wantPPUDots: 2 * 3, wantAPUCycles: 2},
		{name: "when an instruction runs at frame end, advance PPU and APU by the instruction cycles", frameEnded: true, wantPPUDots: 2 * 3, wantAPUCycles: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			n.step(machine.Input{})
			n.bus.applySkippedCycles()
			movePPU(n.ppu, 10, 0)
			n.frameEnded = tt.frameEnded
			before, apuBefore := ppuPosition(n.ppu), n.apu.cpuCycles()
			if n.step(machine.Input{}) {
				t.Fatalf("wrong frame end\nwant:false\ngot :true")
			}
			n.bus.applySkippedCycles()
			checkEqual(t, "PPU dots", tt.wantPPUDots, ppuPosition(n.ppu)-before)
			checkEqual(t, "APU cycles", tt.wantAPUCycles, n.apu.cpuCycles()-apuBefore)
			checkEqual(t, "PC", uint16(0x8002), n.cpu.pc)
		})
	}
}

func TestNESFrameEndInInstruction(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		dot  uint16 // ライン 239 のこのドットから LDA #$80（2 サイクル = 6 ドット）を始める
	}{
		{name: "when frame ends in the first cycle of an instruction, finish the instruction and return", dot: 340},
		{name: "when frame ends in the last cycle of an instruction, return after the instruction", dot: 335},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			n.step(machine.Input{})
			movePPU(n.ppu, ppuPostRenderLine-1, tt.dot)
			n.ppu.rendered = false
			if !n.step(machine.Input{}) {
				t.Fatalf("wrong frame end\nwant:true\ngot :false")
			}
			checkEqual(t, "PC", uint16(0x8002), n.cpu.pc)
			checkEqual(t, "frame ended", true, n.frameEnded)
			checkEqual(t, "frame ready", false, n.frameReady)
		})
	}
}

func TestNESOAMDMAStall(t *testing.T) {
	t.Parallel()

	// RAM に置いた STA $4014（4 サイクル目に書く）と NOP を実行する。OAMDMA は次の命令の最初の読み出しで CPU を止めて行う
	tests := []struct {
		name      string
		apuCycles uint64 // 命令を始める前の APU のサイクル数
		want      int    // NOP のサイクル数（止まるサイクルを含む）
	}{
		{name: "when the cycle after the write is a get cycle, NOP takes 2 + 514 cycles", apuCycles: 100, want: 2 + 514},
		{name: "when the cycle after the write is a put cycle, NOP takes 2 + 513 cycles", apuCycles: 101, want: 2 + 513},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := newTestNESInternal(t)
			n.step(machine.Input{})
			copy(n.bus.ram[0x0300:], []byte{0x8D, 0x14, 0x40, 0xEA}) // STA $4014; NOP
			for i := range 256 {
				n.bus.ram[0x0200+i] = byte(i)
			}
			n.ppu.oamAddr = 0x10
			n.cpu.pc = 0x0300
			n.cpu.a = 0x02
			n.apu.cycles = tt.apuCycles
			checkEqual(t, "STA cycles", 4, n.cpu.step())
			checkEqual(t, "NOP cycles", tt.want, n.cpu.step())
			// OAM[$10] にページの先頭、OAM[$0F] にページの最後が入り、OAMADDR は一周して戻る
			checkEqual(t, "OAM[$10]", byte(0x00), n.ppu.oam[0x10])
			checkEqual(t, "OAM[$11]", byte(0x01), n.ppu.oam[0x11])
			checkEqual(t, "OAM[$0F]", byte(0xFF), n.ppu.oam[0x0F])
			checkEqual(t, "OAMADDR", byte(0x10), n.ppu.oamAddr)
			// OAM[$1E] は属性のバイトなので bit 2〜4 が落ちる（$0E → $02）
			checkEqual(t, "OAM[$1E]", byte(0x02), n.ppu.oam[0x1E])
			// DMA も $2004 に書くので、PPU の I/O ラッチは最後に写した値になる（ラッチは PPU のどのポートへの書き込みでも変わる）
			checkEqual(t, "I/O latch", byte(0xFF), n.ppu.ioLatch)
		})
	}
}
