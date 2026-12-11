package nes

import (
	"errors"
	"fmt"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// testProgram は NMI を有効にし、コントローラ 1 の A ボタンを $0010 へ、コントローラ 2 の A ボタンを
// $0011 へ写し続けるプログラム。NMI のたびに $0020 を 1 増やす。
var testProgram = []byte{
	0xA9, 0x80, // $8000 LDA #$80
	0x8D, 0x00, 0x20, // STA $2000（NMI を有効にする）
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
	0x4C, 0x05, 0x80, // JMP $8005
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
			name:       "when ROM is iNES with mapper 1, detect it but fail to create NES",
			rom:        func(t *testing.T) []byte { t.Helper(); return buildROM(t, 2, 1, 0x10, 0) },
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
		{name: "when pad 1 A is pressed in second frame, program reads it", inputs: [][2]machine.Buttons{{}, {a, 0}}, wantA: [2]byte{1, 0}, wantNMIs: 1},
		{name: "when pad 2 A is pressed in second frame, program reads it", inputs: [][2]machine.Buttons{{}, {0, a}}, wantA: [2]byte{0, 1}, wantNMIs: 1},
		{name: "when A is released in third frame, program reads it", inputs: [][2]machine.Buttons{{a, a}, {a, a}, {}}, wantA: [2]byte{0, 0}, wantNMIs: 2},
		// VBlank の NMI はスキャンライン 241 なので、画面を返した（ライン 240）あとの次の RunFrame の中で起きる
		{name: "when run 10 frames, NMI occurs once per frame", inputs: make([][2]machine.Buttons, 10), wantA: [2]byte{0, 0}, wantNMIs: 9},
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

func TestNESInfoAndState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		check   func(m machine.Machine) error // 返したエラーを wantErr と比べる
		wantErr error
	}{
		{
			name: "when Info is called, return NES and NTSC frame rate",
			check: func(m machine.Machine) error {
				if got, want := m.Info(), (machine.Info{System: machine.SystemNES, FPS: 60.0988}); got != want {
					return fmt.Errorf("wrong info: want %v, got %v", want, got)
				}
				return nil
			},
		},
		{
			name: "when SaveState is called, return not supported",
			check: func(m machine.Machine) error {
				_, err := m.SaveState()
				return err
			},
			wantErr: errStateNotSupported,
		},
		{
			name:    "when LoadState is called, return not supported",
			check:   func(m machine.Machine) error { return m.LoadState(nil) },
			wantErr: errStateNotSupported,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.check(newTestNES(t, 0))
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
		})
	}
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
			want:    0xFF, // 電源投入時に入っている値（nestest.log に合わせたもの）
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
			name: "when $4015 is read after frame IRQ, CPU IRQ line is released",
			operate: func(n *nes) {
				n.apu.run(frameFourStepIRQ1Cycle)
				n.bus.read(0x4015)
			},
			wantIRQ: false,
		},
		{
			// PPU の NMI はバスを通して CPU の NMI の線に届く
			name: "when NMI is enabled during VBlank, CPU receives NMI via bus",
			operate: func(n *nes) {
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
			checkEqual(t, "NMI", tt.wantNMI, n.cpu.shouldNMI)
		})
	}
}
