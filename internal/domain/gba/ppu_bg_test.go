package gba

import (
	"image/color"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

const testVRAM = 0x06000000

// memoryWrite は 16 ビットの書き込み 1 回。
type memoryWrite struct{ addr, value uint32 }

func (b *bus) writeAll(writes []memoryWrite) {
	for _, w := range writes {
		b.write16(w.addr, w.value)
	}
}

// newTestTileGBA は、背景のタイルを置いた GBA を作る。タイルの表は 0（どこもタイル 0）、タイル 0 は透明。
//
// パレットは、0 番（バックドロップ）が青、1 番と 17 番（16 色のパレット 1 の 1 番）が赤と緑。
// $4000 からのタイルの置き場所の、16 色のタイル 1 と 256 色のタイル 2 は、左上の 1 ドットだけ 1 番の色。
func newTestTileGBA() *gba {
	g := newTestGBA()
	g.bus.writeAll([]memoryWrite{
		{0x05000000, testBlue},
		{0x05000002, testRed},
		{0x05000000 + 17*2, testGreen},
		{testVRAM + tileBlock + 32, 1},
		{testVRAM + tileBlock + 2*64, 1},
	})
	return g
}

// TestPPUText は、回転なしのタイルの背景 BG0 の、ドットの位置と色を確かめる。
// BG0 のタイルは $4000 から、表は $8000（ブロック 16）から置く。
func TestPPUText(t *testing.T) {
	t.Parallel()

	const (
		control = 1<<2 | 16<<8
		tileMap = testVRAM + 16*mapBlock
		bg0CNT  = 0x04000008
		bg0X    = 0x04000010
		bg0Y    = 0x04000012
	)
	tests := []struct {
		name   string
		writes []memoryWrite
		x, y   int
		want   color.RGBA
	}{
		{"when tile is at column 2 row 1, draw at (16, 8)", []memoryWrite{{tileMap + (32+2)*2, 1}}, 16, 8, wantRed},
		{"when dot is 0, backdrop", []memoryWrite{{tileMap, 1}}, 1, 0, wantBlue},
		{"when palette 1, use color 17", []memoryWrite{{tileMap, 1<<12 | 1}}, 0, 0, wantGreen},
		{"when flip x, draw at right end", []memoryWrite{{tileMap, mapFlipX | 1}}, 7, 0, wantRed},
		{"when flip y, draw at bottom", []memoryWrite{{tileMap, mapFlipY | 1}}, 0, 7, wantRed},
		{"when 256 colors, tile is 64 bytes", []memoryWrite{{bg0CNT, control | bg256}, {tileMap, 1<<12 | 2}}, 0, 0, wantRed},
		{"when 256 colors and flip x, draw at right end", []memoryWrite{{bg0CNT, control | bg256}, {tileMap, mapFlipX | 2}}, 7, 0, wantRed},
		{"when scroll, move left and up", []memoryWrite{{tileMap + (32+2)*2, 1}, {bg0X, 3}, {bg0Y, 5}}, 13, 3, wantRed},
		{"when scroll past the map, wrap", []memoryWrite{{tileMap, 1}, {bg0X, 250}, {bg0Y, 253}}, 6, 3, wantRed},
		{"when scroll has unused bits, ignore them", []memoryWrite{{tileMap, 1}, {bg0X, 0xFE00}, {bg0Y, 0xFE00}}, 0, 0, wantRed},
		{"when BG3, use its own scroll", []memoryWrite{
			{0x04000000, dispBG0 << 3}, {bg0CNT + 6, control}, {tileMap + (32+2)*2, 1}, {bg0X, 1}, {bg0X + 12, 3}, {bg0Y + 12, 5},
		}, 13, 3, wantRed},
		{"when palette color has bit 15, still opaque", []memoryWrite{{tileMap, 1}, {0x05000002, 0x8000}}, 0, 0, wantBlack},
		{"when 512 wide, right map follows", []memoryWrite{{bg0CNT, control | 1<<14}, {tileMap + mapBlock, 1}, {bg0X, 256}}, 0, 0, wantRed},
		{"when 512 high, lower map follows", []memoryWrite{{bg0CNT, control | 2<<14}, {tileMap + mapBlock, 1}, {bg0Y, 256}}, 0, 0, wantRed},
		{"when 512 both, lower left is third", []memoryWrite{{bg0CNT, control | 3<<14}, {tileMap + 2*mapBlock, 1}, {bg0Y, 256}}, 0, 0, wantRed},
		{"when 512 both, lower right is fourth", []memoryWrite{{bg0CNT, control | 3<<14}, {tileMap + 3*mapBlock, 1}, {bg0X, 256}, {bg0Y, 256}}, 0, 0, wantRed},
		{"when 16 color tile is over 64KB, transparent", []memoryWrite{{bg0CNT, 3<<2 | 16<<8}, {tileMap, 512}, {testVRAM + 0x10000, 1}}, 0, 0, wantBlue},
		{"when 256 color tile is over 64KB, transparent", []memoryWrite{{bg0CNT, 3<<2 | 16<<8 | bg256}, {tileMap, 256}, {testVRAM + 0x10000, 1}}, 0, 0, wantBlue},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestTileGBA()
			g.bus.writeAll([]memoryWrite{{0x04000000, dispBG0}, {bg0CNT, control}})
			g.bus.writeAll(tt.writes)
			out := g.RunFrame(machine.Input{})
			if got := out.Frame.RGBAAt(tt.x, tt.y); got != tt.want {
				t.Errorf("wrong color\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestPPUPriority は、左上のドットで背景が重なったとき、どれが手前に出るかを確かめる。
// BG0 と BG3 は回転なし、BG2 は回転・拡大縮小で、BG0 は緑、BG2 と BG3 は赤のドットを置く。
func TestPPUPriority(t *testing.T) {
	t.Parallel()

	const (
		map0 = 16 << 8
		map1 = 17 << 8
	)
	tests := []struct {
		name     string
		dispcnt  uint32
		priority [bgCount]uint32
		want     color.RGBA
	}{
		{"when same priority, lower number is in front", dispBG0 | dispBG0<<3, [bgCount]uint32{}, wantGreen},
		{"when lower priority value, in front", dispBG0 | dispBG0<<3, [bgCount]uint32{0: 1}, wantRed},
		{"when lowest priority, still in front of backdrop", dispBG0, [bgCount]uint32{0: 3}, wantGreen},
		{"when front one is off, show back one", dispBG0 << 3, [bgCount]uint32{}, wantRed},
		{"when mode 1 and BG2 is in front, show BG2", 1 | dispBG0 | dispBG0<<2, [bgCount]uint32{0: 2, 2: 1}, wantRed},
		{"when mode 1, BG3 does not exist", 1 | dispBG0<<3, [bgCount]uint32{}, wantBlue},
		{"when mode 2, BG0 does not exist", 2 | dispBG0, [bgCount]uint32{}, wantBlue},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestTileGBA()
			g.bus.writeAll([]memoryWrite{
				{0x04000000, tt.dispcnt},
				{0x04000008, 1<<2 | map0 | tt.priority[0]},
				{0x0400000C, 1<<2 | map1 | tt.priority[2]},
				{0x0400000E, 1<<2 | map1 | tt.priority[3]},
				{testVRAM + 16*mapBlock, 1<<12 | 1},
				// 回転なしではタイル 1、回転・拡大縮小（256 色）ではタイル 1 の先頭のドットが 1
				{testVRAM + 17*mapBlock, 1},
				{testVRAM + tileBlock + 64, 1},
			})
			out := g.RunFrame(machine.Input{})
			if got := out.Frame.RGBAAt(0, 0); got != tt.want {
				t.Errorf("wrong color\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestPPUAffine は、回転・拡大縮小のあるタイルの背景 BG2（128×128）の、ドットの位置を確かめる。
// 背景の (8, 16) に赤いドットを 1 つ置く。ほかは透明。
func TestPPUAffine(t *testing.T) {
	t.Parallel()

	const (
		control = 1<<2 | 16<<8
		bg2CNT  = 0x0400000C
		bg2PA   = 0x04000020
		bg2PB   = 0x04000022
		bg2PC   = 0x04000024
		bg2PD   = 0x04000026
		bg2X    = 0x04000028
		bg2Y    = 0x0400002C
		minus1  = 0xFF00
	)
	tests := []struct {
		name   string
		writes []memoryWrite
		x, y   int
		want   color.RGBA
	}{
		{"when no change, same position", nil, 8, 16, wantRed},
		{"when reference is moved, shift", []memoryWrite{{bg2X, 3 << 8}, {bg2Y, 5 << 8}}, 5, 11, wantRed},
		{"when reference is negative, shift to right", []memoryWrite{{bg2X, 0xF600}, {bg2X + 2, 0x0FFF}}, 18, 16, wantRed},
		{"when half step, double size", []memoryWrite{{bg2PA, 0x80}, {bg2PD, 0x80}}, 17, 33, wantRed},
		{"when rotated 90 degrees, swap x and y", []memoryWrite{{bg2PA, 0}, {bg2PB, 0x100}, {bg2PC, 0x100}, {bg2PD, 0}}, 16, 8, wantRed},
		{"when mirrored, count from the right", []memoryWrite{{bg2PA, minus1}, {bg2X, 127 << 8}}, 119, 16, wantRed},
		{"when outside and no wrap, transparent", nil, 128 + 8, 16, wantBlue},
		{"when outside and wrap, repeat", []memoryWrite{{bg2CNT, control | bgWrap}}, 128 + 8, 16, wantRed},
		{"when size is 256, map has 32 columns", []memoryWrite{
			{bg2CNT, control | 1<<14}, {testVRAM + 16*mapBlock + 2*32 + 2, 1},
		}, 16, 16, wantRed},
		{"when size is 1024, map has 128 columns", []memoryWrite{
			{bg2CNT, control | 3<<14}, {testVRAM + 16*mapBlock + 2*128 + 100, 1}, {bg2X, 800 << 8 & 0xFFFF}, {bg2X + 2, 800 << 8 >> 16},
		}, 0, 16, wantRed},
		{"when PB is negative, slant to right", []memoryWrite{{bg2PB, minus1}}, 8 + 16, 16, wantRed},
		{"when BG3, use its own registers", []memoryWrite{
			{0x04000000, 2 | dispBG0<<3}, {0x0400000E, control}, {bg2X, 1 << 8}, {bg2X + 0x10, 3 << 8}, {bg2Y + 0x10, 5 << 8},
		}, 5, 11, wantRed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestTileGBA()
			g.bus.writeAll([]memoryWrite{
				{0x04000000, 2 | dispBG0<<2},
				{bg2CNT, control},
				{testVRAM + 16*mapBlock + 2*16, 1 << 8}, // 16 列の表の (1, 2)
				{testVRAM + tileBlock + 64, 1},
				{testVRAM + tileBlock + 2*64, 0},
			})
			g.bus.writeAll(tt.writes)
			out := g.RunFrame(machine.Input{})
			if got := out.Frame.RGBAAt(tt.x, tt.y); got != tt.want {
				t.Errorf("wrong color\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestPPUAffineBitmap は、ビットマップにも BG2 の回転・拡大縮小が効き、外側はバックドロップになることを確かめる。
// どのモードでも、ビットマップの (0, 0) に赤いドットを置き、x を 10 右へ、y を 20 下へずらす。
func TestPPUAffineBitmap(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		mode  uint32
		value uint32
		x, y  int
		want  color.RGBA
	}{
		{"when mode 3, shift", 3, testRed, 10, 20, wantRed},
		{"when mode 4, shift", 4, 1, 10, 20, wantRed},
		{"when mode 5, shift", 5, testRed, 10, 20, wantRed},
		{"when direct color has bit 15, still opaque", 3, 0x8000, 10, 20, wantBlack},
		{"when mode 3 and outside, backdrop", 3, testRed, 9, 20, wantBlue},
		{"when mode 4 and outside, backdrop", 4, 1, 10, 19, wantBlue},
		{"when mode 5 and outside, backdrop", 5, testRed, 9, 20, wantBlue},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestGBA()
			g.bus.writeAll([]memoryWrite{
				{0x05000000, testBlue},
				{0x05000002, testRed},
				{0x04000000, tt.mode | dispBG0<<2},
				{testVRAM, tt.value},
				{0x04000028, 0x10000 - 10<<8}, {0x0400002A, 0xFFFF},
				{0x0400002C, 0x10000 - 20<<8}, {0x0400002E, 0xFFFF},
			})
			out := g.RunFrame(machine.Input{})
			if got := out.Frame.RGBAAt(tt.x, tt.y); got != tt.want {
				t.Errorf("wrong color\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestPPUAffineReference は、位置のレジスタ（BG2Y）を書いたときに、いつ効くかを確かめる。
// モード 3 の (0, 30) に赤いドットを置き、左端のどのラインに出るかを見る。
func TestPPUAffineReference(t *testing.T) {
	t.Parallel()

	const bg2Y = 0x0400002C
	tests := []struct {
		name   string
		frames int
		line   int64 // BG2Y に 20 を書くライン
		want   int
	}{
		{"when written before the first line, shift from the top", 1, 0, 10},
		{"when written in the middle, start from that line", 1, 15, 15 + 10},
		{"when next frame, start from the top again", 2, 15, 10},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestGBA()
			b := g.bus
			b.writeAll([]memoryWrite{
				{0x04000000, 3 | dispBG0<<2},
				{testVRAM + 30*screenWidth*2, testRed},
			})
			b.clk.now = 0
			b.advance(tt.line * cyclesPerLine)
			b.write16(bg2Y, 20<<8)
			var out machine.Output
			for range tt.frames {
				out = g.RunFrame(machine.Input{})
			}
			got := -1
			for y := range screenHeight {
				if out.Frame.RGBAAt(0, y) == wantRed {
					got = y
				}
			}
			if got != tt.want {
				t.Errorf("wrong line\nwant:%d\ngot :%d", tt.want, got)
			}
		})
	}
}

// TestPPURegister は、画面のレジスタに $FFFF を書いて読める値を確かめる。
func TestPPURegister(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		addr uint32
		want uint32
	}{
		{"when green swap, keep value", 0x04000002, 0xFFFF},
		{"when BG0CNT, bit 13 is unused", 0x04000008, 0xDFFF},
		{"when BG1CNT, bit 13 is unused", 0x0400000A, 0xDFFF},
		{"when BG2CNT, all bits", 0x0400000C, 0xFFFF},
		{"when BG3CNT, all bits", 0x0400000E, 0xFFFF},
		{"when WININ, 6 bits each", 0x04000048, 0x3F3F},
		{"when WINOUT, 6 bits each", 0x0400004A, 0x3F3F},
		{"when BLDCNT, 14 bits", 0x04000050, 0x3FFF},
		{"when BLDALPHA, 5 bits each", 0x04000052, 0x1F1F},
		{"when BLDY, write only", 0x04000054, 0xFFFE}, // 先読みした命令（自分自身への分岐）の下位
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestGBA(0, 0xEAFFFFFE).bus
			b.write16(tt.addr, 0xFFFF)
			if got := b.read16(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#x\ngot :%#x", tt.want, got)
			}
		})
	}
}
