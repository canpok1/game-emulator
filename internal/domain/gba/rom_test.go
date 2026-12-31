package gba

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// gbaTestsDir は jsmolka/gba-tests のフォルダ。
const gbaTestsDir = "../../../test/roms/gba-tests"

// TestGBATestROMs は jsmolka/gba-tests を動かし、合格したかをレジスタで確かめる（test/roms/gba-tests/README.md）。
func TestGBATestROMs(t *testing.T) {
	t.Parallel()

	// defaultFrames は動かすフレーム数。ほとんどは数フレームで終わる。余裕を見た数
	const defaultFrames = 30
	tests := []struct {
		name     string
		register int // 不合格の番号が入るレジスタ
		frames   int
	}{
		{"arm.gba", 12, defaultFrames},
		{"thumb.gba", 7, defaultFrames},
		{"memory.gba", 12, defaultFrames},
		{"nes.gba", 12, defaultFrames},
		{"unsafe.gba", 12, defaultFrames},
		{"save/none.gba", 12, defaultFrames},
		{"save/sram.gba", 12, defaultFrames},
		// Flash は 64KB を 1 バイトずつ書くので時間がかかる
		{"save/flash64.gba", 12, 600},
		{"save/flash128.gba", 12, 600},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom, err := os.ReadFile(filepath.Join(gbaTestsDir, tt.name))
			if err != nil {
				t.Fatalf("failed to read ROM: %v", err)
			}
			m, err := Factory{}.New(rom, machine.Options{})
			if err != nil {
				t.Fatalf("failed to create GBA: %v", err)
			}
			g, ok := m.(*gba)
			if !ok {
				t.Fatalf("wrong machine type\nwant:%T\ngot :%T", g, m)
			}
			// 途中で止まったときもレジスタは 0 のことがあるので、結果の画面（白い地に黒い文字）が出たことも確かめる
			var out machine.Output
			for range tt.frames {
				out = g.RunFrame(machine.Input{})
			}
			if got := g.bus.cpu.r[tt.register]; got != 0 {
				t.Errorf("wrong failed test number\nwant:%d\ngot :%d", 0, got)
			}
			colors := map[[4]byte]int{}
			for i := 0; i < len(out.Frame.Pix); i += bytesPerRGBA {
				colors[[4]byte(out.Frame.Pix[i:])]++
			}
			white, black := [4]byte{0xFF, 0xFF, 0xFF, 0xFF}, [4]byte{0, 0, 0, 0xFF}
			if len(colors) != 2 || colors[black] == 0 || colors[white] < colors[black] {
				t.Errorf("wrong screen\nwant:%s\ngot :%v", "2 colors, black text on white", colors)
			}
		})
	}
}
