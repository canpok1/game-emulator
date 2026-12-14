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
			name: "when LCDC bit 0 is 0, sprite is still drawn",
			lcdc: 0x92, setup: func(p *ppu) { setSolidTile(p, 0x0010); setObj(p, 0, 16, 8, 1, 0) },
			x: 0, y: 0, want: black,
		},
		{
			name: "when LCDC bit 0 is 0 and priority bit is set, sprite is in front of BG",
			lcdc: 0x92, setup: func(p *ppu) {
				setSolidTile(p, 0x0010)
				p.vram[tileMapLow] = 1
				setSolidTile(p, 0x0020)
				setObj(p, 0, 16, 8, 2, objAttrPriority)
			},
			x: 0, y: 0, want: black,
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
					setObj(p, i, 16, 168, 1, 0) // OAM の X が 168 なら画面の X は 160（画面の外）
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
		name     string
		lcdc     byte
		scx      byte
		wx       byte
		xs       []byte // OAM の X（Y はライン 10 に重なる値）
		wantDots int    // モード 3 のドット数
	}{
		{name: "when no sprite is on line, mode 3 is 172 dots", wantDots: 172},
		{name: "when sprite is at X 8, it waits 5 dots and fetches 6", xs: []byte{8}, wantDots: 183},
		{name: "when sprite is at X 12, it waits 1 dot and fetches 6", xs: []byte{12}, wantDots: 179},
		{name: "when sprite is at X 0, it takes 11 dots", xs: []byte{0}, wantDots: 183},
		{name: "when sprite is at X 0 and SCX is 3, it still takes 11 dots", scx: 3, xs: []byte{0}, wantDots: 186},
		{name: "when sprite is at X 1, its left edge is at screen X -7 and it waits 4 dots", xs: []byte{1}, wantDots: 182},
		{name: "when sprite is at X 7, its left edge is at screen X -1 and it does not wait", xs: []byte{7}, wantDots: 178},
		{name: "when sprite is at X 160, it is fetched at right edge", xs: []byte{160}, wantDots: 183},
		{name: "when sprite is at X 168, it is not fetched", xs: []byte{168}, wantDots: 172},
		{name: "when 2 sprites share a tile, second does not wait", xs: []byte{8, 10}, wantDots: 189},
		{name: "when SCX is 3, sprite at X 8 is 4 pixels from tile end and waits 2 dots", scx: 3, xs: []byte{8}, wantDots: 183},
		{name: "when 2 sprites have same X, second does not wait", xs: []byte{8, 8}, wantDots: 189},
		{name: "when 11 sprites are on line, only 10 are fetched", xs: []byte{8, 8, 8, 8, 8, 8, 8, 8, 8, 8, 8}, wantDots: 172 + 5 + 6*10},
		{name: "when LCDC bit 1 is 0, sprites do not make mode 3 longer", lcdc: 0x91, xs: []byte{8}, wantDots: 172},
		{name: "when sprite is on window, wait follows window tile", lcdc: 0xB3, wx: 7 + 4, xs: []byte{8 + 4}, wantDots: 172 + 6 + 5 + 6},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			lcdc := tt.lcdc
			if lcdc == 0 {
				lcdc = 0x93
			}
			p, _ := newTestPPU(lcdc, func(p *ppu) {
				p.scx, p.wx = tt.scx, tt.wx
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
			if n != tt.wantDots {
				t.Errorf("wrong mode 3 length\nwant:%d\ngot :%d", tt.wantDots, n)
			}
		})
	}
}

// TestPPUSpriteSizeChange は、スプライトを選んだあと、取り込む前に 8×16 から 8×8 に変えても止まらないことを確かめる。
func TestPPUSpriteSizeChange(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		attr byte
	}{
		{name: "when size changes to 8x8 before fetch, sprite without flip does not panic", attr: 0},
		{name: "when size changes to 8x8 before fetch, Y flipped sprite does not panic", attr: objAttrYFlip},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newTestPPU(0x97, func(p *ppu) { setObj(p, 0, 16, 88, 0, tt.attr) })
			for p.line != 12 || p.mode != modeDraw {
				p.tick()
			}
			p.lcdc = 0x93 // 8×8 に変える（X が 80 の画素を出す前）
			runToVBlank(p)
		})
	}
}

// TestPPUOAMScanDuringDMA は、モード 2 のあいだに OAM DMA が動いていたラインではスプライトを選ばないことを、
// バスから DMA を始めて確かめる。DMA の転送元にも同じスプライトを置き、転送で OAM が変わっても選ばれる中身は同じにする。
func TestPPUOAMScanDuringDMA(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		startDMA bool
		wantObjs int
	}{
		{name: "when OAM DMA runs during mode 2, no sprite is selected", startDMA: true, wantObjs: 0},
		{name: "when OAM DMA does not run, sprite is selected", startDMA: false, wantObjs: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, modelDMG)
			b.ppu.writeLCDC(0)
			setObj(b.ppu, 0, 10+objYOffset, 8, 0, 0)
			copy(b.wram[:], b.ppu.oam[:objBytes])
			b.ppu.writeLCDC(0x93)
			for b.ppu.line != 10 || b.ppu.mode != modeOAM {
				b.tick()
			}
			if tt.startDMA {
				b.write(0xFF46, 0xC0) // $C000（WRAM）から
			}
			for b.ppu.mode != modeDraw {
				b.tick()
			}
			if got := len(b.ppu.objs); got != tt.wantObjs {
				t.Errorf("wrong number of selected sprites\nwant:%d\ngot :%d", tt.wantObjs, got)
			}
		})
	}
}
