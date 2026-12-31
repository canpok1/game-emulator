package gba

import (
	"image/color"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 15 ビットの色と、画面に出る色。
const (
	testRed   = 0x001F
	testGreen = 0x03E0
	testBlue  = 0x7C00
)

var (
	wantRed   = color.RGBA{R: 0xFF, A: 0xFF}
	wantGreen = color.RGBA{G: 0xFF, A: 0xFF}
	wantBlue  = color.RGBA{B: 0xFF, A: 0xFF}
	wantBlack = color.RGBA{A: 0xFF}
	wantWhite = color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
)

// TestPPUBitmap は、ビットマップの画面の色を確かめる。
// バックドロップは青、パレットの 1 番は緑。VRAM の、モードごとの (10, 20) のドットの場所に値を置く。
func TestPPUBitmap(t *testing.T) {
	t.Parallel()

	const x, y = 10, 20
	tests := []struct {
		name    string
		dispcnt uint32
		addr    uint32
		value   uint32
		x, y    int
		want    color.RGBA
	}{
		{"when mode 3, direct color", 3 | dispBG0<<2, (y*240 + x) * 2, testRed, x, y, wantRed},
		{"when mode 4, palette color", 4 | dispBG0<<2, y*240 + x, 1, x, y, wantGreen},
		{"when mode 4 and index is 0, backdrop", 4 | dispBG0<<2, 0, 0, x, y, wantBlue},
		{"when mode 4 frame 1, use $A000", 4 | dispBG0<<2 | dispFrame1, bitmapFrame1 + y*240 + x, 1, x, y, wantGreen},
		{"when mode 5, 160 dots a line", 5 | dispBG0<<2, (y*160 + x) * 2, testRed, x, y, wantRed},
		{"when mode 5 frame 1, use $A000", 5 | dispBG0<<2 | dispFrame1, bitmapFrame1 + (y*160+x)*2, testRed, x, y, wantRed},
		{"when mode 5 and right of bitmap, backdrop", 5 | dispBG0<<2, 0, testRed, 160, 0, wantBlue},
		{"when mode 5 and below bitmap, backdrop", 5 | dispBG0<<2, 0, testRed, 0, 128, wantBlue},
		{"when BG2 is off, backdrop", 3, (y*240 + x) * 2, testRed, x, y, wantBlue},
		{"when prohibited mode 6, backdrop", 6 | dispBG0<<2, 0, testRed, x, y, wantBlue},
		{"when forced blank, white", 3 | dispBG0<<2 | dispForcedBlank, (y*240 + x) * 2, testRed, x, y, wantWhite},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestGBA()
			b := g.bus
			b.write16(0x05000000, testBlue)
			b.write16(0x05000002, testGreen)
			b.write16(0x04000000, tt.dispcnt)
			b.write16(0x06000000+tt.addr, tt.value)
			out := g.RunFrame(machine.Input{})
			if got := out.Frame.RGBAAt(tt.x, tt.y); got != tt.want {
				t.Errorf("wrong color\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestPPUStatus は、時刻ごとの VCOUNT と DISPSTAT のフラグを確かめる。
func TestPPUStatus(t *testing.T) {
	t.Parallel()

	const match = 100 // 比べるライン
	tests := []struct {
		name       string
		cycles     int64
		wantLine   uint32
		wantStatus uint32
	}{
		{"when start of frame, no flags", 0, 0, 0},
		{"when before HBlank flag, no flags", 1005, 0, 0},
		{"when HBlank, set HBlank", 1006, 0, statHBlank},
		{"when next line, clear HBlank", cyclesPerLine, 1, 0},
		{"when compared line, set VCount", match * cyclesPerLine, match, statVCount},
		{"when line 160, set VBlank", 160 * cyclesPerLine, 160, statVBlank},
		{"when line 160 HBlank, set both", 160*cyclesPerLine + 1006, 160, statVBlank | statHBlank},
		{"when line 227, clear VBlank", 227 * cyclesPerLine, 227, 0},
		{"when next frame, line 0", cyclesPerFrame, 0, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			b.clk.now = 0
			b.write16(0x04000004, match<<8|0xFF)
			b.advance(tt.cycles)
			if got := b.read16(0x04000006); got != tt.wantLine {
				t.Errorf("wrong VCOUNT\nwant:%d\ngot :%d", tt.wantLine, got)
			}
			if got, want := b.read16(0x04000004), tt.wantStatus|match<<8|statVBlankIRQ|statHBlankIRQ|statVCountIRQ; got != want {
				t.Errorf("wrong DISPSTAT\nwant:%#x\ngot :%#x", want, got)
			}
		})
	}
}

// TestPPUCompareLine は、DISPSTAT に比べるラインを書くと、VCount のフラグがすぐ変わることを確かめる。今のラインは 0。
func TestPPUCompareLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		line uint32
		want uint32
	}{
		{"when current line, set", 0, statVCount},
		{"when other line, clear", 1, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			b.write16(0x04000004, (1-tt.line)<<8)
			b.write16(0x04000004, tt.line<<8)
			if got := b.read16(0x04000004) & statVCount; got != tt.want {
				t.Errorf("wrong VCount flag\nwant:%#x\ngot :%#x", tt.want, got)
			}
		})
	}
}

// TestPPUInterrupt は、画面の割り込みが 1 フレームに要求される回数を確かめる。
func TestPPUInterrupt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		dispstat uint32
		kind     uint32
		want     int
	}{
		{"when VBlank IRQ is on, once", statVBlankIRQ, intVBlank, 1},
		{"when HBlank IRQ is on, every line including VBlank", statHBlankIRQ, intHBlank, linesPerFrame},
		{"when VCount IRQ is on, once", statVCountIRQ | 50<<8, intVCount, 1},
		{"when off, none", 0, intVBlank | intHBlank | intVCount, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			b.write16(0x04000004, tt.dispstat)
			got := 0
			for range linesPerFrame {
				b.advance(cyclesPerLine)
				if b.read16(0x04000202)&tt.kind != 0 {
					got++
				}
				b.write16(0x04000202, 0xFFFF)
			}
			if got != tt.want {
				t.Errorf("wrong number of requests\nwant:%d\ngot :%d", tt.want, got)
			}
		})
	}
}
