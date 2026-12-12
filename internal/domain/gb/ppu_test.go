package gb

import (
	"image/color"
	"testing"
)

// newTestPPU は、LCD を切って setup を呼び（nil なら呼ばない）、lcdc で入れ直してライン 0 の初めから動く PPU を作る
// （最初のフレームも画面に出す）。
func newTestPPU(lcdc byte, setup func(p *ppu)) (*ppu, *interrupts) {
	intr := &interrupts{}
	p := newPPU(intr)
	p.writeLCDC(0)
	if setup != nil {
		setup(p)
	}
	p.writeLCDC(lcdc)
	p.hideFrame = false
	return p, intr
}

// runToVBlank は VBlank に入るまで（1 フレーム描き終えるまで）進める。
func runToVBlank(p *ppu) {
	for !p.frameReady {
		p.tick()
	}
	p.frameReady = false
}

// setSolidTile は VRAM の中の位置 addr から 1 枚のタイル（16 バイト）を色番号 3 で埋める。
func setSolidTile(p *ppu, addr int) {
	for i := range 16 {
		p.vram[addr+i] = 0xFF
	}
}

func TestPPUBackground(t *testing.T) {
	t.Parallel()

	black := shades[3]
	white := shades[0]
	tests := []struct {
		name  string
		lcdc  byte
		setup func(p *ppu)
		x, y  int
		want  color.RGBA
	}{
		{
			name: "when $8000 addressing is used, tile 1 is at $8010",
			lcdc: 0x91, setup: func(p *ppu) { setSolidTile(p, 0x0010); p.vram[tileMapLow] = 1 },
			x: 0, y: 0, want: black,
		},
		{
			name: "when next map entry is tile 0, next 8 pixels are color 0",
			lcdc: 0x91, setup: func(p *ppu) { setSolidTile(p, 0x0010); p.vram[tileMapLow] = 1 },
			x: 8, y: 0, want: white,
		},
		{
			name: "when $8800 addressing is used, tile 1 is at $9010",
			lcdc: 0x81, setup: func(p *ppu) { setSolidTile(p, 0x1010); p.vram[tileMapLow] = 1 },
			x: 0, y: 0, want: black,
		},
		{
			name: "when $8800 addressing is used, tile $80 is at $8800",
			lcdc: 0x81, setup: func(p *ppu) { setSolidTile(p, 0x0800); p.vram[tileMapLow] = 0x80 },
			x: 0, y: 0, want: black,
		},
		{
			name: "when LCDC bit 3 is 1, background uses map at $9C00",
			lcdc: 0x99, setup: func(p *ppu) { setSolidTile(p, 0x0010); p.vram[tileMapHigh] = 1 },
			x: 0, y: 0, want: black,
		},
		{
			name: "when SCX is 4, tile at map start shows 4 pixels",
			lcdc: 0x91, setup: func(p *ppu) { setSolidTile(p, 0x0010); p.vram[tileMapLow] = 1; p.scx = 4 },
			x: 3, y: 0, want: black,
		},
		{
			name: "when SCX is 4, fifth pixel comes from next tile",
			lcdc: 0x91, setup: func(p *ppu) { setSolidTile(p, 0x0010); p.vram[tileMapLow] = 1; p.scx = 4 },
			x: 4, y: 0, want: white,
		},
		{
			name: "when SCX is 252, map wraps and tile at map start shows from x 4",
			lcdc: 0x91, setup: func(p *ppu) { setSolidTile(p, 0x0010); p.vram[tileMapLow] = 1; p.scx = 252 },
			x: 4, y: 0, want: black,
		},
		{
			name: "when SCY is 8, line 0 shows second map row",
			lcdc: 0x91, setup: func(p *ppu) { setSolidTile(p, 0x0010); p.vram[tileMapLow+32] = 1; p.scy = 8 },
			x: 0, y: 0, want: black,
		},
		{
			name: "when tile row pattern is $3C $7E, colors are 0 2 3 3 3 3 2 0",
			lcdc: 0x91, setup: func(p *ppu) { p.vram[0x0010], p.vram[0x0011] = 0x3C, 0x7E; p.vram[tileMapLow] = 1 },
			x: 1, y: 0, want: shades[2],
		},
		{
			name: "when BGP maps color 3 to shade 0, pixel is white",
			lcdc: 0x91, setup: func(p *ppu) { setSolidTile(p, 0x0010); p.vram[tileMapLow] = 1; p.bgp = 0x3F },
			x: 0, y: 0, want: white,
		},
		{
			name: "when LCDC bit 0 is 0, background is white",
			lcdc: 0x90, setup: func(p *ppu) { setSolidTile(p, 0x0010); p.vram[tileMapLow] = 1 },
			x: 0, y: 0, want: white,
		},
		{
			name: "when window starts at WX 87, pixel 80 comes from window map",
			lcdc: 0xF1, setup: func(p *ppu) { setSolidTile(p, 0x0010); p.vram[tileMapHigh] = 1; p.wy, p.wx = 0, 87 },
			x: 80, y: 0, want: black,
		},
		{
			name: "when window starts at WX 87, pixel 79 is still background",
			lcdc: 0xF1, setup: func(p *ppu) { setSolidTile(p, 0x0010); p.vram[tileMapHigh] = 1; p.wy, p.wx = 0, 87 },
			x: 79, y: 0, want: white,
		},
		{
			name: "when WY is 10, line 10 shows first window row",
			lcdc: 0xF1, setup: func(p *ppu) { setSolidTile(p, 0x0010); p.vram[tileMapHigh] = 1; p.wy, p.wx = 10, 7 },
			x: 0, y: 10, want: black,
		},
		{
			name: "when WY is 10, line 9 is background",
			lcdc: 0xF1, setup: func(p *ppu) { setSolidTile(p, 0x0010); p.vram[tileMapHigh] = 1; p.wy, p.wx = 10, 7 },
			x: 0, y: 9, want: white,
		},
		{
			name: "when LCDC bit 5 is 0, window is not drawn",
			lcdc: 0xD1, setup: func(p *ppu) { setSolidTile(p, 0x0010); p.vram[tileMapHigh] = 1; p.wy, p.wx = 0, 7 },
			x: 0, y: 0, want: white,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newTestPPU(tt.lcdc, func(p *ppu) {
				p.bgp = 0xE4
				tt.setup(p)
			})
			runToVBlank(p)
			if got := p.frame.RGBAAt(tt.x, tt.y); got != tt.want {
				t.Errorf("wrong color; x: %d, y: %d\nwant:%#v\ngot :%#v", tt.x, tt.y, tt.want, got)
			}
		})
	}
}

// TestPPUDrawLength は、モード 3 の長さ（ドット）を確かめる（docs/spec/gb/ppu.md の「フレームのタイミング」）。
func TestPPUDrawLength(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		lcdc  byte
		scx   byte
		wx    byte
		wantN int
	}{
		{name: "when SCX is 0 and no window, mode 3 is 172 dots", lcdc: 0x91, wantN: 172},
		{name: "when SCX is 3, mode 3 is 3 dots longer", lcdc: 0x91, scx: 3, wantN: 175},
		{name: "when SCX is 7, mode 3 is 7 dots longer", lcdc: 0x91, scx: 7, wantN: 179},
		{name: "when window starts in line, mode 3 is 6 dots longer", lcdc: 0xB1, wx: 87, wantN: 178},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newTestPPU(tt.lcdc, func(p *ppu) { p.scx, p.wx = tt.scx, tt.wx })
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

// TestPPUStatus は、LY・STAT のモードと、VBlank・STAT の割り込みを確かめる。
func TestPPUStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		stat     byte
		lyc      byte
		line     int
		dot      int // line の dot まで進めたところで見る
		wantLY   byte
		wantMode byte
		wantIF   byte
	}{
		{name: "when line 10 starts, mode is 2", line: 10, dot: 0, wantLY: 10, wantMode: modeOAM},
		{name: "when dot 80 passes, mode is 3", line: 10, dot: 81, wantLY: 10, wantMode: modeDraw},
		{name: "when mode 3 ends, mode is 0", line: 10, dot: 300, wantLY: 10, wantMode: modeHBlank},
		{name: "when line 144 starts, mode is 1 and VBlank is requested", line: 144, dot: 0, wantLY: 144, wantMode: modeVBlank, wantIF: intVBlank},
		{name: "when line 153 starts, LY is 153", line: 153, dot: 1, wantLY: 153, wantMode: modeVBlank, wantIF: intVBlank},
		{name: "when few dots of line 153 pass, LY is 0", line: 153, dot: 4, wantLY: 0, wantMode: modeVBlank, wantIF: intVBlank},
		{name: "when LY becomes LYC with LYC selected, STAT interrupt is requested", stat: statLYC, lyc: 5, line: 5, dot: 0, wantLY: 5, wantMode: modeOAM, wantIF: intSTAT},
		{name: "when mode 0 starts with mode 0 selected, STAT interrupt is requested", stat: statMode0, line: 0, dot: 300, wantLY: 0, wantMode: modeHBlank, wantIF: intSTAT},
		{name: "when nothing is selected, STAT interrupt is not requested", lyc: 5, line: 5, dot: 300, wantLY: 5, wantMode: modeHBlank},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, intr := newTestPPU(0x91, nil)
			p.write(statAddr, tt.stat)
			p.write(lycAddr, tt.lyc)
			intr.flag = 0
			for p.line != tt.line || p.dot != tt.dot {
				p.tick()
			}
			if got := p.read(lyAddr); got != tt.wantLY {
				t.Errorf("wrong LY\nwant:%d\ngot :%d", tt.wantLY, got)
			}
			if got := p.read(statAddr) & 3; got != tt.wantMode {
				t.Errorf("wrong mode\nwant:%d\ngot :%d", tt.wantMode, got)
			}
			if intr.flag != tt.wantIF {
				t.Errorf("wrong IF\nwant:%#02x\ngot :%#02x", tt.wantIF, intr.flag)
			}
		})
	}
}

// TestPPULCDOff は、LCD を切ると LY = 0・モード 0 になり、CPU が VRAM・OAM をいつでも使えることを確かめる。
func TestPPULCDOff(t *testing.T) {
	t.Parallel()

	p, _ := newTestPPU(0x91, nil)
	for p.mode != modeDraw {
		p.tick()
	}
	if p.cpuCanAccessVRAM() || p.cpuCanAccessOAM() {
		t.Error("wrong access in mode 3, want VRAM and OAM blocked")
	}
	p.write(lcdcAddr, 0x11)
	if got := p.read(lyAddr); got != 0 {
		t.Errorf("wrong LY after LCD off\nwant:0\ngot :%d", got)
	}
	if got := p.read(statAddr) & 3; got != modeHBlank {
		t.Errorf("wrong mode after LCD off\nwant:0\ngot :%d", got)
	}
	if !p.cpuCanAccessVRAM() || !p.cpuCanAccessOAM() {
		t.Error("wrong access after LCD off, want VRAM and OAM usable")
	}
}
