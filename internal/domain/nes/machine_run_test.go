package nes

import (
	"bytes"
	"math/rand/v2"
	"os"
	"slices"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// disableQuietCycles は n に数えるだけのサイクル（bus.quietCycles）を使わせず、毎サイクル PPU・APU を進めさせる。待ちループもまとめなくなる。
func disableQuietCycles(n *nes) {
	n.bus.clockEnd = func() {
		n.tickEnd()
		n.bus.quietCycles = 0
	}
}

// TestNESSkippedCycles は、メモリだけを読み書きするサイクルを数えるだけにした結果（bus.quietCycles）が、
// 毎サイクル PPU・APU を進めた結果と同じになるかを確かめる。
func TestNESSkippedCycles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		rom  string
	}{
		{name: "when AccuracyCoin runs, match cycle by cycle", rom: "../../../test/roms/accuracycoin/AccuracyCoin.nes"},
		{name: "when MMC1 test runs, match cycle by cycle", rom: "../../../test/roms/mmc1-test/mmc1.nes"},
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
			disableQuietCycles(want)
			skipped := 0
			got.bus.clockSkipped = func(cycles int) {
				skipped += cycles
				got.tickSkipped(cycles)
			}

			r := rand.New(rand.NewPCG(1, 0))
			var in machine.Input
			for frame := range 400 {
				if frame%5 == 0 {
					in.Pads[0] = 0
					if frame > 60 {
						in.Pads[0] = machine.Buttons(1 << r.IntN(13))
					}
				}
				wantOut, gotOut := want.RunFrame(in), got.RunFrame(in)
				if !bytes.Equal(wantOut.Frame.Pix, gotOut.Frame.Pix) {
					at := firstDifference(wantOut.Frame, gotOut.Frame)
					t.Fatalf("wrong frame; frame: %d, first difference: %v\nwant:%#v\ngot :%#v", frame, at, wantOut.Frame.RGBAAt(at.X, at.Y), gotOut.Frame.RGBAAt(at.X, at.Y))
				}
				if !slices.Equal(wantOut.Audio, gotOut.Audio) {
					t.Fatalf("wrong audio; frame: %d\nwant:%#v\ngot :%#v", frame, wantOut.Audio, gotOut.Audio)
				}
				if want.cycles != got.cycles {
					t.Fatalf("wrong cycles; frame: %d\nwant:%v\ngot :%v", frame, want.cycles, got.cycles)
				}
				if frame%20 != 0 {
					continue
				}
				if w, g := stateJSON(t, want), stateJSON(t, got); w != g {
					t.Fatalf("wrong state; frame: %d\nwant:%v\ngot :%v", frame, w, g)
				}
			}
			if skipped == 0 {
				t.Errorf("wrong skipped cycles\nwant:>0\ngot :0")
			}
		})
	}
}
