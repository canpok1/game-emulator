package gba

import (
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// TestPPUMosaic は、モザイクで、ひとまとまりの左上のドットの色が広がることを確かめる。
// 赤いドットを 1 つ置き、画面に出た赤いドットの範囲（左・上・右・下。右・下は最後の次）を比べる。
func TestPPUMosaic(t *testing.T) {
	t.Parallel()

	const (
		mosaic4x3 = 2<<4 | 3 // 背景は 4×3
		bitmapDot = testVRAM + (6*screenWidth+8)*2
	)
	objects := uint32(dispOBJ | dispOBJ1D)
	bitmap := []memoryWrite{{0x04000020, 0x100}, {0x04000026, 0x100}}
	tests := []struct {
		name    string
		dispcnt uint32
		mosaic  uint32
		writes  []memoryWrite
		want    [4]int
	}{
		{"when text, spread the left top dot", dispBG0, mosaic4x3, []memoryWrite{
			{0x04000008, 16<<8 | bgMosaic}, {testVRAM + 16*mapBlock, 1}, {testVRAM + 32, 1},
		}, [4]int{0, 0, 4, 3}},
		{"when text and mosaic bit is 0, one dot", dispBG0, mosaic4x3, []memoryWrite{
			{0x04000008, 16 << 8}, {testVRAM + 16*mapBlock, 1}, {testVRAM + 32, 1},
		}, [4]int{0, 0, 1, 1}},
		{"when text and size is 0, one dot", dispBG0, 0, []memoryWrite{
			{0x04000008, 16<<8 | bgMosaic}, {testVRAM + 16*mapBlock, 1}, {testVRAM + 32, 1},
		}, [4]int{0, 0, 1, 1}},
		{"when text and dot is not at the left top, hide", dispBG0, mosaic4x3, []memoryWrite{
			{0x04000008, 16<<8 | bgMosaic}, {testVRAM + 16*mapBlock, 1}, {testVRAM + 32, 1 << 4},
		}, [4]int{}},
		// ずらしたので、絵の (1, 1) が画面の (0, 0) に来る
		{"when text is scrolled, blocks start at the screen corner", dispBG0, mosaic4x3, []memoryWrite{
			{0x04000008, 16<<8 | bgMosaic}, {0x04000010, 1}, {0x04000012, 1},
			{testVRAM + 16*mapBlock, 1}, {testVRAM + 32 + 4, 1 << 4},
		}, [4]int{0, 0, 4, 3}},
		// 1 ライン下がるごとに絵が 1 ドット左にずれる。ライン 6 では、絵の x = 14 が画面の x = 8 に来る
		{"when bitmap is sheared, use the top line of the block", 3 | dispBG0<<2, mosaic4x3, append([]memoryWrite{
			{0x0400000C, bgMosaic}, {0x04000022, 0x100}, {bitmapDot + 6*2, testRed},
		}, bitmap...), [4]int{8, 6, 12, 9}},
		{"when bitmap, spread the left top dot", 3 | dispBG0<<2, mosaic4x3, append([]memoryWrite{
			{0x0400000C, bgMosaic}, {bitmapDot, testRed},
		}, bitmap...), [4]int{8, 6, 12, 9}},

		// スプライトの絵の左上（タイル 1）のドットだけが赤い
		{"when object, spread the left top dot", objects, 2<<12 | 3<<8,
			objectWrites(0, objMosaic|6, 8, 1), [4]int{8, 6, 12, 9}},
		{"when affine object, spread the left top dot", objects, 2<<12 | 3<<8,
			append(objectWrites(0, objMosaic|objAffine|6, 8, 1), affineWrites(0x100, 0, 0, 0x100)...), [4]int{8, 6, 12, 9}},
		{"when object is upside down, spread the left bottom dot", objects, 2<<12 | 3<<8,
			objectWrites(0, objMosaic|6, objFlipY|8, 3), [4]int{8, 6, 12, 9}},
		{"when object and mosaic bit is 0, one dot", objects, 2<<12 | 3<<8,
			objectWrites(0, 6, 8, 1), [4]int{8, 6, 9, 7}},
		{"when object is not at the start of a block, cut at the object", objects, 2<<12 | 3<<8,
			objectWrites(0, objMosaic|7, 10, 1), [4]int{10, 7, 12, 9}},
		// 右端（x = 15）のドットが赤い。まとまりは 5 ドットずつなので、15 から 19 まで
		{"when object ends in a block, spread over the right end", objects, 4 << 8,
			objectWrites(0, objMosaic, 8, 2), [4]int{15, 0, 20, 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newTestObjectGBA()
			b := g.bus
			b.writeAll([]memoryWrite{
				{0x04000000, tt.dispcnt},
				{0x05000002, testRed},
				{0x0400004C, tt.mosaic},
				{testOBJTile + 32, 1},
				{testOBJTile + 64 + 2, 1 << 12},
				{testOBJTile + 96 + 28, 1},
			})
			b.writeAll(tt.writes)
			out := g.RunFrame(machine.Input{})
			var got [4]int
			for y := range screenHeight {
				for x := range screenWidth {
					if out.Frame.RGBAAt(x, y) != wantRed {
						continue
					}
					if got[2] == 0 {
						got[0], got[1] = x, y
					}
					got[2], got[3] = x+1, y+1
				}
			}
			if got != tt.want {
				t.Errorf("wrong area\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
