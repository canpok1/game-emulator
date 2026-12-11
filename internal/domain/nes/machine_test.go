package nes

import (
	"errors"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// testProgram は NMI を有効にし、コントローラ 1 の A ボタンを $0010 へ写し続けるプログラム。
// NMI のたびに $0020 を 1 増やす。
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
		wantDetect bool
		wantErr    bool
		wantErrIs  error // nil でなければ errors.Is で確かめる
	}{
		{name: "when ROM is iNES with mapper 0, detect it and create NES", rom: buildProgramROM, wantDetect: true},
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := Factory{}
			rom := tt.rom(t)
			checkEqual(t, "system", machine.SystemNES, f.System())
			checkEqual(t, "detect", tt.wantDetect, f.Detect("game.nes", rom))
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
		inputs   []machine.Buttons // RunFrame ごとのコントローラ 1 の入力
		wantA    byte              // 最後の RunFrame のあとの $0010
		wantNMIs byte              // 最後の RunFrame のあとの $0020
	}{
		// 最初の RunFrame は前のフレームが無いので入力を使わない
		{name: "when A is pressed only in first frame, ignore it", inputs: []machine.Buttons{a}, wantA: 0, wantNMIs: 0},
		{name: "when A is pressed in second frame, program reads it", inputs: []machine.Buttons{0, a}, wantA: 1, wantNMIs: 1},
		{name: "when A is released in third frame, program reads it", inputs: []machine.Buttons{a, a, 0}, wantA: 0, wantNMIs: 2},
		// VBlank の NMI はスキャンライン 241 なので、画面を返した（ライン 240）あとの次の RunFrame の中で起きる
		{name: "when run 10 frames, NMI occurs once per frame", inputs: make([]machine.Buttons, 10), wantA: 0, wantNMIs: 9},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := newTestNES(t, 0)
			for _, in := range tt.inputs {
				m.RunFrame(machine.Input{Pads: [4]machine.Buttons{in}})
			}
			mem := m.(machine.MemoryReader)
			checkEqual(t, "$0010", tt.wantA, mem.ReadMemory(0x0010))
			checkEqual(t, "$0020", tt.wantNMIs, mem.ReadMemory(0x0020))
		})
	}
}

func TestNESOutput(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		sampleRate int
		minSamples int // 2 フレーム目の音のサンプル数の範囲（48 kHz ÷ 60.0988 fps ≒ 799）
		maxSamples int
	}{
		{name: "when sample rate is 0, return no audio", sampleRate: 0, minSamples: 0, maxSamples: 0},
		{name: "when sample rate is 48000, return about 799 samples per frame", sampleRate: 48000, minSamples: 790, maxSamples: 810},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := newTestNES(t, tt.sampleRate)
			m.RunFrame(machine.Input{})
			out := m.RunFrame(machine.Input{})
			checkEqual(t, "frame size", "(0,0)-(256,240)", out.Frame.Bounds().String())
			if n := len(out.Audio); n < tt.minSamples || n > tt.maxSamples {
				t.Errorf("wrong number of samples\nwant:%v to %v\ngot :%v", tt.minSamples, tt.maxSamples, n)
			}
			for _, s := range out.Audio {
				if s.L != s.R {
					t.Fatalf("wrong stereo sample\nwant:same left and right\ngot :%#v", s)
				}
			}
		})
	}
}

func TestNESInfoAndState(t *testing.T) {
	t.Parallel()

	m := newTestNES(t, 0)
	checkEqual(t, "info", machine.Info{System: machine.SystemNES, FPS: 60.0988}, m.Info())
	if _, err := m.SaveState(); !errors.Is(err, errStateNotSupported) {
		t.Errorf("wrong save error\nwant:%v\ngot :%v", errStateNotSupported, err)
	}
	if err := m.LoadState(nil); !errors.Is(err, errStateNotSupported) {
		t.Errorf("wrong load error\nwant:%v\ngot :%v", errStateNotSupported, err)
	}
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
			// APU のフレーム割り込みはバスを通して CPU の IRQ の線に届く
			name:    "when frame IRQ flag is set, CPU receives IRQ via bus",
			operate: func(n *nes) { n.apu.run(29828) },
			wantIRQ: true,
		},
		{
			// 実行ログ用の読み出しは APU の状態を変えない
			name: "when $4015 is peeked after frame IRQ, keep IRQ",
			operate: func(n *nes) {
				n.apu.run(29828)
				n.bus.peek(0x4015)
			},
			wantIRQ: true,
		},
		{
			name: "when $4015 is read after frame IRQ, CPU IRQ line is released",
			operate: func(n *nes) {
				n.apu.run(29828)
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

			cart, err := newCartridge(buildProgramROM(t))
			if err != nil {
				t.Fatalf("failed to create cartridge: %v", err)
			}
			n := newNES(cart, 0)
			tt.operate(n)
			checkEqual(t, "IRQ line", tt.wantIRQ, n.cpu.irqLine)
			checkEqual(t, "NMI", tt.wantNMI, n.cpu.shouldNMI)
		})
	}
}
