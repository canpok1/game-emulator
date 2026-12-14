package gb

import (
	"image/color"
	"testing"
)

// newTestCGBPPU は newTestPPU と同じく、ライン 0 の初めから動く GBC（CGB モード）の PPU を作る。
func newTestCGBPPU(lcdc byte, setup func(p *ppu)) *ppu {
	p := newPPU(&interrupts{}, modelCGB)
	p.writeLCDC(0)
	if setup != nil {
		setup(p)
	}
	p.writeLCDC(lcdc)
	p.hideFrame = false
	return p
}

// setColor は GBC のパレット c の、パレット palette の色 n を 15 ビットの色 v にする。
func setColor(c *colorPalette, palette, n int, v uint16) {
	i := palette*paletteBytes + n*2
	c.ram[i], c.ram[i+1] = byte(v), byte(v>>8)
}

// GBC の 15 ビットの色と、それを画面の色にしたもの。
const (
	cgbRed  = 0x001F
	cgbBlue = 0x7C00
)

var (
	rgbRed   = color.RGBA{R: 0xFF, A: 0xFF}
	rgbBlue  = color.RGBA{B: 0xFF, A: 0xFF}
	rgbWhite = color.RGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
)

// TestPPUCGBBackground は、GBC の背景が背景マップの属性（パレット・バンク・反転・優先）とカラーパレットで描かれることを確かめる。
// タイル 1（$8010）は色番号 3 で埋め、属性はタイルマップの先頭（$9800）の 1 つだけに置く。
func TestPPUCGBBackground(t *testing.T) {
	t.Parallel()

	solidTile1 := func(p *ppu) { setSolidTile(p, 0x0010); p.vram[tileMapLow] = 1 }
	// leftColumnTile1 はタイル 1 の左端の列だけを色番号 3 にする
	leftColumnTile1 := func(p *ppu) {
		for i := range 16 {
			p.vram[0x0010+i] = 0x80
		}
		p.vram[tileMapLow] = 1
	}
	// topRowTile1 はタイル 1 のいちばん上の行だけを色番号 3 にする
	topRowTile1 := func(p *ppu) { p.vram[0x0010], p.vram[0x0011] = 0xFF, 0xFF; p.vram[tileMapLow] = 1 }
	attr := func(p *ppu, a byte) { p.vram[vramBankSize+tileMapLow] = a }
	tests := []struct {
		name  string
		lcdc  byte
		setup func(p *ppu)
		x, y  int
		want  color.RGBA
	}{
		{
			name: "when power is on, background palettes are white",
			lcdc: 0x91, setup: solidTile1,
			x: 0, y: 0, want: rgbWhite,
		},
		{
			name: "when attribute selects palette 1, use its color",
			lcdc: 0x91, setup: func(p *ppu) { solidTile1(p); attr(p, 1); setColor(&p.bgPalette, 1, 3, cgbRed) },
			x: 0, y: 0, want: rgbRed,
		},
		{
			name: "when attribute is not set, use palette 0",
			lcdc: 0x91, setup: func(p *ppu) {
				solidTile1(p)
				setColor(&p.bgPalette, 0, 3, cgbBlue)
				setColor(&p.bgPalette, 1, 3, cgbRed)
			},
			x: 0, y: 0, want: rgbBlue,
		},
		{
			name: "when attribute selects bank 1, take tile from VRAM bank 1",
			lcdc: 0x91, setup: func(p *ppu) {
				setSolidTile(p, vramBankSize+0x0010)
				p.vram[tileMapLow] = 1
				attr(p, bgAttrBank)
				setColor(&p.bgPalette, 0, 3, cgbRed)
				setColor(&p.bgPalette, 0, 0, cgbBlue)
			},
			x: 0, y: 0, want: rgbRed,
		},
		{
			name: "when attribute selects bank 0, ignore tile in VRAM bank 1",
			lcdc: 0x91, setup: func(p *ppu) {
				setSolidTile(p, vramBankSize+0x0010)
				p.vram[tileMapLow] = 1
				setColor(&p.bgPalette, 0, 3, cgbRed)
				setColor(&p.bgPalette, 0, 0, cgbBlue)
			},
			x: 0, y: 0, want: rgbBlue,
		},
		{
			name: "when X flip is not set, left column is on the left",
			lcdc: 0x91, setup: func(p *ppu) { leftColumnTile1(p); setColor(&p.bgPalette, 0, 3, cgbRed) },
			x: 0, y: 0, want: rgbRed,
		},
		{
			name: "when X flip is set, left column is on the right",
			lcdc: 0x91, setup: func(p *ppu) { leftColumnTile1(p); attr(p, bgAttrXFlip); setColor(&p.bgPalette, 0, 3, cgbRed) },
			x: 7, y: 0, want: rgbRed,
		},
		{
			name: "when Y flip is set, top row is at the bottom",
			lcdc: 0x91, setup: func(p *ppu) { topRowTile1(p); attr(p, bgAttrYFlip); setColor(&p.bgPalette, 0, 3, cgbRed) },
			x: 0, y: 7, want: rgbRed,
		},
		{
			name: "when Y flip is set, top row is not at the top",
			lcdc: 0x91, setup: func(p *ppu) { topRowTile1(p); attr(p, bgAttrYFlip); setColor(&p.bgPalette, 0, 3, cgbRed) },
			x: 0, y: 0, want: rgbWhite,
		},
		{
			name: "when LCDC bit 0 is 0, background is still drawn",
			lcdc: 0x90, setup: func(p *ppu) { solidTile1(p); setColor(&p.bgPalette, 0, 3, cgbRed) },
			x: 0, y: 0, want: rgbRed,
		},
		{
			name: "when window attribute selects palette 1, use its color",
			lcdc: 0xF1, setup: func(p *ppu) {
				setSolidTile(p, 0x0010)
				p.vram[tileMapHigh] = 1
				p.vram[vramBankSize+tileMapHigh] = 1
				p.wx = windowXOffset
				setColor(&p.bgPalette, 1, 3, cgbRed)
			},
			x: 0, y: 0, want: rgbRed,
		},
		{
			name: "when LCDC bit 0 is 0, window is still drawn",
			lcdc: 0xF0, setup: func(p *ppu) {
				setSolidTile(p, 0x0010)
				p.vram[tileMapHigh] = 1
				p.wx = windowXOffset
				setColor(&p.bgPalette, 0, 3, cgbRed)
			},
			x: 0, y: 0, want: rgbRed,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := newTestCGBPPU(tt.lcdc, tt.setup)
			runToVBlank(p)
			if got := p.frame.RGBAAt(tt.x, tt.y); got != tt.want {
				t.Errorf("wrong color at (%v, %v)\nwant:%v\ngot :%v", tt.x, tt.y, tt.want, got)
			}
		})
	}
}

// TestPPUCGBPriority は、GBC で背景とスプライトが重なったときの優先を確かめる。
// 背景はタイル 2（色番号 3、赤）、スプライトはタイル 1（色番号 3）を (0, 0) に置き、OBP0=$E4 で黒に出す。
func TestPPUCGBPriority(t *testing.T) {
	t.Parallel()

	black := shades[3]
	tests := []struct {
		name    string
		lcdc    byte
		bgAttr  byte
		objAttr byte
		bgTile  byte // 背景のタイル番号（0 なら色番号 0 のタイル）
		want    color.RGBA
	}{
		{name: "when neither has priority, sprite is on top", lcdc: 0x93, bgTile: 2, want: black},
		{name: "when background attribute has priority, background is on top", lcdc: 0x93, bgAttr: bgAttrPriority, bgTile: 2, want: rgbRed},
		{name: "when sprite attribute has priority, background is on top", lcdc: 0x93, objAttr: objAttrPriority, bgTile: 2, want: rgbRed},
		{name: "when background color is 0, sprite is on top despite priority", lcdc: 0x93, bgAttr: bgAttrPriority, want: black},
		{name: "when LCDC bit 0 is 0, sprite is on top despite priority", lcdc: 0x92, bgAttr: bgAttrPriority, bgTile: 2, want: black},
		{name: "when LCDC bit 1 is 0, sprite is not drawn", lcdc: 0x91, bgTile: 2, want: rgbRed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := newTestCGBPPU(tt.lcdc, func(p *ppu) {
				setSolidTile(p, 0x0010)
				setSolidTile(p, 0x0020)
				p.vram[tileMapLow] = tt.bgTile
				p.vram[vramBankSize+tileMapLow] = tt.bgAttr
				setColor(&p.bgPalette, 0, 3, cgbRed)
				p.obp0 = 0xE4
				setObj(p, 0, 16, 8, 1, tt.objAttr)
			})
			runToVBlank(p)
			if got := p.frame.RGBAAt(0, 0); got != tt.want {
				t.Errorf("wrong color\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestColorPaletteRGBA は、15 ビットの色を 8 ビットずつの色に広げることを確かめる。
func TestColorPaletteRGBA(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		v    uint16
		want color.RGBA
	}{
		{name: "when color is $0000, it is black", v: 0x0000, want: color.RGBA{A: 0xFF}},
		{name: "when color is $7FFF, it is white", v: 0x7FFF, want: rgbWhite},
		{name: "when green is 16, it becomes $84", v: 16 << colorChannelBits, want: color.RGBA{G: 0x84, A: 0xFF}},
		{name: "when bit 15 is set, ignore it", v: 0x8000 | cgbBlue, want: rgbBlue},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var c colorPalette
			setColor(&c, 7, 2, tt.v)
			if got := c.rgba(7, 2); got != tt.want {
				t.Errorf("wrong color\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestBusColorPalette は、カラーパレットのレジスタ（BGPI・BGPD・OBPI・OBPD）の読み書きと自動加算を確かめる。
func TestBusColorPalette(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		model  model // 0 なら白黒の GB
		mode3  bool  // モード 3（データのレジスタを読み書きできない）で書く・読む
		writes []cgbWrite
		read   uint16 // 書いたあと、addr の前に読むレジスタ（0 なら読まない）
		addr   uint16
		want   byte
	}{
		{name: "when BGPI is written, read it back with bit 6 set", model: modelCGB, writes: []cgbWrite{{bgpiAddr, 0x85}}, addr: bgpiAddr, want: 0xC5},
		{name: "when BGPD is written, read it back at the same index", model: modelCGB, writes: []cgbWrite{{bgpiAddr, 0x05}, {bgpdAddr, 0x12}}, addr: bgpdAddr, want: 0x12},
		{name: "when auto increment is on, index goes up after write", model: modelCGB, writes: []cgbWrite{{bgpiAddr, 0x85}, {bgpdAddr, 0x12}}, addr: bgpiAddr, want: 0xC6},
		{name: "when auto increment is off, index stays after write", model: modelCGB, writes: []cgbWrite{{bgpiAddr, 0x05}, {bgpdAddr, 0x12}}, addr: bgpiAddr, want: 0x45},
		{name: "when index is 63, auto increment wraps to 0", model: modelCGB, writes: []cgbWrite{{bgpiAddr, 0xBF}, {bgpdAddr, 0x12}}, addr: bgpiAddr, want: 0xC0},
		{name: "when BGPD is read, index does not go up", model: modelCGB, writes: []cgbWrite{{bgpiAddr, 0x85}}, read: bgpdAddr, addr: bgpiAddr, want: 0xC5},
		{name: "when power is on, background palette is white", model: modelCGB, writes: []cgbWrite{{bgpiAddr, 0x01}}, addr: bgpdAddr, want: 0x7F},
		{name: "when OBPD is written, read it back", model: modelCGB, writes: []cgbWrite{{obpiAddr, 0x3F}, {obpdAddr, 0x34}}, addr: obpdAddr, want: 0x34},
		{name: "when OBPD is written with auto increment, OBPI goes up", model: modelCGB, writes: []cgbWrite{{obpiAddr, 0x80}, {obpdAddr, 0x34}}, addr: obpiAddr, want: 0xC1},
		{name: "when BGPD is read in mode 3, read $FF", model: modelCGB, mode3: true, writes: []cgbWrite{{bgpiAddr, 0x00}}, addr: bgpdAddr, want: 0xFF},
		{name: "when BGPD is written in mode 3, index still goes up", model: modelCGB, mode3: true, writes: []cgbWrite{{bgpiAddr, 0x80}, {bgpdAddr, 0x00}}, addr: bgpiAddr, want: 0xC1},
		{name: "when OBPD is read in mode 3, read $FF", model: modelCGB, mode3: true, writes: []cgbWrite{{obpiAddr, 0x00}}, addr: obpdAddr, want: 0xFF},
		{name: "when OBPD is written in mode 3, index still goes up", model: modelCGB, mode3: true, writes: []cgbWrite{{obpiAddr, 0x80}, {obpdAddr, 0x00}}, addr: obpiAddr, want: 0xC1},
		{name: "when power is on, sprite palette is $00", model: modelCGB, writes: []cgbWrite{{obpiAddr, 0x01}}, addr: obpdAddr, want: 0x00},
		{name: "when DMG reads BGPI, read open bus", writes: []cgbWrite{{bgpiAddr, 0x00}}, addr: bgpiAddr, want: 0xFF},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, tt.model)
			if tt.mode3 {
				b.ppu.mode = modeDraw
			}
			for _, w := range tt.writes {
				b.write(w.addr, w.v)
			}
			if tt.read != 0 {
				b.read(tt.read)
			}
			if got := b.read(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
		})
	}
}

// TestPPUCGBBlockedPaletteWrite は、モード 3 でデータのレジスタに書いても色が変わらないことを確かめる。
func TestPPUCGBBlockedPaletteWrite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		indexAddr uint16
		dataAddr  uint16
		palette   func(p *ppu) *colorPalette
		want      byte // 書く前の値
	}{
		{name: "when BGPD is written in mode 3, keep background color", indexAddr: bgpiAddr, dataAddr: bgpdAddr, palette: func(p *ppu) *colorPalette { return &p.bgPalette }, want: 0xFF},
		{name: "when OBPD is written in mode 3, keep sprite color", indexAddr: obpiAddr, dataAddr: obpdAddr, palette: func(p *ppu) *colorPalette { return &p.objPalette }, want: 0x00},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, modelCGB)
			b.ppu.mode = modeDraw
			b.write(tt.indexAddr, 0x00)
			b.write(tt.dataAddr, 0x5A)
			if got := tt.palette(b.ppu).ram[0]; got != tt.want {
				t.Errorf("wrong palette byte\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
		})
	}
}
