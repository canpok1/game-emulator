package nes

import (
	"fmt"
	"image/color"
	"testing"
)

// fakePPUBus は配列だけの PPU のアドレス空間。NMI の線の状態を残す。
type fakePPUBus struct {
	vram     [0x4000]byte
	nmi      bool
	nmiRises int // NMI の線が偽から真になった回数
}

func (b *fakePPUBus) readPPU(addr uint16) byte        { return b.vram[addr&0x3FFF] }
func (b *fakePPUBus) writePPU(addr uint16, data byte) { b.vram[addr&0x3FFF] = data }
func (b *fakePPUBus) paletteRAM() *[0x20]byte         { return (*[0x20]byte)(b.vram[paletteBase:]) }

func (b *fakePPUBus) sendNMI(active bool) {
	if active && !b.nmi {
		b.nmiRises++
	}
	b.nmi = active
}

// newTestPPU は、電源投入直後に書き込みを無視する期間を過ぎた PPU を作る。
func newTestPPU(t *testing.T) (*ppu, *fakePPUBus) {
	t.Helper()
	b := &fakePPUBus{}
	p := newPPU(b)
	p.ignoreWrites = false
	return p, b
}

// checkEqual は want と got が違えば what の名前で報告する。
func checkEqual[T comparable](t *testing.T, what string, want, got T) {
	t.Helper()
	if want != got {
		t.Errorf("wrong %s\nwant:%#v\ngot :%#v", what, want, got)
	}
}

func TestPPUReadRegister(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(p *ppu, b *fakePPUBus)
		addr  uint16
		reads int // 読む回数。最後に読んだ値を want と比べる
		want  byte
		check func(t *testing.T, p *ppu, b *fakePPUBus)
	}{
		{
			name: "when PPUSTATUS is read, return flags with low 5 bits of I/O latch and clear VBlank and w",
			setup: func(p *ppu, _ *fakePPUBus) {
				p.status = ppuStatus{vblank: true, spriteZeroHit: true}
				p.ioLatch = 0xFF
				p.scroll.w = 1
			},
			addr: 0x2002, reads: 1, want: 0xDF,
			check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
				t.Helper()
				checkEqual(t, "status", ppuStatus{spriteZeroHit: true}, p.status)
				checkEqual(t, "w", byte(0), p.scroll.w)
			},
		},
		{
			name: "when PPUSTATUS is read during VBlank with NMI enabled, lower NMI line",
			setup: func(p *ppu, _ *fakePPUBus) {
				p.status.vblank = true
				p.writeRegister(0x2000, 0x80)
			},
			addr: 0x2002, reads: 1, want: 0x80,
			check: func(t *testing.T, _ *ppu, b *fakePPUBus) {
				t.Helper()
				checkEqual(t, "NMI line", false, b.nmi)
				checkEqual(t, "NMI count", 1, b.nmiRises)
			},
		},
		{
			name: "when mirror of PPUSTATUS is read, read PPUSTATUS",
			setup: func(p *ppu, _ *fakePPUBus) {
				p.status = ppuStatus{spriteOverflow: true}
			},
			addr: 0x3FFA, reads: 1, want: 0x20,
		},
		{
			name: "when OAMDATA is read, return OAM at OAMADDR and do not increment OAMADDR",
			setup: func(p *ppu, _ *fakePPUBus) {
				p.oamAddr = 0x10
				p.oam[0x10] = 0x77
			},
			addr: 0x2004, reads: 2, want: 0x77,
			check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
				t.Helper()
				checkEqual(t, "OAMADDR", byte(0x10), p.oamAddr)
			},
		},
		{
			name: "when write-only register is read, return I/O latch",
			setup: func(p *ppu, _ *fakePPUBus) {
				p.ioLatch = 0x3C
			},
			addr: 0x2000, reads: 1, want: 0x3C,
		},
		{
			name: "when PPUDATA is read first, return read buffer and fill buffer",
			setup: func(p *ppu, b *fakePPUBus) {
				p.readBuffer = 0x11
				p.scroll.v = 0x2000
				b.vram[0x2000] = 0x22
			},
			addr: 0x2007, reads: 1, want: 0x11,
			check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
				t.Helper()
				checkEqual(t, "read buffer", byte(0x22), p.readBuffer)
				checkEqual(t, "v", uint16(0x2001), p.scroll.v)
			},
		},
		{
			name: "when PPUDATA is read twice, return value at previous address",
			setup: func(p *ppu, b *fakePPUBus) {
				p.scroll.v = 0x2000
				b.vram[0x2000] = 0x22
				b.vram[0x2001] = 0x33
			},
			addr: 0x2007, reads: 2, want: 0x22,
		},
		{
			name: "when PPUDATA is read with increment 32, add 32 to v",
			setup: func(p *ppu, _ *fakePPUBus) {
				p.ctrl = 0x04
				p.scroll.v = 0x2000
			},
			addr: 0x2007, reads: 1, want: 0,
			check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
				t.Helper()
				checkEqual(t, "v", uint16(0x2020), p.scroll.v)
			},
		},
		{
			name: "when palette is read, return it at once with high 2 bits of I/O latch and fill buffer with nametable below",
			setup: func(p *ppu, b *fakePPUBus) {
				p.ioLatch = 0xC0
				p.scroll.v = 0x3F01
				b.vram[0x3F01] = 0x2A
				b.vram[0x2F01] = 0x99
			},
			addr: 0x2007, reads: 1, want: 0xEA,
			check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
				t.Helper()
				checkEqual(t, "read buffer", byte(0x99), p.readBuffer)
				checkEqual(t, "v", uint16(0x3F02), p.scroll.v)
			},
		},
		{
			// グレースケールのときは、色と同じく下位 4 ビットを 0 にして返す（パレット RAM の値は変えない）
			name: "when palette is read with grayscale, clear low 4 bits",
			setup: func(p *ppu, b *fakePPUBus) {
				p.mask = 0x01
				p.scroll.v = 0x3F01
				b.vram[0x3F01] = 0x2A
			},
			addr: 0x2007, reads: 1, want: 0x20,
			check: func(t *testing.T, _ *ppu, b *fakePPUBus) {
				t.Helper()
				checkEqual(t, "palette RAM", byte(0x2A), b.vram[0x3F01])
			},
		},
		{
			name: "when palette is read with increment 32, add 32 to v",
			setup: func(p *ppu, _ *fakePPUBus) {
				p.ctrl = 0x04
				p.scroll.v = 0x3F01
			},
			addr: 0x2007, reads: 1, want: 0,
			check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
				t.Helper()
				checkEqual(t, "v", uint16(0x3F21), p.scroll.v)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, b := newTestPPU(t)
			tt.setup(p, b)
			var got byte
			for range tt.reads {
				got = p.readRegister(tt.addr)
				// PPUDATA は数ドットあとにバッファへ読み、v を進める
				p.run(ppuDataAccessDots)
			}
			checkEqual(t, "value", tt.want, got)
			if tt.check != nil {
				tt.check(t, p, b)
			}
		})
	}
}

func TestPPUWriteRegister(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		setup  func(p *ppu, b *fakePPUBus)
		writes [][2]uint16 // アドレスと値
		check  func(t *testing.T, p *ppu, b *fakePPUBus)
	}{
		{
			name:   "when PPUCTRL is written, set nametable bits of t and I/O latch",
			setup:  func(p *ppu, _ *fakePPUBus) { p.scroll.t = 0x7FFF },
			writes: [][2]uint16{{0x2000, 0x02}},
			check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
				t.Helper()
				checkEqual(t, "PPUCTRL", ppuCtrl(0x02), p.ctrl)
				checkEqual(t, "t", uint16(0x7BFF), p.scroll.t)
				checkEqual(t, "I/O latch", byte(0x02), p.ioLatch)
			},
		},
		{
			name:   "when NMI is enabled during VBlank, send NMI at once",
			setup:  func(p *ppu, _ *fakePPUBus) { p.status.vblank = true },
			writes: [][2]uint16{{0x2000, 0x80}},
			check: func(t *testing.T, _ *ppu, b *fakePPUBus) {
				t.Helper()
				checkEqual(t, "NMI count", 1, b.nmiRises)
			},
		},
		{
			name:   "when NMI is enabled outside VBlank, do not send NMI",
			setup:  func(*ppu, *fakePPUBus) {},
			writes: [][2]uint16{{0x2000, 0x80}},
			check: func(t *testing.T, _ *ppu, b *fakePPUBus) {
				t.Helper()
				checkEqual(t, "NMI count", 0, b.nmiRises)
			},
		},
		{
			name:   "when PPUSTATUS is written, change only I/O latch",
			setup:  func(*ppu, *fakePPUBus) {},
			writes: [][2]uint16{{0x2002, 0xE0}},
			check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
				t.Helper()
				checkEqual(t, "status", ppuStatus{}, p.status)
				checkEqual(t, "I/O latch", byte(0xE0), p.ioLatch)
			},
		},
		{
			name:   "when OAMDATA is written, write OAM at OAMADDR and increment OAMADDR",
			setup:  func(*ppu, *fakePPUBus) {},
			writes: [][2]uint16{{0x2003, 0xFE}, {0x2004, 0x11}, {0x2004, 0xFF}, {0x2004, 0x33}},
			check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
				t.Helper()
				// $FE は属性のバイトなので bit 2〜4 が落ちる。$FF の次は $00 に戻る
				checkEqual(t, "OAM[$FE]", byte(0x01), p.oam[0xFE])
				checkEqual(t, "OAM[$FF]", byte(0xFF), p.oam[0xFF])
				checkEqual(t, "OAM[$00]", byte(0x33), p.oam[0x00])
				checkEqual(t, "OAMADDR", byte(0x01), p.oamAddr)
			},
		},
		{
			name:   "when attribute byte is written to OAM, clear bits 2 to 4",
			setup:  func(*ppu, *fakePPUBus) {},
			writes: [][2]uint16{{0x2003, 0x02}, {0x2004, 0xFF}},
			check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
				t.Helper()
				checkEqual(t, "OAM[$02]", byte(0xE3), p.oam[0x02])
			},
		},
		{
			name:   "when PPUADDR is written twice and PPUDATA is written, write to the address and increment v",
			setup:  func(*ppu, *fakePPUBus) {},
			writes: [][2]uint16{{0x2006, 0xE3}, {0x2006, 0x45}, {0x2007, 0x66}},
			check: func(t *testing.T, p *ppu, b *fakePPUBus) {
				t.Helper()
				// 上位は下位 6 ビットだけ使う（$E3 → $23）
				checkEqual(t, "VRAM[$2345]", byte(0x66), b.vram[0x2345])
				checkEqual(t, "v", uint16(0x2346), p.scroll.v)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, b := newTestPPU(t)
			tt.setup(p, b)
			for _, w := range tt.writes {
				p.writeRegister(w[0], byte(w[1]))
				// PPUDATA と $2006 の 2 回目は数ドットあとに効く
				p.run(ppuDataAccessDots)
			}
			tt.check(t, p, b)
		})
	}
}

func TestPPUScrollWrite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		initial ppuScroll
		write   func(s *ppuScroll)
		want    ppuScroll
	}{
		{
			name:    "when PPUSCROLL is written first, set coarse X and fine X",
			initial: ppuScroll{t: 0x7FFF},
			write:   func(s *ppuScroll) { s.writeScroll(0x7D) },
			want:    ppuScroll{t: 0x7FEF, x: 0x05, w: 1},
		},
		{
			name:    "when PPUSCROLL is written second, set coarse Y and fine Y",
			initial: ppuScroll{t: 0x0000, w: 1},
			write:   func(s *ppuScroll) { s.writeScroll(0x5E) },
			want:    ppuScroll{t: 0x6160, w: 0},
		},
		{
			name:    "when PPUADDR is written first, set bits 8 to 13 and clear bit 14",
			initial: ppuScroll{t: 0x7FFF},
			write:   func(s *ppuScroll) { s.writeAddr(0xFF) },
			want:    ppuScroll{t: 0x3FFF, w: 1},
		},
		{
			name:    "when PPUADDR is written second, set low byte and copy t to v",
			initial: ppuScroll{t: 0x2100, w: 1},
			write:   func(s *ppuScroll) { s.writeAddr(0x42) },
			want:    ppuScroll{t: 0x2142, v: 0x2142, w: 0},
		},
		{
			name:    "when PPUSCROLL then PPUADDR are written, share w",
			initial: ppuScroll{},
			write: func(s *ppuScroll) {
				s.writeScroll(0x00)
				s.writeAddr(0x42)
			},
			want: ppuScroll{t: 0x0042, v: 0x0042, w: 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := tt.initial
			tt.write(&s)
			checkEqual(t, "registers", tt.want, s)
		})
	}
}

func TestPPUScrollIncrement(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		v     uint16
		t     uint16
		apply func(s *ppuScroll)
		wantV uint16
	}{
		{name: "when coarse X is under 31, increment coarse X", v: 0x0005, apply: (*ppuScroll).incrementHorizontal, wantV: 0x0006},
		{name: "when coarse X is 31, wrap and switch horizontal nametable", v: 0x001F, apply: (*ppuScroll).incrementHorizontal, wantV: 0x0400},
		{name: "when fine Y is under 7, increment fine Y", v: 0x1000, apply: (*ppuScroll).incrementVertical, wantV: 0x2000},
		{name: "when fine Y is 7, clear fine Y and increment coarse Y", v: 0x7020, apply: (*ppuScroll).incrementVertical, wantV: 0x0040},
		{name: "when coarse Y is 29, wrap and switch vertical nametable", v: 0x73A0, apply: (*ppuScroll).incrementVertical, wantV: 0x0800},
		{name: "when coarse Y is 31, wrap without switching nametable", v: 0x7BE0, apply: (*ppuScroll).incrementVertical, wantV: 0x0800},
		{name: "when copying horizontal, copy coarse X and bit 10 from t", v: 0x7BE0, t: 0x0C1F, apply: (*ppuScroll).copyHorizontal, wantV: 0x7FFF},
		{name: "when copying vertical, copy fine Y, coarse Y and bit 11 from t", v: 0x041F, t: 0x7FFF, apply: (*ppuScroll).copyVertical, wantV: 0x7FFF},
		{name: "when PPUDATA is accessed at $7FFF, wrap v to 15 bits", v: 0x7FFF, apply: func(s *ppuScroll) { s.incrementV(0) }, wantV: 0x0000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := ppuScroll{v: tt.v, t: tt.t}
			tt.apply(&s)
			checkEqual(t, "v", tt.wantV, s.v)
		})
	}
}

func TestPPUScrollAddresses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		v               uint16
		wantTile        uint16
		wantAttribute   uint16
		wantShift       byte
		wantPattern     uint16 // パターンテーブル 1・タイル $AB
		wantVRAMAddress uint16
	}{
		// coarse X 0・coarse Y 0・ネームテーブル 0・fine Y 0
		{name: "when v is top left, point to top left tile", v: 0x0000, wantTile: 0x2000, wantAttribute: 0x23C0, wantShift: 0, wantPattern: 0x1AB0, wantVRAMAddress: 0x0000},
		// coarse X 3（右の区画）・coarse Y 2（下の区画）・ネームテーブル 3・fine Y 5
		{name: "when v points to lower right area, point to its attribute bits", v: 0x5C43, wantTile: 0x2C43, wantAttribute: 0x2FC0, wantShift: 6, wantPattern: 0x1AB5, wantVRAMAddress: 0x1C43},
		// coarse X 31（右の区画）・coarse Y 29（上の区画）
		{name: "when v points to bottom right tile, point to last attribute", v: 0x03BF, wantTile: 0x23BF, wantAttribute: 0x23FF, wantShift: 2, wantPattern: 0x1AB0, wantVRAMAddress: 0x03BF},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := ppuScroll{v: tt.v}
			checkEqual(t, "tile address", tt.wantTile, s.tileAddress())
			checkEqual(t, "attribute address", tt.wantAttribute, s.attributeAddress())
			checkEqual(t, "attribute shift", tt.wantShift, s.attributeShift())
			checkEqual(t, "pattern address", tt.wantPattern, s.patternAddress(1, 0xAB))
			checkEqual(t, "VRAM address", tt.wantVRAMAddress, s.vramAddress())
		})
	}
}

func TestPPUBackgroundPixel(t *testing.T) {
	t.Parallel()

	type pixel struct{ palette, value byte }

	tests := []struct {
		name   string
		shifts int
		fineX  byte
		want   pixel
	}{
		// 1枚目: 下位 $80・上位 $80（左端だけ値 3）、パレット 1。2枚目: 下位 $01（右端だけ値 1）、パレット 2
		{name: "when not shifted and fine X is 0, return left edge of 1st tile", shifts: 0, fineX: 0, want: pixel{1, 3}},
		{name: "when shifted once, return 2nd dot of 1st tile", shifts: 1, fineX: 0, want: pixel{1, 0}},
		{name: "when fine X is 7, return right edge of 1st tile", shifts: 0, fineX: 7, want: pixel{1, 0}},
		{name: "when fine X is 7 and shifted 8 times, return right edge of 2nd tile", shifts: 8, fineX: 7, want: pixel{2, 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var b ppuBackground
			b.nextPatternL, b.nextPatternH, b.nextAttribute = 0x80, 0x80, 1
			b.load()
			for range 8 {
				b.shift()
			}
			b.nextPatternL, b.nextPatternH, b.nextAttribute = 0x01, 0x00, 2
			b.load()
			for range tt.shifts {
				b.shift()
			}

			var got pixel
			got.palette, got.value = b.pixel(tt.fineX)
			checkEqual(t, "pixel", tt.want, got)
		})
	}
}

// runUntil は (scanline, dot) に着くまで 1 ドットずつ進め、進めたドット数を返す。
func runUntil(t *testing.T, p *ppu, scanline, dot uint16) int {
	t.Helper()

	for n := 0; n < 2*ppuDotsPerLine*(ppuPreRenderLine+1); n++ {
		if p.scanline == scanline && p.dot == dot {
			return n
		}
		p.run(1)
	}
	t.Fatalf("PPU did not reach (%v, %v)", scanline, dot)
	return 0
}

func TestPPUStep(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		mask     byte
		scanline uint16
		dot      uint16
		v        uint16
		t        uint16
		wantV    uint16
	}{
		{name: "when rendering on dot 8, increment coarse X", mask: 0x08, scanline: 10, dot: 8, v: 0x0000, wantV: 0x0001},
		{name: "when rendering on dot 256, increment Y and coarse X", mask: 0x08, scanline: 10, dot: 256, v: 0x0000, wantV: 0x1001},
		{name: "when rendering on dot 257, copy horizontal bits from t", mask: 0x08, scanline: 10, dot: 257, v: 0x1000, t: 0x0C1F, wantV: 0x141F},
		{name: "when rendering on dot 280 of pre-render line, copy vertical bits from t", mask: 0x08, scanline: ppuPreRenderLine, dot: 280, v: 0x0000, t: 0x7FFF, wantV: 0x7BE0},
		{name: "when rendering on dot 304 of pre-render line, copy vertical bits from t", mask: 0x08, scanline: ppuPreRenderLine, dot: 304, v: 0x0000, t: 0x7FFF, wantV: 0x7BE0},
		{name: "when rendering on dot 305 of pre-render line, do not copy vertical bits", mask: 0x08, scanline: ppuPreRenderLine, dot: 305, v: 0x0000, t: 0x7FFF, wantV: 0x0000},
		{name: "when rendering on dot 280 of visible line, do not copy vertical bits", mask: 0x08, scanline: 10, dot: 280, v: 0x0000, t: 0x7FFF, wantV: 0x0000},
		{name: "when rendering on dot 328, increment coarse X for next line", mask: 0x08, scanline: 10, dot: 328, v: 0x0000, wantV: 0x0001},
		{name: "when only sprites are enabled on dot 256, increment Y and coarse X", mask: 0x10, scanline: 10, dot: 256, v: 0x0000, wantV: 0x1001},
		{name: "when rendering on VBlank line, do not change v", mask: 0x08, scanline: ppuVBlankLine, dot: 256, v: 0x0000, wantV: 0x0000},
		{name: "when rendering is disabled on dot 256, do not change v", mask: 0x00, scanline: 10, dot: 256, v: 0x0000, wantV: 0x0000},
		{name: "when rendering is disabled on dot 257, do not copy from t", mask: 0x00, scanline: 10, dot: 257, v: 0x0000, t: 0x0C1F, wantV: 0x0000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newTestPPU(t)
			p.mask = ppuMask(tt.mask)
			p.scanline, p.dot = tt.scanline, tt.dot
			p.scroll.v, p.scroll.t = tt.v, tt.t
			p.run(1)
			checkEqual(t, "v", tt.wantV, p.scroll.v)
		})
	}
}

func TestPPUFrameTiming(t *testing.T) {
	t.Parallel()

	const frameDots = ppuDotsPerLine * (ppuPreRenderLine + 1)

	tests := []struct {
		name     string
		mask     byte
		oddFrame bool
		frames   int
		want     int // (0, 0) から frames フレーム後の (0, 0) までのドット数
	}{
		{name: "when rendering is disabled on odd frame, do not skip dot", mask: 0x00, oddFrame: true, frames: 1, want: frameDots},
		{name: "when rendering is enabled on even frame, do not skip dot", mask: 0x08, oddFrame: false, frames: 1, want: frameDots},
		{name: "when rendering is enabled on odd frame, skip last dot of pre-render line", mask: 0x08, oddFrame: true, frames: 1, want: frameDots - 1},
		{name: "when only sprites are enabled on odd frame, skip last dot of pre-render line", mask: 0x10, oddFrame: true, frames: 1, want: frameDots - 1},
		{name: "when rendering is enabled for 2 frames, skip a dot only in odd frame", mask: 0x08, oddFrame: false, frames: 2, want: 2*frameDots - 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newTestPPU(t)
			p.mask = ppuMask(tt.mask)
			p.oddFrame = tt.oddFrame
			got := 0
			for range tt.frames {
				p.run(1)
				got += 1 + runUntil(t, p, 0, 0)
			}
			checkEqual(t, "dots", tt.want, got)
		})
	}
}

func TestPPUVBlank(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		ctrl         byte
		wantNMIRises int
	}{
		{name: "when NMI is enabled, set VBlank and send NMI on dot 1 of line 241", ctrl: 0x80, wantNMIRises: 1},
		{name: "when NMI is disabled, set VBlank without NMI on dot 1 of line 241", ctrl: 0x00, wantNMIRises: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, b := newTestPPU(t)
			p.ctrl = ppuCtrl(tt.ctrl)
			p.status = ppuStatus{spriteZeroHit: true, spriteOverflow: true}

			// 241 の dot 1 を処理する前は VBlank が立っていない
			runUntil(t, p, ppuVBlankLine, 1)
			checkEqual(t, "VBlank before dot 1", false, p.status.vblank)
			p.run(1)
			checkEqual(t, "VBlank after dot 1", true, p.status.vblank)
			checkEqual(t, "NMI count", tt.wantNMIRises, b.nmiRises)

			// プリレンダーラインの dot 1 で全フラグが下り、NMI の線も下りる
			runUntil(t, p, ppuPreRenderLine, 2)
			checkEqual(t, "status on pre-render line", ppuStatus{}, p.status)
			checkEqual(t, "NMI line on pre-render line", false, b.nmi)
		})
	}
}

func TestPPURunReturnsFrameOnce(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mask byte
	}{
		{name: "when rendering is disabled, return true once per frame", mask: 0x00},
		{name: "when rendering is enabled, return true once per frame", mask: 0x08},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newTestPPU(t)
			p.mask = ppuMask(tt.mask)
			frames := 0
			// 3 フレームぶん（描画が有効なら 1 ドット短くなる）を、フレームの区切りとずれた長さで進める
			for done := 0; done < 3*ppuDotsPerLine*(ppuPreRenderLine+1)-1; done += 1000 {
				if p.run(1000) {
					frames++
				}
			}
			checkEqual(t, "frames", 3, frames)
		})
	}
}

// setupBackground は全面をタイル 1（左上 4×4 ドットが値 1、それ以外が値 2）で埋め、
// 左上の 16×16 ドットをパレット 1 にした BG を用意する。
func setupBackground(b *fakePPUBus) {
	for i := range 0x3C0 {
		b.vram[0x2000+i] = 0x01
	}
	b.vram[0x23C0] = 0x01 // 左上の区画だけパレット 1
	for row := range 8 {
		// 下位プレーン: 上 4 行の左 4 ドットが 1。上位プレーン: 上 4 行は右 4 ドット、下 4 行は全部が 1
		if row < 4 {
			b.vram[0x0010+row] = 0xF0
			b.vram[0x0018+row] = 0x0F
		} else {
			b.vram[0x0018+row] = 0xFF
		}
	}
	b.vram[0x3F00] = 0x0F // 背景色
	b.vram[0x3F01] = 0x21 // パレット 0・値 1
	b.vram[0x3F02] = 0x2A // パレット 0・値 2
	b.vram[0x3F05] = 0x16 // パレット 1・値 1
	b.vram[0x3F06] = 0x30 // パレット 1・値 2
}

func colorOf(c byte) color.RGBA {
	rgb := systemColors[c]
	return color.RGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 0xFF}
}

func TestPPURenderBackground(t *testing.T) {
	t.Parallel()

	type point struct {
		x, y int
		want byte // パレットに書いた値
	}

	tests := []struct {
		name   string
		mask   byte
		t      uint16 // 一時 VRAM アドレス（スクロール）
		fineX  byte
		points []point
	}{
		{
			name:   "when BG is enabled with left edge, draw tiles with attribute palettes",
			mask:   0x0A,
			points: []point{{0, 0, 0x16}, {3, 3, 0x16}, {4, 0, 0x30}, {0, 4, 0x30}, {15, 15, 0x30}, {16, 0, 0x21}, {20, 0, 0x2A}, {255, 239, 0x2A}},
		},
		{
			name:   "when left edge of BG is hidden, draw backdrop in left 8 dots",
			mask:   0x08,
			points: []point{{0, 0, 0x0F}, {7, 7, 0x0F}, {8, 0, 0x16}, {12, 0, 0x30}},
		},
		{
			name:   "when fine X is 2, shift BG left by 2 dots",
			mask:   0x0A,
			fineX:  2,
			points: []point{{0, 0, 0x16}, {1, 0, 0x16}, {2, 0, 0x30}, {6, 0, 0x16}},
		},
		{
			name:   "when coarse X is 2, start from 3rd tile and continue to next nametable",
			mask:   0x0A,
			t:      0x0002,
			points: []point{{0, 0, 0x21}, {4, 0, 0x2A}, {239, 0, 0x2A}, {240, 0, 0x0F}}, // x = 240 からは何も書いていない右のネームテーブル
		},
		{
			name:   "when fine Y is 4, start from 5th row of tiles",
			mask:   0x0A,
			t:      0x4000,
			points: []point{{0, 0, 0x30}, {4, 0, 0x30}, {0, 4, 0x16}},
		},
		{
			name:   "when only sprites are enabled, draw backdrop",
			mask:   0x14,
			points: []point{{0, 0, 0x0F}, {128, 120, 0x0F}},
		},
		{
			name:   "when only left edge of BG is enabled, draw backdrop",
			mask:   0x02,
			points: []point{{0, 0, 0x0F}, {128, 120, 0x0F}},
		},
		{
			name:   "when rendering is disabled, draw backdrop",
			mask:   0x00,
			points: []point{{0, 0, 0x0F}, {128, 120, 0x0F}, {255, 239, 0x0F}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, b := newTestPPU(t)
			setupBackground(b)
			p.mask = ppuMask(tt.mask)
			p.scroll.t = tt.t
			p.scroll.x = tt.fineX
			// プリレンダーラインから始めて、v へのコピーと最初の 2 タイルの読み込みをさせる
			p.scanline = ppuPreRenderLine
			runUntil(t, p, ppuPostRenderLine, 0)

			for _, pt := range tt.points {
				checkEqual(t, fmt.Sprintf("color at (%d, %d)", pt.x, pt.y), colorOf(pt.want), p.frame.RGBAAt(pt.x, pt.y))
			}
		})
	}
}

func TestPPUPowerOnWrites(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(p *ppu)
		addr  uint16
		check func(t *testing.T, p *ppu, b *fakePPUBus)
	}{
		{name: "when PPUCTRL is written right after power-on, ignore it", addr: 0x2000, check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
			t.Helper()
			checkEqual(t, "PPUCTRL", ppuCtrl(0), p.ctrl)
		}},
		{name: "when PPUMASK is written right after power-on, ignore it", addr: 0x2001, check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
			t.Helper()
			checkEqual(t, "PPUMASK", ppuMask(0), p.mask)
		}},
		{name: "when PPUSCROLL is written right after power-on, ignore it", addr: 0x2005, check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
			t.Helper()
			checkEqual(t, "t", uint16(0), p.scroll.t)
			checkEqual(t, "w", byte(0), p.scroll.w)
		}},
		{name: "when PPUADDR is written right after power-on, ignore it", addr: 0x2006, check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
			t.Helper()
			checkEqual(t, "t", uint16(0), p.scroll.t)
			checkEqual(t, "w", byte(0), p.scroll.w)
		}},
		{name: "when OAMADDR is written right after power-on, apply it", addr: 0x2003, check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
			t.Helper()
			checkEqual(t, "OAMADDR", byte(0x81), p.oamAddr)
		}},
		{name: "when PPUDATA is written right after power-on, apply it", addr: 0x2007, check: func(t *testing.T, _ *ppu, b *fakePPUBus) {
			t.Helper()
			checkEqual(t, "VRAM[$0000]", byte(0x81), b.vram[0])
		}},
		{
			name: "when pre-render line has started, apply PPUMASK",
			setup: func(p *ppu) {
				p.scanline, p.dot = ppuPreRenderLine, 1
				p.run(1)
			},
			addr: 0x2001,
			check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
				t.Helper()
				checkEqual(t, "PPUMASK", ppuMask(0x81), p.mask)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := &fakePPUBus{}
			p := newPPU(b)
			if tt.setup != nil {
				tt.setup(p)
			}
			p.writeRegister(tt.addr, 0x81)
			// PPUDATA は数ドットあとに書く
			p.run(ppuDataAccessDots)
			tt.check(t, p, b)
		})
	}
}

func TestPPUOAMDuringRendering(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		mask         byte
		scanline     uint16
		dot          uint16
		act          func(p *ppu) byte // 読んだ値（読まないなら 0）
		want         byte
		wantOAMAddr  byte
		wantOAMValue byte // OAM[$10]
	}{
		// 描画中の可視ラインの $2004 は、最後に進めたドットでスプライトの回路が読んだ値
		{name: "when OAMDATA is read after dots 1-29 of a rendering line, return FF", mask: 0x18, scanline: 10, dot: 1, act: func(p *ppu) byte { p.run(29); return p.readRegister(0x2004) }, want: 0xFF, wantOAMAddr: 0x10, wantOAMValue: 0x55},
		{name: "when OAMDATA is read after dots 1-64 of a rendering line, return FF", mask: 0x18, scanline: 10, dot: 1, act: func(p *ppu) byte { p.run(64); return p.readRegister(0x2004) }, want: 0xFF, wantOAMAddr: 0x10, wantOAMValue: 0x55},
		{name: "when OAMDATA is read on dot 30 of pre-render line, return OAM", mask: 0x18, scanline: ppuPreRenderLine, dot: 30, act: func(p *ppu) byte { return p.readRegister(0x2004) }, want: 0x55, wantOAMAddr: 0x10, wantOAMValue: 0x55},
		{name: "when OAMDATA is read after dot 65 of a rendering line, return OAM read by sprite evaluation", mask: 0x18, scanline: 10, dot: 65, act: func(p *ppu) byte { p.run(1); return p.readRegister(0x2004) }, want: 0x55, wantOAMAddr: 0x10, wantOAMValue: 0x55},
		{name: "when OAMDATA is read after dot 257 of a rendering line, return Y of first sprite in secondary OAM", mask: 0x18, scanline: 10, dot: 257, act: func(p *ppu) byte { p.eval.secondary[0] = 0x31; p.run(1); return p.readRegister(0x2004) }, want: 0x31, wantOAMAddr: 0x00, wantOAMValue: 0x55},
		{name: "when OAMDATA is read after dots 257-259 of a rendering line, return attribute of first sprite", mask: 0x18, scanline: 10, dot: 257, act: func(p *ppu) byte { p.eval.secondary[2] = 0x23; p.run(3); return p.readRegister(0x2004) }, want: 0x23, wantOAMAddr: 0x00, wantOAMValue: 0x55},
		{name: "when OAMDATA is read after dots 257-270 of a rendering line, return X of second sprite", mask: 0x18, scanline: 10, dot: 257, act: func(p *ppu) byte { p.eval.secondary[7] = 0x47; p.run(14); return p.readRegister(0x2004) }, want: 0x47, wantOAMAddr: 0x00, wantOAMValue: 0x55},
		{name: "when OAMDATA is read after dots 257-320 of a rendering line, return X of last sprite", mask: 0x18, scanline: 10, dot: 257, act: func(p *ppu) byte { p.eval.secondary[31] = 0x32; p.run(64); return p.readRegister(0x2004) }, want: 0x32, wantOAMAddr: 0x00, wantOAMValue: 0x55},
		// dot 320 でセカンダリ OAM のアドレスが一周するので、dot 321〜340 と 0 は先頭を読む
		{name: "when OAMDATA is read after dots 257-330 of a rendering line, return first byte of secondary OAM", mask: 0x18, scanline: 10, dot: 257, act: func(p *ppu) byte { p.eval.secondary[0] = 0x5A; p.run(74); return p.readRegister(0x2004) }, want: 0x5A, wantOAMAddr: 0x00, wantOAMValue: 0x55},
		{name: "when OAMDATA is read after dot 0 of a rendering line, return first byte of secondary OAM", mask: 0x18, scanline: 10, dot: 0, act: func(p *ppu) byte { p.eval.secondary[0] = 0x33; p.run(1); return p.readRegister(0x2004) }, want: 0x33, wantOAMAddr: 0x10, wantOAMValue: 0x55},
		{name: "when OAMDATA is read on dot 30 with rendering disabled, return OAM", mask: 0x00, scanline: 10, dot: 30, act: func(p *ppu) byte { return p.readRegister(0x2004) }, want: 0x55, wantOAMAddr: 0x10, wantOAMValue: 0x55},
		{name: "when OAMDATA is written during rendering, keep OAM and bump OAMADDR by 4", mask: 0x18, scanline: 10, dot: 100, act: func(p *ppu) byte { p.writeRegister(0x2004, 0xAA); return 0 }, wantOAMAddr: 0x14, wantOAMValue: 0x55},
		{name: "when OAMDATA is written during rendering with misaligned OAMADDR, bump OAMADDR by 4 and clear low 2 bits", mask: 0x18, scanline: 10, dot: 100, act: func(p *ppu) byte { p.oamAddr = 0x11; p.writeRegister(0x2004, 0xAA); return 0 }, wantOAMAddr: 0x14, wantOAMValue: 0x55},
		{name: "when OAMDATA is written on pre-render line, keep OAM and bump OAMADDR by 4", mask: 0x18, scanline: ppuPreRenderLine, dot: 100, act: func(p *ppu) byte { p.writeRegister(0x2004, 0xAA); return 0 }, wantOAMAddr: 0x14, wantOAMValue: 0x55},
		{name: "when OAMDATA is written in VBlank, write OAM and increment OAMADDR", mask: 0x18, scanline: ppuVBlankLine, dot: 100, act: func(p *ppu) byte { p.writeRegister(0x2004, 0xAA); return 0 }, wantOAMAddr: 0x11, wantOAMValue: 0xAA},
		{name: "when rendering on dot 257, set OAMADDR to 0", mask: 0x08, scanline: 10, dot: 257, act: func(p *ppu) byte { p.run(1); return 0 }, wantOAMAddr: 0x00, wantOAMValue: 0x55},
		{name: "when rendering on dot 257 of pre-render line, set OAMADDR to 0", mask: 0x08, scanline: ppuPreRenderLine, dot: 257, act: func(p *ppu) byte { p.run(1); return 0 }, wantOAMAddr: 0x00, wantOAMValue: 0x55},
		// 読んだ値（0）は Y として掛からないので、次のスプライトへ進む
		{name: "when rendering on dot 256, advance OAMADDR by sprite evaluation instead of resetting it", mask: 0x08, scanline: 10, dot: 256, act: func(p *ppu) byte { p.run(1); return 0 }, wantOAMAddr: 0x14, wantOAMValue: 0x55},
		{name: "when rendering on dot 320 of pre-render line, set OAMADDR to 0", mask: 0x08, scanline: ppuPreRenderLine, dot: 320, act: func(p *ppu) byte { p.run(1); return 0 }, wantOAMAddr: 0x00, wantOAMValue: 0x55},
		{name: "when rendering on dot 321, keep OAMADDR", mask: 0x08, scanline: 10, dot: 321, act: func(p *ppu) byte { p.run(1); return 0 }, wantOAMAddr: 0x10, wantOAMValue: 0x55},
		{name: "when rendering is disabled on dot 257, keep OAMADDR", mask: 0x00, scanline: 10, dot: 257, act: func(p *ppu) byte { p.run(1); return 0 }, wantOAMAddr: 0x10, wantOAMValue: 0x55},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newTestPPU(t)
			p.mask = ppuMask(tt.mask)
			p.scanline, p.dot = tt.scanline, tt.dot
			p.oamAddr = 0x10
			p.oam[0x10] = 0x55
			checkEqual(t, "value", tt.want, tt.act(p))
			checkEqual(t, "OAMADDR", tt.wantOAMAddr, p.oamAddr)
			checkEqual(t, "OAM[$10]", tt.wantOAMValue, p.oam[0x10])
		})
	}
}

func TestPPUBackdropColor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		mask byte
		v    uint16
		want byte // (0, 10) のドットの色（パレットに書く値）
	}{
		{name: "when rendering is disabled and v points to VRAM, show the backdrop color", v: 0x2000, want: 0x0F},
		{name: "when rendering is disabled and v points to a palette, show that color", v: 0x3F05, want: 0x21},
		{name: "when rendering is disabled and v points to a palette mirror, show that color", v: 0x3F25, want: 0x21},
		{name: "when grayscale is set, AND the color with 30", mask: 0x01, v: 0x3F05, want: 0x20},
		{name: "when grayscale is set with rendering enabled, AND the backdrop color with 30", mask: 0x09, v: 0x2000, want: 0x00},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, b := newTestPPU(t)
			b.vram[0x3F00] = 0x0F
			b.vram[0x3F05] = 0x21
			b.vram[0x3F25] = 0x21 // fakePPUBus はパレットをミラーしない
			p.mask = ppuMask(tt.mask)
			p.scanline, p.dot = 10, 1
			p.scroll.v = tt.v
			p.run(1)
			i := p.frame.PixOffset(0, 10)
			got := [3]byte(p.frame.Pix[i : i+3])
			checkEqual(t, "color", systemColors[tt.want], got)
		})
	}
}

func TestPPUVBlankReadRace(t *testing.T) {
	t.Parallel()

	// VBlank フラグが立つ前後のドットで $2002 を読む。readAt は読むときに次に進むドット（241 ラインの dot）
	tests := []struct {
		name         string
		readAt       uint16
		wantRead     byte // 読んだ値の bit 7
		wantVBlank   bool // 読んで 1 ドット進めたあとのフラグ
		wantNMIRises int
	}{
		{name: "when read 2 dots before the flag is set, read 0 and set the flag", readAt: 0, wantRead: 0x00, wantVBlank: true, wantNMIRises: 1},
		{name: "when read just before the flag is set, read 0 and never set the flag in this frame", readAt: 1, wantRead: 0x00, wantVBlank: false, wantNMIRises: 0},
		{name: "when read just after the flag is set, read 1 and clear the flag", readAt: 2, wantRead: 0x80, wantVBlank: false, wantNMIRises: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, b := newTestPPU(t)
			p.ctrl = ppuCtrl(0x80)
			runUntil(t, p, ppuVBlankLine, tt.readAt)
			got := p.readRegister(0x2002) & 0x80
			if tt.readAt < 2 {
				runUntil(t, p, ppuVBlankLine, 2)
			}
			checkEqual(t, "read", tt.wantRead, got)
			checkEqual(t, "VBlank", tt.wantVBlank, p.status.vblank)
			checkEqual(t, "NMI rises", tt.wantNMIRises, b.nmiRises)
			// 次のフレームではまたフラグが立つ
			p.run(1)
			runUntil(t, p, ppuVBlankLine, 2)
			checkEqual(t, "VBlank in next frame", true, p.status.vblank)
		})
	}
}

func TestPPUIOLatchDecay(t *testing.T) {
	t.Parallel()

	// $2000 に $FF を書いてから frames フレーム待ち、途中で refresh を読んで、$2000（書き込み専用）を読む
	tests := []struct {
		name    string
		frames  int
		refresh func(p *ppu)
		want    byte
	}{
		{name: "when frames pass less than decay frames, keep the latch", frames: ioLatchDecayFrames - 1, want: 0xFF},
		{name: "when decay frames pass, the latch decays to 0", frames: ioLatchDecayFrames, want: 0x00},
		{
			// $2002 を読むと上位 3 ビットだけ入れ直す。VBlank のあいだに読むので bit 7 は 1
			name:   "when $2002 is read in the middle, only the upper 3 bits are refreshed",
			frames: ioLatchDecayFrames,
			refresh: func(p *ppu) {
				p.status = ppuStatus{vblank: true, spriteZeroHit: true}
				p.readRegister(0x2002)
			},
			want: 0xC0,
		},
		{
			// パレットを読むと下位 6 ビットだけ入れ直す（上位 2 ビットはオープンバス）
			name:   "when palette is read in the middle, only the lower 6 bits are refreshed",
			frames: ioLatchDecayFrames,
			refresh: func(p *ppu) {
				p.scroll.v = 0x3F01
				p.readRegister(0x2007) // パレット $3F01 は $2A
			},
			want: 0x2A,
		},
		{
			// パレット以外の $2007 は読んだ値（1回前のバッファ）で全ビットを入れ直す
			name:   "when non-palette PPUDATA is read in the middle, all bits are refreshed",
			frames: ioLatchDecayFrames,
			refresh: func(p *ppu) {
				p.readBuffer = 0x5A
				p.scroll.v = 0x2000
				p.readRegister(0x2007)
			},
			want: 0x5A,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, b := newTestPPU(t)
			b.vram[0x3F01] = 0x2A
			p.writeRegister(0x2000, 0xFF)
			p.ctrl = 0 // NMI を出さない
			for f := range tt.frames {
				if f == tt.frames/2 && tt.refresh != nil {
					tt.refresh(p)
				}
				p.run(1)
				runUntil(t, p, ppuPreRenderLine, 2)
			}
			checkEqual(t, "latch", tt.want, p.readRegister(0x2000))
		})
	}
}

func TestPPULatchSpriteFlags(t *testing.T) {
	t.Parallel()

	// 読み出しの始めの値（data）のスプライトのフラグを、読み出しの終わりの値で置き換える。
	// 終わりは実機では約 1.9 ドットあとなので、次のドットで変わるフラグ（スプライト0ヒットが立つ、プリレンダーラインの dot 1 で下りる）も含める
	tests := []struct {
		name      string
		setup     func(p *ppu)
		want      byte
		wantLatch byte
	}{
		{name: "when sprite overflow is set, replace sprite flags with it", setup: func(p *ppu) { p.status = ppuStatus{spriteOverflow: true} }, want: 0xAF, wantLatch: 0x2F},
		{name: "when sprite zero hit is pending, include it", setup: func(p *ppu) { p.spriteZeroHitPending = true }, want: 0xCF, wantLatch: 0x4F},
		{
			name: "when flags are cleared on next dot, return them cleared",
			setup: func(p *ppu) {
				p.status = ppuStatus{spriteZeroHit: true, spriteOverflow: true}
				p.scanline, p.dot = ppuPreRenderLine, 1
			},
			want: 0x8F, wantLatch: 0x0F,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newTestPPU(t)
			p.ioLatch = 0x4F
			tt.setup(p)
			got := p.latchSpriteFlags(0xCF)
			checkEqual(t, "value", tt.want, got)
			checkEqual(t, "I/O latch", tt.wantLatch, p.ioLatch)
		})
	}
}

func TestPPULatchOAMData(t *testing.T) {
	t.Parallel()

	// 描画中の可視ラインでは、読み出しの始めの値（data）を、読み出しの終わりにスプライトの回路が使っている値で置き換える
	tests := []struct {
		name      string
		mask      byte // PPUMASK
		scanline  uint16
		want      byte
		wantLatch byte
	}{
		{name: "when rendering on a visible line, return the sprite circuit value", mask: 0x18, scanline: 128, want: 0x77, wantLatch: 0x77},
		{name: "when only sprites are rendered, return the sprite circuit value", mask: 0x10, scanline: 0, want: 0x77, wantLatch: 0x77},
		{name: "when only background is rendered, return the sprite circuit value", mask: 0x08, scanline: 128, want: 0x77, wantLatch: 0x77},
		{name: "when rendering on the last visible line, return the sprite circuit value", mask: 0x18, scanline: 239, want: 0x77, wantLatch: 0x77},
		{name: "when rendering on line 240, keep the value", mask: 0x18, scanline: 240, want: 0x11, wantLatch: 0x4F},
		{name: "when rendering is disabled, keep the value", mask: 0x00, scanline: 128, want: 0x11, wantLatch: 0x4F},
		{name: "when rendering on the pre-render line, keep the value", mask: 0x18, scanline: ppuPreRenderLine, want: 0x11, wantLatch: 0x4F},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newTestPPU(t)
			p.mask = ppuMask(tt.mask)
			p.ioLatch = 0x4F
			p.scanline = tt.scanline
			p.eval.buffer = 0x77
			got := p.latchOAMData(0x11)
			checkEqual(t, "value", tt.want, got)
			checkEqual(t, "I/O latch", tt.wantLatch, p.ioLatch)
		})
	}
}

func TestPPUSpriteZeroHitDelay(t *testing.T) {
	t.Parallel()

	// スプライト0ヒットのフラグは、重なったドットではまだ立たず、次のドットで立つ。X = 255 では立たない
	tests := []struct {
		name      string
		dot       uint16
		wantAfter bool // 重なったドットの次のドットを進めたあと
	}{
		{name: "when sprite 0 overlaps BG, set flag on next dot", dot: 50, wantAfter: true},
		{name: "when sprite 0 overlaps BG at X 255, do not set flag", dot: 256, wantAfter: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newTestPPU(t)
			p.mask = 0x1E
			p.scanline, p.dot = 10, tt.dot
			// BG とスプライト0の不透明なドットを重ねる
			p.bg.patternL, p.bg.patternH = 0xFFFF, 0xFFFF
			p.sprites.zero = true
			p.sprites.lines[0] = lineSprite{patternL: 0xFF, patternH: 0xFF}
			p.run(1)
			checkEqual(t, "flag on overlapping dot", false, p.status.spriteZeroHit)
			p.run(1)
			checkEqual(t, "flag on next dot", tt.wantAfter, p.status.spriteZeroHit)
		})
	}
}
