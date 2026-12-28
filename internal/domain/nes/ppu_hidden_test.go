package nes

import (
	"math/rand/v2"
	"os"
	"reflect"
	"slices"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// TestPPUHiddenFrame は、画面を使わないフレームを進めた状態が 1 ドットずつ進めた状態と同じになり、次の画面を使うフレームも同じに描けるかを確かめる。
func TestPPUHiddenFrame(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		ctrl byte
		mask byte
		// sparse は、ほとんどのスプライトを画面の外に置くか（ふつうのゲームに近い）
		sparse  bool
		oamAddr byte
	}{
		{name: "when background and sprites are shown, match dot by dot", mask: 0x1E},
		{name: "when few sprites are on screen, match dot by dot", mask: 0x1E, sparse: true},
		{name: "when sprites are 8x16, match dot by dot", ctrl: 0x30, mask: 0x1E, sparse: true},
		{name: "when only background is shown, match dot by dot", mask: 0x0A},
		{name: "when only sprites are shown, match dot by dot", mask: 0x14, sparse: true},
		{name: "when rendering is off, match dot by dot", mask: 0x00},
		{name: "when OAMADDR is not 0, match dot by dot", mask: 0x1E, oamAddr: 0x43},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			for seed := range uint64(8) {
				newPPU := func() *ppu {
					p, _ := newRandomPPU(t, seed, tt.ctrl, tt.mask)
					if tt.sparse {
						for i := range oamSprites {
							if i%8 != int(seed) {
								p.writeOAM(byte(i*oamBytesPerSprite), 0xF8)
							}
						}
					}
					p.oamAddr = tt.oamAddr
					return p
				}
				want, got := newPPU(), newPPU()
				for frame := range 6 {
					got.hidden = frame%3 != 2
					runToFrameReady(want, func(dots int) bool { return stepByDot(want, dots) })
					runToFrameReady(got, got.run)
					if got.hidden {
						if w, g := want.state(), got.state(); !reflect.DeepEqual(w, g) {
							t.Fatalf("wrong state; seed: %d, frame: %d\nwant:%+v\ngot :%+v", seed, frame, w, g)
						}
						continue
					}
					if !checkSamePPU(t, want, got) {
						t.Fatalf("PPU differs; seed: %d, frame: %d", seed, frame)
					}
				}
			}
		})
	}
}

// runToFrameReady は、run で 1 ラインぶんずつ、画面ができるまで進める。
func runToFrameReady(p *ppu, run func(dots int) bool) {
	for !run(ppuDotsPerLine - int(p.dot)) {
	}
}

// TestNESSkipFrame は、画面を使わないフレーム（machine.Input.SkipFrame）を混ぜても、音・ステートと、画面を使うフレームの画面が変わらないかを確かめる。
func TestNESSkipFrame(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		rom  string
	}{
		{name: "when AccuracyCoin runs, match without skipping", rom: "../../../test/roms/accuracycoin/AccuracyCoin.nes"},
		{name: "when MMC1 test runs, match without skipping", rom: "../../../test/roms/mmc1-test/mmc1.nes"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom, err := os.ReadFile(tt.rom)
			if err != nil {
				t.Fatalf("failed to read ROM; path: %v: %v", tt.rom, err)
			}
			newMachine := func() *nes {
				cart, err := newCartridge(rom)
				if err != nil {
					t.Fatalf("failed to create cartridge: %v", err)
				}
				return newNES(cart, testSampleRate)
			}
			want, got := newMachine(), newMachine()

			r := rand.New(rand.NewPCG(2, 0))
			var in machine.Input
			for frame := range 400 {
				if frame%5 == 0 {
					in.Pads[0] = 0
					if frame > 60 {
						in.Pads[0] = machine.Buttons(1 << r.IntN(13))
					}
				}
				skipIn := in
				skipIn.SkipFrame = r.IntN(8) != 0
				wantOut, gotOut := want.RunFrame(in), got.RunFrame(skipIn)
				if (gotOut.Frame == nil) != skipIn.SkipFrame {
					t.Fatalf("wrong nil frame; frame: %d\nwant:%v\ngot :%v", frame, skipIn.SkipFrame, gotOut.Frame == nil)
				}
				if gotOut.Frame != nil && !slices.Equal(wantOut.Frame.Pix, gotOut.Frame.Pix) {
					at := firstDifference(wantOut.Frame, gotOut.Frame)
					t.Fatalf("wrong frame; frame: %d, first difference: %v\nwant:%#v\ngot :%#v", frame, at, wantOut.Frame.RGBAAt(at.X, at.Y), gotOut.Frame.RGBAAt(at.X, at.Y))
				}
				if !slices.Equal(wantOut.Audio, gotOut.Audio) {
					t.Fatalf("wrong audio; frame: %d", frame)
				}
				if frame%20 != 0 {
					continue
				}
				if w, g := stateJSON(t, want), stateJSON(t, got); w != g {
					t.Fatalf("wrong state; frame: %d\nwant:%v\ngot :%v", frame, w, g)
				}
			}
		})
	}
}
