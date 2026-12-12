package gb

import (
	"image/color"
	"testing"
)

// setObj は OAM の i 番目のスプライトを置く。
func setObj(p *ppu, i int, y, x, tile, attr byte) {
	copy(p.oam[i*objBytes:], []byte{y, x, tile, attr})
}

// setLeftHalfTile は VRAM の中の位置 addr のタイルを、左 4 画素が色番号 1・右 4 画素が透明（色番号 0）で埋める。
func setLeftHalfTile(p *ppu, addr int) {
	for i := 0; i < 16; i += 2 {
		p.vram[addr+i] = 0xF0
	}
}

// TestPPUSprite は、スプライトの画素が正しい位置・色・優先で出ることを確かめる。
// 背景は色番号 0（白）、BGP=$E4、OBP0=$E4（色番号 n がそのまま階調 n）、OBP1=$FF（すべて黒）。
func TestPPUSprite(t *testing.T) {
	t.Parallel()

	white, light, black := shades[0], shades[1], shades[3]
	tests := []struct {
		name  string
		lcdc  byte
		setup func(p *ppu)
		x, y  int
		want  color.RGBA
	}{
		{
			name: "when sprite is at OAM Y 16 and X 8, its top-left pixel is at (0, 0)",
			lcdc: 0x93, setup: func(p *ppu) { setSolidTile(p, 0x0010); setObj(p, 0, 16, 8, 1, 0) },
			x: 0, y: 0, want: black,
		},
		{
			name: "when sprite is 8 pixels tall, line 8 is not covered",
			lcdc: 0x93, setup: func(p *ppu) { setSolidTile(p, 0x0010); setObj(p, 0, 16, 8, 1, 0) },
			x: 0, y: 8, want: white,
		},
		{
			name: "when LCDC bit 1 is 0, sprites are not drawn",
			lcdc: 0x91, setup: func(p *ppu) { setSolidTile(p, 0x0010); setObj(p, 0, 16, 8, 1, 0) },
			x: 0, y: 0, want: white,
		},
		{
			name: "when sprite pixel is color 0, it is transparent",
			lcdc: 0x93, setup: func(p *ppu) { setLeftHalfTile(p, 0x0010); setObj(p, 0, 16, 8, 1, 0) },
			x: 4, y: 0, want: white,
		},
		{
			name: "when OAM X is 4, left 4 pixels are cut off",
			lcdc: 0x93, setup: func(p *ppu) { setLeftHalfTile(p, 0x0010); setObj(p, 0, 16, 4, 1, 0) },
			x: 0, y: 0, want: white,
		},
		{
			name: "when X flip is set, left half tile is drawn on the right",
			lcdc: 0x93, setup: func(p *ppu) { setLeftHalfTile(p, 0x0010); setObj(p, 0, 16, 8, 1, objAttrXFlip) },
			x: 4, y: 0, want: light,
		},
		{
			name: "when Y flip is set, row 7 of tile is drawn on top",
			lcdc: 0x93, setup: func(p *ppu) {
				p.vram[0x0010+14] = 0xFF // 7 行目だけ色番号 1
				setObj(p, 0, 16, 8, 1, objAttrYFlip)
			},
			x: 0, y: 0, want: light,
		},
		{
			name: "when attr bit 4 is set, OBP1 is used",
			lcdc: 0x93, setup: func(p *ppu) { setLeftHalfTile(p, 0x0010); setObj(p, 0, 16, 8, 1, objAttrPalette) },
			x: 0, y: 0, want: black,
		},
		{
			name: "when sprite is 8x16, lower half uses odd tile",
			lcdc: 0x97, setup: func(p *ppu) { setSolidTile(p, 0x0030); setObj(p, 0, 16, 8, 2, 0) },
			x: 0, y: 8, want: black,
		},
		{
			name: "when sprite is 8x16, bit 0 of tile number is ignored",
			lcdc: 0x97, setup: func(p *ppu) { setSolidTile(p, 0x0020); setObj(p, 0, 16, 8, 3, 0) },
			x: 0, y: 0, want: black,
		},
		{
			name: "when priority bit is set and BG color is 1-3, BG is in front",
			lcdc: 0x93, setup: func(p *ppu) {
				setLeftHalfTile(p, 0x0010)
				p.vram[tileMapLow] = 1
				setSolidTile(p, 0x0020)
				setObj(p, 0, 16, 8, 2, objAttrPriority)
			},
			x: 0, y: 0, want: light,
		},
		{
			name: "when priority bit is set and BG color is 0, sprite is in front",
			lcdc: 0x93, setup: func(p *ppu) {
				setLeftHalfTile(p, 0x0010)
				p.vram[tileMapLow] = 1
				setSolidTile(p, 0x0020)
				setObj(p, 0, 16, 8, 2, objAttrPriority)
			},
			x: 4, y: 0, want: black,
		},
		{
			name: "when sprites overlap, smaller X is in front",
			lcdc: 0x93, setup: func(p *ppu) {
				setLeftHalfTile(p, 0x0010)
				setSolidTile(p, 0x0020)
				setObj(p, 0, 16, 10, 2, 0)
				setObj(p, 1, 16, 8, 1, 0)
			},
			x: 2, y: 0, want: light,
		},
		{
			name: "when sprites have same X, earlier in OAM is in front",
			lcdc: 0x93, setup: func(p *ppu) {
				setLeftHalfTile(p, 0x0010)
				setSolidTile(p, 0x0020)
				setObj(p, 0, 16, 8, 1, 0)
				setObj(p, 1, 16, 8, 2, 0)
			},
			x: 0, y: 0, want: light,
		},
		{
			name: "when front sprite pixel is transparent, back sprite shows through",
			lcdc: 0x93, setup: func(p *ppu) {
				setLeftHalfTile(p, 0x0010)
				setSolidTile(p, 0x0020)
				setObj(p, 0, 16, 8, 1, 0)
				setObj(p, 1, 16, 8, 2, 0)
			},
			x: 4, y: 0, want: black,
		},
		{
			name: "when 11 sprites are on a line, 11th in OAM is not drawn",
			lcdc: 0x93, setup: func(p *ppu) {
				setSolidTile(p, 0x0010)
				for i := range 10 {
					setObj(p, i, 16, 168, 1, 0) // 画面の外（X=160）
				}
				setObj(p, 10, 16, 8, 1, 0)
			},
			x: 0, y: 0, want: white,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newTestPPU(tt.lcdc, func(p *ppu) {
				p.bgp, p.obp0, p.obp1 = 0xE4, 0xE4, 0xFF
				tt.setup(p)
			})
			runToVBlank(p)
			if got := p.frame.RGBAAt(tt.x, tt.y); got != tt.want {
				t.Errorf("wrong pixel at (%d, %d)\nwant:%v\ngot :%v", tt.x, tt.y, tt.want, got)
			}
		})
	}
}

// TestPPUSpriteDrawLength は、スプライトでモード 3 が長くなるドット数を確かめる（docs/spec/gb/ppu.md の OBJ penalty）。
func TestPPUSpriteDrawLength(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		scx   byte
		xs    []byte // OAM の X（Y はライン 10 に重なる値）
		wantN int
	}{
		{name: "when no sprite is on line, mode 3 is 172 dots", wantN: 172},
		{name: "when sprite is at X 8, it waits 5 dots and fetches 6", xs: []byte{8}, wantN: 183},
		{name: "when sprite is at X 12, it waits 1 dot and fetches 6", xs: []byte{12}, wantN: 179},
		{name: "when sprite is at X 0, it takes 11 dots", xs: []byte{0}, wantN: 183},
		{name: "when sprite is at X 0 and SCX is 3, it still takes 11 dots", scx: 3, xs: []byte{0}, wantN: 186},
		{name: "when sprite is at X 1, its left edge is at screen X -7 and it waits 4 dots", xs: []byte{1}, wantN: 182},
		{name: "when sprite is at X 7, its left edge is at screen X -1 and it does not wait", xs: []byte{7}, wantN: 178},
		{name: "when sprite is at X 160, it is fetched at right edge", xs: []byte{160}, wantN: 183},
		{name: "when sprite is at X 168, it is not fetched", xs: []byte{168}, wantN: 172},
		{name: "when 2 sprites share a tile, second does not wait", xs: []byte{8, 10}, wantN: 189},
		{name: "when SCX is 3, sprite at X 8 is 4 pixels from tile end and waits 2 dots", scx: 3, xs: []byte{8}, wantN: 183},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newTestPPU(0x93, func(p *ppu) {
				p.scx = tt.scx
				for i, x := range tt.xs {
					setObj(p, i, 10+objYOffset, x, 0, 0)
				}
			})
			for p.line != 10 || p.mode != modeDraw {
				p.tick()
			}
			n := 0
			for p.mode == modeDraw {
				p.tick()
				n++
			}
			if n != tt.wantN {
				t.Errorf("wrong mode 3 length\nwant:%d\ngot :%d", tt.wantN, n)
			}
		})
	}
}

// TestPPUOAMScanDuringDMA は、OAM DMA の転送中はモード 2 でスプライトを選ばないことを確かめる。
func TestPPUOAMScanDuringDMA(t *testing.T) {
	t.Parallel()

	p, _ := newTestPPU(0x93, func(p *ppu) { setSolidTile(p, 0x0010); setObj(p, 0, 16, 8, 1, 0) })
	p.dmaActive = true
	runToVBlank(p)
	if got := p.frame.RGBAAt(0, 0); got != shades[0] {
		t.Errorf("wrong pixel at (0, 0)\nwant:%v\ngot :%v", shades[0], got)
	}
}
