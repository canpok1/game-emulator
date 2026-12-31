package gba

import (
	"image/color"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// fillTestLayers は、画面全体を BG0（赤、優先度 1）と BG1（緑、優先度 2）で塗りつぶす。バックドロップは青。
func fillTestLayers(g *gba, dispcnt uint32) {
	b := g.bus
	b.writeAll([]memoryWrite{
		{0x04000000, dispcnt | dispBG0 | dispBG0<<1},
		{0x04000008, 16<<8 | 1},
		{0x0400000A, 17<<8 | 2},
		{0x05000000, testBlue},
		{0x05000002, testRed},
		{0x05000004, testGreen},
	})
	for i := range uint32(16) {
		b.write16(testVRAM+i*2, 0x1111)    // タイル 0
		b.write16(testVRAM+32+i*2, 0x2222) // タイル 1
	}
	for i := range uint32(32 * 32) {
		b.write16(testVRAM+17*mapBlock+i*2, 1)
	}
}

// TestPPUWindow は、ウィンドウの中と外で、出る背景を確かめる。
// 画面は赤（BG0）の後ろに緑（BG1）がある。中だけで BG0 を消すと、中が緑、外が赤になる。
func TestPPUWindow(t *testing.T) {
	t.Parallel()

	const (
		showAll  = 0x3F
		hideBG0  = 0x3E
		hideBoth = 0x3C
		win0H    = 0x04000040
		win1H    = 0x04000042
		win0V    = 0x04000044
		win1V    = 0x04000046
		winIn    = 0x04000048
		winOut   = 0x0400004A
	)
	// WIN0 は x 40〜79・y 20〜59
	window0 := []memoryWrite{{win0H, 40<<8 | 80}, {win0V, 20<<8 | 60}, {winIn, hideBG0}, {winOut, showAll}}
	tests := []struct {
		name    string
		dispcnt uint32
		writes  []memoryWrite
		x, y    int
		want    color.RGBA
	}{
		{"when left top of window 0, inside", dispWindow0, window0, 40, 20, wantGreen},
		{"when right bottom of window 0, inside", dispWindow0, window0, 79, 59, wantGreen},
		{"when left of window 0, outside", dispWindow0, window0, 39, 20, wantRed},
		{"when right end of window 0, outside", dispWindow0, window0, 80, 20, wantRed},
		{"when above window 0, outside", dispWindow0, window0, 40, 19, wantRed},
		{"when bottom end of window 0, outside", dispWindow0, window0, 40, 60, wantRed},
		{"when no window is used, ignore registers", 0, window0, 40, 20, wantRed},
		{"when outside has no layer, backdrop", dispWindow0, []memoryWrite{{winIn, hideBG0}, {winOut, 0}}, 0, 0, wantBlue},
		{"when start is after end, continue at the left", dispWindow0, []memoryWrite{
			{win0H, 200<<8 | 40}, {win0V, 160}, {winIn, hideBG0}, {winOut, showAll},
		}, 39, 0, wantGreen},
		{"when start is after end, middle is outside", dispWindow0, []memoryWrite{
			{win0H, 200<<8 | 40}, {win0V, 160}, {winIn, hideBG0}, {winOut, showAll},
		}, 40, 0, wantRed},
		{"when top is after bottom, continue at the top", dispWindow0, []memoryWrite{
			{win0H, 240}, {win0V, 100<<8 | 30}, {winIn, hideBG0}, {winOut, showAll},
		}, 0, 29, wantGreen},
		{"when window 1, use upper bits of WININ", dispWindow1, []memoryWrite{
			{win1H, 240}, {win1V, 160}, {winIn, hideBG0<<8 | hideBoth}, {winOut, showAll},
		}, 0, 0, wantGreen},
		{"when windows overlap, window 0 is used", dispWindow0 | dispWindow1, []memoryWrite{
			{win0H, 240}, {win0V, 160}, {win1H, 240}, {win1V, 160}, {winIn, hideBoth<<8 | hideBG0}, {winOut, showAll},
		}, 0, 0, wantGreen},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestGBA()
			fillTestLayers(g, tt.dispcnt)
			g.bus.writeAll(tt.writes)
			out := g.RunFrame(machine.Input{})
			if got := out.Frame.RGBAAt(tt.x, tt.y); got != tt.want {
				t.Errorf("wrong color\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestPPUWindowObject は、スプライトのウィンドウの形と優先と、ウィンドウでスプライトが消えることを確かめる。
// 8×8 のスプライトを左上に置き、左上の 1 ドットだけを透明でなくする。背景は TestPPUWindow と同じ。
func TestPPUWindowObject(t *testing.T) {
	t.Parallel()

	const (
		hideBG0 = 0x3E
		hideBG  = 0x3C
		showAll = 0x3F
		window  = objWindow << 10
	)
	tests := []struct {
		name    string
		dispcnt uint32
		attr0   uint32
		inside  uint32
		outside uint32
		x, y    int
		want    color.RGBA
	}{
		{"when dot is not transparent, inside", dispOBJ | dispOBJWindow, window, 0, hideBG0<<8 | showAll, 0, 0, wantGreen},
		{"when dot is transparent, outside", dispOBJ | dispOBJWindow, window, 0, hideBG0<<8 | showAll, 1, 0, wantRed},
		{"when line is under the object, outside", dispOBJ | dispOBJWindow, window, 0, hideBG0<<8 | showAll, 0, 8, wantRed},
		{"when OBJ is off, no window", dispOBJWindow, window, 0, hideBG0<<8 | showAll, 0, 0, wantRed},
		{"when object window is off, no window", dispOBJ, window, 0, hideBG0<<8 | showAll, 0, 0, wantRed},
		{"when window 1 overlaps, window 1 is used", dispOBJ | dispOBJWindow | dispWindow1, window, showAll << 8, hideBG0<<8 | hideBG, 0, 0, wantRed},
		{"when objects are shown outside, draw", dispOBJ | dispWindow1, 0, 0, 1<<layerOBJ | 1, 0, 0, wantWhite},
		{"when objects are hidden outside, no draw", dispOBJ | dispWindow0, 0, 0, 1, 0, 0, wantRed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestObjectGBA()
			fillTestLayers(g, tt.dispcnt)
			b := g.bus
			b.writeAll([]memoryWrite{
				{0x05000202, 0x7FFF}, {testOBJTile, 1}, {0x04000048, tt.inside}, {0x0400004A, tt.outside},
			})
			if tt.dispcnt&dispOBJWindow != 0 {
				b.writeAll([]memoryWrite{{0x04000042, 240}, {0x04000046, 160}})
			}
			b.writeAll(objectWrites(0, tt.attr0, 0, 0))
			out := g.RunFrame(machine.Input{})
			if got := out.Frame.RGBAAt(tt.x, tt.y); got != tt.want {
				t.Errorf("wrong color\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
