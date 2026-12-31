package gba

import (
	"image/color"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

const (
	testOAM     = 0x07000000
	testOBJTile = testVRAM + objVRAM
)

// newTestObjectGBA は、スプライトを出す GBA を作る。スプライトは全部消してある。
//
// パレットは、バックドロップが青、スプライトの 1 番と 17 番（16 色のパレット 1 の 1 番）が赤と緑。
func newTestObjectGBA() *gba {
	g := newTestGBA()
	g.bus.writeAll([]memoryWrite{
		{0x04000000, dispOBJ | dispOBJ1D},
		{0x05000000, testBlue},
		{0x05000200 + 1*2, testRed},
		{0x05000200 + 17*2, testGreen},
	})
	for i := range uint32(objCount) {
		g.bus.write16(testOAM+i*8, objDisable)
	}
	return g
}

// objectWrites は、OAM の i 番に属性を書く。
func objectWrites(i, attr0, attr1, attr2 uint32) []memoryWrite {
	at := testOAM + i*8
	return []memoryWrite{{at, attr0}, {at + 2, attr1}, {at + 4, attr2}}
}

// affineWrites は、回転・拡大縮小の組 0 に値を書く。
func affineWrites(pa, pb, pc, pd uint32) []memoryWrite {
	return []memoryWrite{{testOAM + 6, pa}, {testOAM + 14, pb}, {testOAM + 22, pc}, {testOAM + 30, pd}}
}

// TestPPUObject は、スプライト 1 枚の、ドットの位置と色を確かめる。
// tile で選んだタイル（32 バイト単位）の左上の 1 ドットだけを 1 番の色にする。
func TestPPUObject(t *testing.T) {
	t.Parallel()

	const (
		size1  = 1 << 14 // 属性 1 の大きさ 1（正方形なら 16×16）
		size3  = 3 << 14 // 大きさ 3（正方形なら 64×64）
		wide   = 1 << 14 // 属性 0 の形。横長
		tall   = 2 << 14 // 縦長
		mode2D = dispOBJ
	)
	tests := []struct {
		name                string
		dispcnt             uint32
		tile                uint32
		attr0, attr1, attr2 uint32
		x, y                int
		want                color.RGBA
	}{
		{"when 8x8, draw at position", dispOBJ | dispOBJ1D, 5, 20, 10, 5, 10, 20, wantRed},
		{"when dot is 0, transparent", dispOBJ | dispOBJ1D, 5, 20, 10, 5, 11, 20, wantBlue},
		{"when OBJ is off, no draw", dispOBJ1D, 5, 20, 10, 5, 10, 20, wantBlue},
		{"when disabled, no draw", dispOBJ | dispOBJ1D, 5, objDisable | 20, 10, 5, 10, 20, wantBlue},
		{"when object window, no draw", dispOBJ | dispOBJ1D, 5, objWindow<<10 | 20, 10, 5, 10, 20, wantBlue},
		{"when prohibited mode, no draw", dispOBJ | dispOBJ1D, 5, objProhibited<<10 | 20, 10, 5, 10, 20, wantBlue},
		{"when palette 1, use color 17", dispOBJ | dispOBJ1D, 5, 20, 10, 1<<12 | 5, 10, 20, wantGreen},
		{"when 256 colors, ignore palette number", dispOBJ | dispOBJ1D, 6, obj256 | 20, 10, 1<<12 | 6, 10, 20, wantRed},
		{"when 256 colors and dot is 0, transparent", dispOBJ | dispOBJ1D, 6, obj256 | 20, 10, 6, 11, 20, wantBlue},
		{"when 256 colors and last tile, second half wraps", dispOBJ | dispOBJ1D, 0, obj256 | 20, 10, 1023, 10, 24, wantRed},
		{"when x is over 256, cut at the left", dispOBJ | dispOBJ1D, 1, 20, size1 | (512 - 8), 0, 0, 20, wantRed},
		{"when y wraps, cut at the top", dispOBJ | dispOBJ1D, 2, 256 - 8, size1 | 10, 0, 10, 0, wantRed},
		{"when flip x, draw at right end", dispOBJ | dispOBJ1D, 0, 20, size1 | objFlipX | 10, 0, 25, 20, wantRed},
		{"when flip y, draw at bottom", dispOBJ | dispOBJ1D, 0, 20, size1 | objFlipY | 10, 0, 10, 35, wantRed},

		{"when 1D and 16x16, next row is + 2", dispOBJ | dispOBJ1D, 4 + 2, 20, size1 | 10, 4, 10, 28, wantRed},
		{"when 1D and 256 colors, next row is + 4", dispOBJ | dispOBJ1D, 4 + 4, obj256 | 20, size1 | 10, 4, 10, 28, wantRed},
		{"when 1D and 256 colors, next column is + 2", dispOBJ | dispOBJ1D, 4 + 2, obj256 | 20, size1 | 10, 4, 18, 20, wantRed},
		{"when 1D and 256 colors, use odd number", dispOBJ | dispOBJ1D, 5, obj256 | 20, 10, 5, 10, 20, wantRed},
		{"when 1D and over the last tile, wrap", dispOBJ | dispOBJ1D, 0, 20, size1 | 10, 1023, 18, 20, wantRed},
		{"when 2D, next row is + 32", mode2D, 4 + 32, 20, size1 | 10, 4, 10, 28, wantRed},
		{"when 2D and 256 colors, ignore lowest bit", mode2D, 4, obj256 | 20, 10, 5, 10, 20, wantRed},
		{"when 2D and over the right end, wrap in the row", mode2D, 32, 20, size1 | 10, 32 + 31, 18, 20, wantRed},
		{"when 2D and over the bottom, wrap to the top", mode2D, 4, 20, size1 | 10, 31*32 + 4, 10, 28, wantRed},

		{"when 32x8, 4 tiles wide", dispOBJ | dispOBJ1D, 3, wide | 20, size1 | 10, 0, 10 + 24, 20, wantRed},
		{"when 32x64, last tile at the bottom right", dispOBJ | dispOBJ1D, 31, tall | 20, size3 | 10, 0, 10 + 24, 20 + 56, wantRed},

		{"when bitmap mode, tile 512 is available", 3 | dispOBJ | dispOBJ1D, 512, 20, 10, 512, 10, 20, wantRed},
		{"when bitmap mode, tile under 512 is not drawn", 3 | dispOBJ | dispOBJ1D, 511, 20, 10, 511, 10, 20, wantBlue},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestObjectGBA()
			g.bus.write16(0x04000000, tt.dispcnt)
			g.bus.write16(testOBJTile+tt.tile*32, 1)
			g.bus.writeAll(objectWrites(0, tt.attr0, tt.attr1, tt.attr2))
			out := g.RunFrame(machine.Input{})
			if got := out.Frame.RGBAAt(tt.x, tt.y); got != tt.want {
				t.Errorf("wrong color\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestPPUObjectSize は、形と大きさの組み合わせごとの、幅と高さを確かめる。
func TestPPUObjectSize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		shape, size uint32
		want        [2]int
	}{
		{"when square 0, 8x8", 0, 0, [2]int{8, 8}},
		{"when square 1, 16x16", 0, 1, [2]int{16, 16}},
		{"when square 2, 32x32", 0, 2, [2]int{32, 32}},
		{"when square 3, 64x64", 0, 3, [2]int{64, 64}},
		{"when wide 0, 16x8", 1, 0, [2]int{16, 8}},
		{"when wide 1, 32x8", 1, 1, [2]int{32, 8}},
		{"when wide 2, 32x16", 1, 2, [2]int{32, 16}},
		{"when wide 3, 64x32", 1, 3, [2]int{64, 32}},
		{"when tall 0, 8x16", 2, 0, [2]int{8, 16}},
		{"when tall 1, 8x32", 2, 1, [2]int{8, 32}},
		{"when tall 2, 16x32", 2, 2, [2]int{16, 32}},
		{"when tall 3, 32x64", 2, 3, [2]int{32, 64}},
		{"when prohibited shape, nothing", 3, 3, [2]int{0, 0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestObjectGBA()
			for i := range uint32(vramSize-objVRAM) / 2 {
				g.bus.write16(testOBJTile+i*2, 0x1111)
			}
			g.bus.writeAll(objectWrites(0, tt.shape<<14, tt.size<<14, 0))
			out := g.RunFrame(machine.Input{})
			var got [2]int
			for x := 0; x < screenWidth && out.Frame.RGBAAt(x, 0) == wantRed; x++ {
				got[0]++
			}
			for y := 0; y < screenHeight && out.Frame.RGBAAt(0, y) == wantRed; y++ {
				got[1]++
			}
			if got != tt.want {
				t.Errorf("wrong size\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestPPUObjectAffine は、回転・拡大縮小のあるスプライトの、ドットの位置を確かめる。
// 16×16 のスプライトを (40, 40) に置き、絵の (u, v) に赤いドットを 1 つ置く。
func TestPPUObjectAffine(t *testing.T) {
	t.Parallel()

	const (
		square2x = objAffine | objDoubleSize
		minus1   = 0xFF00
	)
	tests := []struct {
		name   string
		attr0  uint32
		attr1  uint32
		params []memoryWrite
		u, v   uint32
		x, y   int
		want   color.RGBA
	}{
		{"when no change, same position", objAffine, 0, affineWrites(0x100, 0, 0, 0x100), 8, 0, 48, 40, wantRed},
		{"when mirrored, turn around the center", objAffine, 0, affineWrites(minus1, 0, 0, 0x100), 4, 0, 52, 40, wantRed},
		{"when upside down, turn around the center", objAffine, 0, affineWrites(0x100, 0, 0, minus1), 8, 4, 48, 52, wantRed},
		{"when rotated 90 degrees, swap x and y", objAffine, 0, affineWrites(0, 0x100, 0x100, 0), 8, 0, 40, 48, wantRed},
		{"when PB is set, shift x by line", objAffine, 0, affineWrites(0x100, 0x80, 0, 0x100), 8, 0, 52, 40, wantRed},
		{"when half size, move to the center", objAffine, 0, affineWrites(0x200, 0, 0, 0x200), 8, 0, 48, 44, wantRed},
		{"when double size area, center moves", square2x, 0, affineWrites(0x100, 0, 0, 0x100), 8, 0, 56, 48, wantRed},
		{"when double size area and magnified, fit in the area", square2x, 0, affineWrites(0x80, 0, 0, 0x80), 8, 0, 57, 41, wantRed},
		{"when group 1, use its own values", objAffine, 1 << 9, []memoryWrite{
			{testOAM + 32 + 6, 0x100}, {testOAM + 32 + 30, 0x100},
		}, 8, 0, 48, 40, wantRed},
		{"when affine, flip bits are part of the group number", objAffine, objFlipX, []memoryWrite{
			{testOAM + 8*32 + 6, 0x100}, {testOAM + 8*32 + 30, 0x100},
		}, 8, 0, 48, 40, wantRed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestObjectGBA()
			g.bus.write16(testOBJTile+tt.u/8*32+tt.v*4+tt.u%8/2, 1<<(tt.u%4*4))
			g.bus.writeAll(objectWrites(0, tt.attr0|40, 1<<14|tt.attr1|40, 0))
			g.bus.writeAll(tt.params)
			out := g.RunFrame(machine.Input{})
			if got := out.Frame.RGBAAt(tt.x, tt.y); got != tt.want {
				t.Errorf("wrong color\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestPPUObjectTall は、縦 128 ドットのスプライトを画面の下にはみ出す位置に置くと、上にだけ出ることを確かめる。
func TestPPUObjectTall(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		y    uint32
		line int
		want color.RGBA
	}{
		{"when Y is 128, draw at the bottom", 128, 159, wantRed},
		{"when Y is over 128, not at the bottom", 136, 159, wantBlue},
		{"when Y is over 128, draw at the top", 136, 0, wantRed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestObjectGBA()
			for i := range uint32(64 * 32 / 2) {
				g.bus.write16(testOBJTile+i*2, 0x1111)
			}
			g.bus.writeAll(objectWrites(0, objAffine|objDoubleSize|tt.y, 3<<14, 0))
			g.bus.writeAll(affineWrites(0x80, 0, 0, 0x80))
			out := g.RunFrame(machine.Input{})
			if got := out.Frame.RGBAAt(64, tt.line); got != tt.want {
				t.Errorf("wrong color\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestPPUObjectPriority は、重なったスプライトと背景（BG0、白）の、どれが手前に出るかを確かめる。
// 0 番と 1 番のスプライトを同じ場所に重ね、塗りつぶしの絵か、透明な絵にする。0 番は赤、1 番は緑。
func TestPPUObjectPriority(t *testing.T) {
	t.Parallel()

	const (
		solid = 1
		empty = 2
	)
	tests := []struct {
		name                 string
		tile0, prio0         uint32
		tile1, prio1, prioBG uint32
		want                 color.RGBA
	}{
		{"when same priority, lower number is in front", solid, 1, solid, 1, 3, wantRed},
		{"when higher number has smaller priority, it is in front", solid, 2, solid, 1, 3, wantGreen},
		{"when lower number is transparent, show the other", empty, 1, solid, 1, 3, wantGreen},
		{"when same priority as background, in front of it", solid, 2, empty, 2, 2, wantRed},
		{"when background has smaller priority, behind it", solid, 2, empty, 2, 1, wantWhite},
		{"when transparent one has smaller priority, raise the one below", solid, 2, empty, 0, 1, wantRed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestObjectGBA()
			b := g.bus
			b.writeAll([]memoryWrite{
				{0x04000000, dispBG0 | dispOBJ | dispOBJ1D},
				{0x04000008, 16<<8 | tt.prioBG},
				{0x05000002, 0x7FFF},
				{testVRAM, 1}, // BG0 のタイル 0 の左上
				{testOBJTile + solid*32, 1},
			})
			b.writeAll(objectWrites(0, 0, 0, tt.prio0<<10|tt.tile0))
			b.writeAll(objectWrites(1, 0, 0, 1<<12|tt.prio1<<10|tt.tile1))
			out := g.RunFrame(machine.Input{})
			if got := out.Frame.RGBAAt(0, 0); got != tt.want {
				t.Errorf("wrong color\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestPPUObjectCycles は、1 ラインに描けるスプライトの限りを確かめる。
// 幅 64 の透明なスプライトを count 枚置いたあとの番号に、赤いスプライト（幅 8）を 1 枚置く。
func TestPPUObjectCycles(t *testing.T) {
	t.Parallel()

	const affine = objAffine
	tests := []struct {
		name    string
		dispcnt uint32
		attr0   uint32
		x, y    uint32
		count   uint32
		want    color.RGBA
	}{
		{"when 18 x 64 = 1152 cycles, draw", 0, 0, 0, 0, 18, wantRed},
		{"when 19 x 64 = 1216 cycles, over 1210", 0, 0, 0, 0, 19, wantBlue},
		{"when HBlank free and 14 x 64 = 896 cycles, draw", dispHBlankFree, 0, 0, 0, 14, wantRed},
		{"when HBlank free and 15 x 64 = 960 cycles, over 954", dispHBlankFree, 0, 0, 0, 15, wantBlue},
		{"when affine and 8 x 138 = 1104 cycles, draw", 0, affine, 0, 0, 8, wantRed},
		{"when affine and 9 x 138 = 1242 cycles, over 1210", 0, affine, 0, 0, 9, wantBlue},
		{"when others are outside of the screen, use cycles too", 0, 0, 240, 0, 19, wantBlue},
		{"when others are on other lines, draw", 0, 0, 0, 80, 100, wantRed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestObjectGBA()
			b := g.bus
			b.write16(0x04000000, tt.dispcnt|dispOBJ|dispOBJ1D)
			b.write16(testOBJTile+512*32, 1)
			for i := range tt.count {
				b.writeAll(objectWrites(i, tt.attr0|tt.y, 3<<14|tt.x, 0))
			}
			b.writeAll(objectWrites(tt.count, 0, 0, 512))
			out := g.RunFrame(machine.Input{})
			if got := out.Frame.RGBAAt(0, 0); got != tt.want {
				t.Errorf("wrong color\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestPPUObjectBitmapPriority は、ビットマップのモードで出ないタイルのスプライトが、
// 下にあるスプライトの優先度を変えないことを確かめる。
func TestPPUObjectBitmapPriority(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		tile uint32
		want color.RGBA
	}{
		{"when tile is under 512, keep priority", 511, wantWhite},
		{"when tile is available and transparent, raise priority", 513, wantRed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestObjectGBA()
			b := g.bus
			b.writeAll([]memoryWrite{
				{0x04000000, 3 | dispBG0<<2 | dispOBJ | dispOBJ1D},
				{0x0400000C, 1},    // BG2 の優先度
				{testVRAM, 0x7FFF}, // BG2 の左上
				{testOBJTile + 512*32, 1},
			})
			b.writeAll(objectWrites(0, 0, 0, 2<<10|512))
			b.writeAll(objectWrites(1, 0, 0, tt.tile))
			out := g.RunFrame(machine.Input{})
			if got := out.Frame.RGBAAt(0, 0); got != tt.want {
				t.Errorf("wrong color\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestPPUObjectCyclesPartial は、サイクルが足りなくなったスプライトが、途中のドットまで出ることを確かめる。
// 幅 64 の透明なスプライトを count 枚置いたあとの番号に、幅 64 の赤いスプライトを置く。
func TestPPUObjectCyclesPartial(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		attr0 uint32
		count uint32
		want  int
	}{
		{"when 1210 - 18 x 64 = 58 cycles are left, 58 dots", 0, 18, 58},
		{"when affine and 1210 - 8 x 138 = 106 cycles are left, (106 - 10) / 2 dots", objAffine, 8, 48},
		{"when mosaic and 58 cycles are left, do not spread to the end of the block", objMosaic, 18, 58},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestObjectGBA()
			b := g.bus
			for i := range uint32(64 * 32 / 2) {
				b.write16(testOBJTile+512*32+i*2, 0x1111)
			}
			b.write16(0x0400004C, 15<<8)
			for i := range tt.count {
				b.writeAll(objectWrites(i, tt.attr0, 3<<14, 0))
			}
			b.writeAll(objectWrites(tt.count, tt.attr0, 3<<14, 512))
			b.writeAll(affineWrites(0x100, 0, 0, 0x100))
			out := g.RunFrame(machine.Input{})
			got := 0
			for x := 0; x < screenWidth && out.Frame.RGBAAt(x, 0) == wantRed; x++ {
				got++
			}
			if got != tt.want {
				t.Errorf("wrong number of dots\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
