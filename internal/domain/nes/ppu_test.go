package nes

import (
	"image/color"
	"testing"
)

// fakePPUBus は配列だけの PPU のアドレス空間と CPU のアドレス空間。NMI の線の状態を残す。
type fakePPUBus struct {
	vram     [0x4000]byte
	cpu      [0x10000]byte
	nmi      bool
	nmiRises int // NMI の線が偽から真になった回数
}

func (b *fakePPUBus) readPPU(addr uint16) byte        { return b.vram[addr&0x3FFF] }
func (b *fakePPUBus) writePPU(addr uint16, data byte) { b.vram[addr&0x3FFF] = data }
func (b *fakePPUBus) read(addr uint16) byte           { return b.cpu[addr] }

func (b *fakePPUBus) sendNMI(active bool) {
	if active && !b.nmi {
		b.nmiRises++
	}
	b.nmi = active
}

func newTestPPU(t *testing.T) (*ppu, *fakePPUBus) {
	t.Helper()
	b := &fakePPUBus{}
	return newPPU(b), b
}

func TestPPUReadRegister(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(p *ppu, b *fakePPUBus)
		addr  uint16
		reads int // 読む回数。最後に読んだ値を want と比べる
		want  byte
		check func(t *testing.T, p *ppu)
	}{
		{
			name: "when PPUSTATUS is read, return flags with low 5 bits of I/O latch and clear VBlank and w",
			setup: func(p *ppu, _ *fakePPUBus) {
				p.status = ppuStatus{vblank: true, spriteZeroHit: true}
				p.ioLatch = 0xFF
				p.scroll.w = 1
			},
			addr: 0x2002, reads: 1, want: 0xDF,
			check: func(t *testing.T, p *ppu) {
				t.Helper()
				if p.status.vblank || p.scroll.w != 0 {
					t.Errorf("VBlank or w is not cleared; vblank=%v w=%v", p.status.vblank, p.scroll.w)
				}
				if !p.status.spriteZeroHit {
					t.Error("sprite 0 hit is cleared")
				}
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
			check: func(t *testing.T, p *ppu) {
				t.Helper()
				if p.oamAddr != 0x10 {
					t.Errorf("OAMADDR changed; got %#02x", p.oamAddr)
				}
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
			name: "when PPUDATA is read first, return read buffer",
			setup: func(p *ppu, b *fakePPUBus) {
				p.readBuffer = 0x11
				p.scroll.v = 0x2000
				b.vram[0x2000] = 0x22
			},
			addr: 0x2007, reads: 1, want: 0x11,
			check: func(t *testing.T, p *ppu) {
				t.Helper()
				if p.readBuffer != 0x22 || p.scroll.v != 0x2001 {
					t.Errorf("wrong buffer or v; buffer=%#02x v=%#04x", p.readBuffer, p.scroll.v)
				}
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
			check: func(t *testing.T, p *ppu) {
				t.Helper()
				if p.scroll.v != 0x2020 {
					t.Errorf("wrong v; got %#04x", p.scroll.v)
				}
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
			check: func(t *testing.T, p *ppu) {
				t.Helper()
				if p.readBuffer != 0x99 {
					t.Errorf("wrong buffer; got %#02x", p.readBuffer)
				}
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
			}
			if got != tt.want {
				t.Errorf("wrong value; got %#02x, want %#02x", got, tt.want)
			}
			if tt.check != nil {
				tt.check(t, p)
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
				if p.ctrl != 0x02 || p.scroll.t != 0x7BFF || p.ioLatch != 0x02 {
					t.Errorf("wrong state; ctrl=%#02x t=%#04x latch=%#02x", p.ctrl, p.scroll.t, p.ioLatch)
				}
			},
		},
		{
			name:   "when NMI is enabled during VBlank, send NMI at once",
			setup:  func(p *ppu, _ *fakePPUBus) { p.status.vblank = true },
			writes: [][2]uint16{{0x2000, 0x80}},
			check: func(t *testing.T, _ *ppu, b *fakePPUBus) {
				t.Helper()
				if b.nmiRises != 1 {
					t.Errorf("wrong NMI count; got %v", b.nmiRises)
				}
			},
		},
		{
			name:   "when NMI is enabled outside VBlank, do not send NMI",
			setup:  func(*ppu, *fakePPUBus) {},
			writes: [][2]uint16{{0x2000, 0x80}},
			check: func(t *testing.T, _ *ppu, b *fakePPUBus) {
				t.Helper()
				if b.nmiRises != 0 {
					t.Errorf("wrong NMI count; got %v", b.nmiRises)
				}
			},
		},
		{
			name:   "when PPUSTATUS is written, change only I/O latch",
			setup:  func(*ppu, *fakePPUBus) {},
			writes: [][2]uint16{{0x2002, 0xE0}},
			check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
				t.Helper()
				if p.status.toByte() != 0 || p.ioLatch != 0xE0 {
					t.Errorf("wrong state; status=%#02x latch=%#02x", p.status.toByte(), p.ioLatch)
				}
			},
		},
		{
			name:   "when OAMDATA is written, write OAM at OAMADDR and increment OAMADDR",
			setup:  func(*ppu, *fakePPUBus) {},
			writes: [][2]uint16{{0x2003, 0xFE}, {0x2004, 0x11}, {0x2004, 0xFF}, {0x2004, 0x33}},
			check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
				t.Helper()
				// $FE は属性のバイトなので bit 2〜4 が落ちる。$FF の次は $00 に戻る
				if p.oam[0xFE] != 0x01 || p.oam[0xFF] != 0xFF || p.oam[0x00] != 0x33 || p.oamAddr != 0x01 {
					t.Errorf("wrong OAM; [FE]=%#02x [FF]=%#02x [00]=%#02x OAMADDR=%#02x", p.oam[0xFE], p.oam[0xFF], p.oam[0x00], p.oamAddr)
				}
			},
		},
		{
			name:   "when attribute byte is written to OAM, clear bits 2 to 4",
			setup:  func(*ppu, *fakePPUBus) {},
			writes: [][2]uint16{{0x2003, 0x02}, {0x2004, 0xFF}},
			check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
				t.Helper()
				if p.oam[0x02] != 0xE3 {
					t.Errorf("wrong attribute; got %#02x", p.oam[0x02])
				}
			},
		},
		{
			name:   "when PPUADDR is written twice and PPUDATA is written, write to the address and increment v",
			setup:  func(*ppu, *fakePPUBus) {},
			writes: [][2]uint16{{0x2006, 0xE3}, {0x2006, 0x45}, {0x2007, 0x66}},
			check: func(t *testing.T, p *ppu, b *fakePPUBus) {
				t.Helper()
				// 上位は下位 6 ビットだけ使う（$E3 → $23）
				if b.vram[0x2345] != 0x66 || p.scroll.v != 0x2346 {
					t.Errorf("wrong write; [2345]=%#02x v=%#04x", b.vram[0x2345], p.scroll.v)
				}
			},
		},
		{
			name: "when OAMDMA is written, copy CPU page to OAM from OAMADDR",
			setup: func(_ *ppu, b *fakePPUBus) {
				for i := range 256 {
					b.cpu[0x0300+i] = byte(i)
				}
			},
			writes: [][2]uint16{{0x2003, 0x10}, {0x4014, 0x03}},
			check: func(t *testing.T, p *ppu, _ *fakePPUBus) {
				t.Helper()
				// OAM[$10] にページの先頭、OAM[$0F] にページの最後が入り、OAMADDR は一周して戻る
				if p.oam[0x10] != 0x00 || p.oam[0x11] != 0x01 || p.oam[0x0F] != 0xFF || p.oamAddr != 0x10 {
					t.Errorf("wrong OAM; [10]=%#02x [11]=%#02x [0F]=%#02x OAMADDR=%#02x", p.oam[0x10], p.oam[0x11], p.oam[0x0F], p.oamAddr)
				}
				// OAM[$1E] は属性のバイトなので bit 2〜4 が落ちる（$0E → $02）
				if p.oam[0x1E] != 0x02 {
					t.Errorf("wrong attribute; got %#02x", p.oam[0x1E])
				}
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
			if s != tt.want {
				t.Errorf("wrong registers\ngot : %+v\nwant: %+v", s, tt.want)
			}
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
			if s.v != tt.wantV {
				t.Errorf("wrong v; got %#04x, want %#04x", s.v, tt.wantV)
			}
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
		// coarse X 3（右上の区画）・coarse Y 2（下の区画）・ネームテーブル 3・fine Y 5
		{name: "when v points to lower right area, point to its attribute bits", v: 0x5C43, wantTile: 0x2C43, wantAttribute: 0x2FC0, wantShift: 6, wantPattern: 0x1AB5, wantVRAMAddress: 0x1C43},
		// coarse X 31（右の区画）・coarse Y 29（上の区画）
		{name: "when v points to bottom right tile, point to last attribute", v: 0x03BF, wantTile: 0x23BF, wantAttribute: 0x23FF, wantShift: 2, wantPattern: 0x1AB0, wantVRAMAddress: 0x03BF},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := ppuScroll{v: tt.v}
			if got := s.tileAddress(); got != tt.wantTile {
				t.Errorf("wrong tile address; got %#04x, want %#04x", got, tt.wantTile)
			}
			if got := s.attributeAddress(); got != tt.wantAttribute {
				t.Errorf("wrong attribute address; got %#04x, want %#04x", got, tt.wantAttribute)
			}
			if got := s.attributeShift(); got != tt.wantShift {
				t.Errorf("wrong attribute shift; got %v, want %v", got, tt.wantShift)
			}
			if got := s.patternAddress(1, 0xAB); got != tt.wantPattern {
				t.Errorf("wrong pattern address; got %#04x, want %#04x", got, tt.wantPattern)
			}
			if got := s.vramAddress(); got != tt.wantVRAMAddress {
				t.Errorf("wrong VRAM address; got %#04x, want %#04x", got, tt.wantVRAMAddress)
			}
		})
	}
}

func TestPPUBackgroundPixel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		shifts      int
		fineX       byte
		wantPalette byte
		wantValue   byte
	}{
		// 1枚目: 下位 $80・上位 $80（左端だけ値 3）、パレット 1。2枚目: 下位 $01（右端だけ値 1）、パレット 2
		{name: "when not shifted and fine X is 0, return left edge of 1st tile", shifts: 0, fineX: 0, wantPalette: 1, wantValue: 3},
		{name: "when shifted once, return 2nd dot of 1st tile", shifts: 1, fineX: 0, wantPalette: 1, wantValue: 0},
		{name: "when fine X is 7, return right edge of 1st tile", shifts: 0, fineX: 7, wantPalette: 1, wantValue: 0},
		{name: "when fine X is 7 and shifted 8 times, return right edge of 2nd tile", shifts: 8, fineX: 7, wantPalette: 2, wantValue: 1},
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

			palette, value := b.pixel(tt.fineX)
			if palette != tt.wantPalette || value != tt.wantValue {
				t.Errorf("wrong pixel\ngot : palette=%v value=%v\nwant: palette=%v value=%v", palette, value, tt.wantPalette, tt.wantValue)
			}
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

func TestPPUFrameTiming(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		mask     byte
		oddFrame bool
		want     int // プリレンダーラインの dot 0 から次の (0, 0) までのドット数
	}{
		{name: "when rendering is disabled on odd frame, do not skip dot", mask: 0x00, oddFrame: true, want: ppuDotsPerLine},
		{name: "when rendering is enabled on even frame, do not skip dot", mask: 0x08, oddFrame: false, want: ppuDotsPerLine},
		{name: "when rendering is enabled on odd frame, skip last dot of pre-render line", mask: 0x08, oddFrame: true, want: ppuDotsPerLine - 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newTestPPU(t)
			p.mask = ppuMask(tt.mask)
			p.scanline = ppuPreRenderLine
			p.oddFrame = tt.oddFrame
			if got := runUntil(t, p, 0, 0); got != tt.want {
				t.Errorf("wrong dots; got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPPUVBlank(t *testing.T) {
	t.Parallel()

	p, b := newTestPPU(t)
	p.ctrl = 0x80
	p.status = ppuStatus{spriteZeroHit: true, spriteOverflow: true}

	// 241 の dot 1 を処理する直前は VBlank が立っていない
	runUntil(t, p, ppuVBlankLine, 1)
	if p.status.vblank || b.nmiRises != 0 {
		t.Fatalf("VBlank started too early; vblank=%v nmi=%v", p.status.vblank, b.nmiRises)
	}
	p.run(1)
	if !p.status.vblank || b.nmiRises != 1 {
		t.Fatalf("VBlank did not start; vblank=%v nmi=%v", p.status.vblank, b.nmiRises)
	}

	// プリレンダーラインの dot 1 で全フラグが下り、NMI の線も下りる
	runUntil(t, p, ppuPreRenderLine, 2)
	if p.status.toByte() != 0 || b.nmi {
		t.Errorf("flags are not cleared; status=%#02x nmi=%v", p.status.toByte(), b.nmi)
	}
}

func TestPPURunReturnsFrameOnce(t *testing.T) {
	t.Parallel()

	p, _ := newTestPPU(t)
	frames := 0
	// 描画が無効なら 1 フレームは 341 × 262 ドット。3 フレームぶん、ばらばらの長さで進める
	for done := 0; done < 3*ppuDotsPerLine*(ppuPreRenderLine+1); done += 1000 {
		if p.run(1000) {
			frames++
		}
	}
	if frames != 3 {
		t.Errorf("wrong frame count; got %v, want 3", frames)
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
		// 下位プレーン: 左 4 ドットが 1。上位プレーン: 右 4 ドットが 1
		if row < 4 {
			b.vram[0x0010+row] = 0xF0
		}
		b.vram[0x0018+row] = 0x0F
		if row >= 4 {
			b.vram[0x0018+row] = 0xFF
		}
	}
	b.vram[0x3F00] = 0x0F // 背景色
	b.vram[0x3F05] = 0x16 // パレット 1・値 1
	b.vram[0x3F02] = 0x2A // パレット 0・値 2
	b.vram[0x3F06] = 0x30 // パレット 1・値 2
}

func colorOf(c byte) color.RGBA {
	rgb := systemColors[c]
	return color.RGBA{R: rgb[0], G: rgb[1], B: rgb[2], A: 0xFF}
}

func TestPPURenderBackground(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		mask   byte
		fineX  byte
		points []struct {
			x, y int
			want byte
		}
	}{
		{
			name: "when BG is enabled with left edge, draw tiles with attribute palettes",
			mask: 0x0A,
			points: []struct {
				x, y int
				want byte
			}{
				{0, 0, 0x16}, {3, 3, 0x16}, {4, 0, 0x30}, {0, 4, 0x30}, {15, 15, 0x30}, {20, 0, 0x2A}, {255, 239, 0x2A},
			},
		},
		{
			name: "when left edge of BG is hidden, draw backdrop in left 8 dots",
			mask: 0x08,
			points: []struct {
				x, y int
				want byte
			}{
				{0, 0, 0x0F}, {7, 7, 0x0F}, {8, 0, 0x16}, {12, 0, 0x30},
			},
		},
		{
			name:  "when fine X is 2, shift BG left by 2 dots",
			mask:  0x0A,
			fineX: 2,
			points: []struct {
				x, y int
				want byte
			}{
				{0, 0, 0x16}, {1, 0, 0x16}, {2, 0, 0x30}, {6, 0, 0x16},
			},
		},
		{
			name: "when rendering is disabled, draw backdrop",
			mask: 0x00,
			points: []struct {
				x, y int
				want byte
			}{
				{0, 0, 0x0F}, {128, 120, 0x0F}, {255, 239, 0x0F},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, b := newTestPPU(t)
			setupBackground(b)
			p.mask = ppuMask(tt.mask)
			p.scroll.x = tt.fineX
			// プリレンダーラインから始めて、最初の 2 タイルを読み込ませる
			p.scanline = ppuPreRenderLine
			runUntil(t, p, ppuPostRenderLine, 0)

			for _, pt := range tt.points {
				if got, want := p.frame.RGBAAt(pt.x, pt.y), colorOf(pt.want); got != want {
					t.Errorf("wrong color at (%v, %v); got %v, want %v", pt.x, pt.y, got, want)
				}
			}
		})
	}
}
