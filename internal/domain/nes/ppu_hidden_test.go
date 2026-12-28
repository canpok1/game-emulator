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
		sparse bool
		// crowded は、同じ高さに 10 個のスプライトを並べるか（オーバーフローが起きる）
		crowded bool
		// oamAddr は、可視ラインの始めの OAMADDR（ゲームが描画中に $2003 へ書いたとき）。0 なら変えない
		oamAddr byte
	}{
		{name: "when background and sprites are shown, match dot by dot", mask: 0x1E},
		{name: "when few sprites are on screen, match dot by dot", mask: 0x1E, sparse: true},
		{name: "when sprites are 8x16, match dot by dot", ctrl: 0x30, mask: 0x1E, sparse: true},
		{name: "when only background is shown, match dot by dot", mask: 0x0A},
		{name: "when only sprites are shown, match dot by dot", mask: 0x14, sparse: true},
		{name: "when rendering is off, match dot by dot", mask: 0x00},
		{name: "when more than 8 sprites are on a line, match dot by dot", mask: 0x1E, sparse: true, crowded: true},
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
					if tt.crowded {
						for i := range 10 {
							p.writeOAM(byte((i+20)*oamBytesPerSprite), 100)
						}
					}
					return p
				}
				want, got := newPPU(), newPPU()
				overflow := false
				for frame := range 6 {
					got.hidden = frame%3 != 2
					for ready := false; !ready; {
						if tt.oamAddr != 0 && want.scanline < screenHeight {
							want.oamAddr, got.oamAddr = tt.oamAddr, tt.oamAddr
						}
						line := want.scanline
						dots := ppuDotsPerLine - int(want.dot)
						ready = stepByDot(want, dots)
						got.run(dots)
						if w, g := want.state(), got.state(); !reflect.DeepEqual(w, g) {
							t.Fatalf("wrong state; seed: %d, frame: %d, line: %d\nwant:%+v\ngot :%+v", seed, frame, line, w, g)
						}
						overflow = overflow || want.status.spriteOverflow
					}
					if !got.hidden && !checkSamePPU(t, want, got) {
						t.Fatalf("PPU differs; seed: %d, frame: %d", seed, frame)
					}
				}
				if tt.crowded && !overflow {
					t.Fatalf("sprite overflow did not happen; seed: %d", seed)
				}
			}
		})
	}
}

// TestPPUHiddenFrameSkipsColors は、画面を使わないフレームで色を決めるのを実際に省いているかを、画面の画素が変わらないことで確かめる。
func TestPPUHiddenFrameSkipsColors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		hidden bool
		want   bool
	}{
		{name: "when frame is hidden, do not draw", hidden: true, want: false},
		{name: "when frame is not hidden, draw", hidden: false, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newRandomPPU(t, 1, 0, 0x0A) // BG だけなので、スプライト0ヒットは起きない
			p.hidden = tt.hidden
			before := slices.Clone(p.frame.Pix)
			for !p.run(ppuDotsPerLine) {
			}
			if got := !slices.Equal(before, p.frame.Pix); got != tt.want {
				t.Errorf("wrong drawn\nwant:%v\ngot :%v", tt.want, got)
			}
		})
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
					t.Fatalf("wrong audio; frame: %d\nwant:%v\ngot :%v", frame, wantOut.Audio, gotOut.Audio)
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
