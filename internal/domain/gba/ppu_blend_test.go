package gba

import (
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// TestPPUBlend は、特殊効果を付けた色を確かめる。
//
// 画面は手前から、スプライト（左上の 1 ドットだけ、赤 20）、BG0（赤 16・緑 8）、BG1（青 12・緑 30）、バックドロップ（白）。
// x = 2 だけは、BG0 と BG1 のあいだにもスプライトのドットがある。
// 色は 15 ビット（下位から赤・緑・青が 5 ビットずつ）。
func TestPPUBlend(t *testing.T) {
	t.Parallel()

	const (
		colorOBJ = 20
		colorBG0 = 16 | 8<<5
		colorBG1 = 30<<5 | 12<<10

		firstBG0, firstBG1, firstOBJ, firstBD     = 1 << 0, 1 << 1, 1 << 4, 1 << 5
		alpha, brighten, darken                   = effectAlpha << 6, effectBrighten << 6, effectDarken << 6
		secondBG0, secondBG1, secondOBJ, secondBD = 1 << 8, 1 << 9, 1 << 12, 1 << 13

		semi    = objSemiTransparent << 10
		showAll = 0x3F
	)
	tests := []struct {
		name                       string
		attr0                      uint32
		control, alpha, brightness uint32
		// window は WINOUT。0 ならウィンドウを使わない。
		// 使うときは、ウィンドウ 0 の範囲を空のままにするので、画面全体がウィンドウの外になる
		window uint32
		x      int
		want   uint16
	}{
		{"when no effect, same color", 0, firstBG0 | secondBG1, 8<<8 | 8, 16, 0, 1, colorBG0},
		{"when alpha, mix", 0, firstBG0 | alpha | secondBG1, 4<<8 | 8, 0, 0, 1, 8 | (8*8+30*4)/16<<5 | 3<<10},
		{"when alpha and over 31, 31", 0, firstBG0 | alpha | secondBG1, 16<<8 | 16, 0, 0, 1, 16 | 31<<5 | 12<<10},
		{"when alpha and coefficient is over 16, 16", 0, firstBG0 | alpha | secondBG1, 31, 0, 0, 1, colorBG0},
		{"when alpha and top is not first target, same color", 0, firstBG1 | alpha | secondBG1, 8<<8 | 8, 0, 0, 1, colorBG0},
		{"when alpha and next is not second target, same color", 0, firstBG0 | alpha | secondBD, 8<<8 | 8, 0, 0, 1, colorBG0},
		{"when alpha and object is first target, mix", 0, firstOBJ | alpha | secondBG0, 8<<8 | 8, 0, 0, 0, (10 + 8) | 4<<5},
		{"when brighten, closer to white", 0, firstBG0 | brighten, 0, 8, 0, 1, (16 + 7) | (8+11)<<5 | 15<<10},
		{"when brighten and coefficient is over 16, white", 0, firstBG0 | brighten, 0, 31, 0, 1, 0x7FFF},
		{"when darken, closer to black", 0, firstBG0 | darken, 0, 4, 0, 1, 12 | 6<<5},
		{"when brighten and not first target, same color", 0, firstBG1 | brighten, 0, 16, 0, 1, colorBG0},

		{"when semi-transparent object, mix without first target", semi, secondBG0, 8<<8 | 8, 0, 0, 0, (10 + 8) | 4<<5},
		{"when semi-transparent object and brighten, mix", semi, firstOBJ | brighten | secondBG0, 8<<8 | 8, 16, 0, 0, (10 + 8) | 4<<5},
		{"when semi-transparent object and no second target, brighten", semi, firstOBJ | brighten, 8<<8 | 8, 16, 0, 0, 0x7FFF},
		{"when semi-transparent object and no target, same color", semi, 0, 8<<8 | 8, 16, 0, 0, colorOBJ},

		{"when window allows effects, use effect", 0, firstBG0 | darken, 0, 16, showAll, 1, 0},
		{"when window stops effects, same color", 0, firstBG0 | darken, 0, 16, showAll &^ (1 << windowEffect), 1, colorBG0},
		{"when window stops effects, semi-transparent object still mixes", semi, secondBG0, 8<<8 | 8, 0, showAll &^ (1 << windowEffect), 0, (10 + 8) | 4<<5},
		{"when window hides BG0, next layer is top", 0, firstBG1 | alpha | secondBD, 8<<8 | 8, 0, showAll &^ 1, 1, 15 | 30<<5 | 21<<10},
		{"when window hides all, backdrop is first target", 0, firstBD | darken, 0, 16, 1 << windowEffect, 1, 0},
		{"when object is hidden behind, use it as second target", 0, firstBG0 | alpha | secondOBJ, 8<<8 | 8, 0, 0, 2, (8 + 10) | 4<<5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestObjectGBA()
			dispcnt := uint32(dispOBJ)
			if tt.window != 0 {
				dispcnt |= dispWindow0
			}
			fillTestLayers(g, dispcnt)
			b := g.bus
			b.writeAll([]memoryWrite{
				{0x05000000, 0x7FFF},
				{0x05000002, colorBG0},
				{0x05000004, colorBG1},
				{0x05000202, colorOBJ},
				{testOBJTile, 1},
				{0x0400004A, tt.window},
				{0x04000050, tt.control},
				{0x04000052, tt.alpha},
				{0x04000054, tt.brightness},
			})
			b.writeAll(objectWrites(0, tt.attr0, 0, 0))
			b.writeAll(objectWrites(1, 0, 2, 2<<10)) // x = 2 に、BG0 より奥（BG1 より手前）
			out := g.RunFrame(machine.Input{})
			var want [bytesPerRGBA]byte
			putPixel(want[:], 0, tt.want)
			if got := out.Frame.Pix[tt.x*bytesPerRGBA:][:bytesPerRGBA]; string(got) != string(want[:]) {
				t.Errorf("wrong color\nwant:%v\ngot :%v", want, got)
			}
		})
	}
}

// TestPPUBlendNextLine は、上のラインの、2 枚目のドットや半透明の印が、下のラインに残らないことを確かめる。
// 色は赤だけで、残っていると、足されて明るくなる。
func TestPPUBlendNextLine(t *testing.T) {
	t.Parallel()

	const dim = 8
	tests := []struct {
		name    string
		dispcnt uint32
		control uint32
		writes  []memoryWrite
		y       int
	}{
		// BG0 は、いちばん上のラインだけに絵がある
		{"when only upper line has two layers, no second target", dispBG0, 1<<layerBackdrop | effectAlpha<<6 | 1<<(8+layerBackdrop), []memoryWrite{
			{0x04000008, 16 << 8}, {0x05000002, dim}, {testVRAM, 1},
		}, 1},
		// 半透明のスプライトの下に、ふつうのスプライトがある
		{"when only upper object is semi-transparent, no mix", dispOBJ, 1 << (8 + layerBackdrop), append(
			objectWrites(0, objSemiTransparent<<10, 0, 0), objectWrites(1, 8, 0, 0)...), 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestObjectGBA()
			g.bus.writeAll([]memoryWrite{
				{0x04000000, tt.dispcnt},
				{0x05000000, dim},
				{0x05000202, dim},
				{testOBJTile, 1},
				{0x04000050, tt.control},
				{0x04000052, 16<<8 | 16},
			})
			g.bus.writeAll(tt.writes)
			out := g.RunFrame(machine.Input{})
			var want [bytesPerRGBA]byte
			putPixel(want[:], 0, dim)
			if got := out.Frame.Pix[tt.y*out.Frame.Stride:][:bytesPerRGBA]; string(got) != string(want[:]) {
				t.Errorf("wrong color\nwant:%v\ngot :%v", want, got)
			}
		})
	}
}
