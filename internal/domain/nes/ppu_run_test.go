package nes

import (
	"bytes"
	"image"
	"math/rand/v2"
	"reflect"
	"testing"
)

// newRandomPPU は VRAM・OAM・レジスタを乱数で埋めた PPU を作る。同じ seed なら同じ PPU になる。
func newRandomPPU(t *testing.T, seed uint64, ctrl, mask byte) (*ppu, *fakePPUBus) {
	t.Helper()
	r := rand.New(rand.NewPCG(seed, 0))
	p, b := newTestPPU(t)
	for i := range b.vram {
		b.vram[i] = byte(r.Uint32())
	}
	for i := range b.vram[paletteBase:] {
		b.vram[paletteBase+i] &= 0x3F
	}
	for i := range p.oam {
		p.writeOAM(byte(i), byte(r.Uint32()))
	}
	p.ctrl, p.mask = ppuCtrl(ctrl), ppuMask(mask)
	p.scroll = ppuScroll{v: uint16(r.Uint32()) & 0x7FFF, t: uint16(r.Uint32()) & 0x7FFF, x: byte(r.Uint32()) & 0x07}
	p.scanline = ppuPreRenderLine
	return p, b
}

// stepByDot は run と同じことを、まとめずに 1 ドットずつ step で進める。画面ができたら true を返す。
func stepByDot(p *ppu, dots int) bool {
	frameReady := false
	for range dots {
		p.step()
		p.nextDot()
		if p.scanline == ppuPostRenderLine && !p.rendered {
			p.rendered = true
			frameReady = true
		}
	}
	return frameReady
}

// checkSamePPU は 2 つの PPU の状態と画面が同じかを確かめる。違えば false を返す。
func checkSamePPU(t *testing.T, want, got *ppu) bool {
	t.Helper()
	got.catchUp()
	if w, g := want.state(), got.state(); !reflect.DeepEqual(w, g) {
		t.Errorf("wrong state\nwant:%+v\ngot :%+v", w, g)
		return false
	}
	if !bytes.Equal(want.frame.Pix, got.frame.Pix) {
		at := firstDifference(want.frame, got.frame)
		t.Errorf("wrong frame; first difference: %v\nwant:%v\ngot :%v", at, want.frame.RGBAAt(at.X, at.Y), got.frame.RGBAAt(at.X, at.Y))
		return false
	}
	return true
}

func firstDifference(a, b *image.RGBA) image.Point {
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			return image.Pt(i%a.Stride/4, i/a.Stride)
		}
	}
	return image.Pt(-1, -1)
}

// TestPPUAdvance は、まとめて進めた結果が 1 ドットずつ進めた結果と同じになるかを確かめる。
func TestPPUAdvance(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		ctrl byte
		mask byte
		// access は CPU の読み書きを混ぜるか。混ぜないと、先送りした分をいちばん長くまとめて計算する
		access bool
	}{
		{name: "when background and sprites are shown, match dot by dot", mask: 0x1E},
		{name: "when sprites are 8x16 and pattern tables are swapped, match dot by dot", ctrl: 0x30, mask: 0x1E},
		{name: "when sprites use pattern table 1, match dot by dot", ctrl: 0x08, mask: 0x1E},
		{name: "when left 8 dots are hidden, match dot by dot", mask: 0x18},
		{name: "when only left background is hidden, match dot by dot", mask: 0x1C},
		{name: "when only background is shown, match dot by dot", mask: 0x0A},
		{name: "when only sprites are shown, match dot by dot", mask: 0x14},
		{name: "when grayscale is on, match dot by dot", mask: 0x1F},
		{name: "when rendering is off, match dot by dot", mask: 0x00},
		{name: "when registers are read and written at random dots, match dot by dot", ctrl: 0x80, mask: 0x1E, access: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			for seed := range uint64(4) {
				want, wantBus := newRandomPPU(t, seed, tt.ctrl, tt.mask)
				got, gotBus := newRandomPPU(t, seed, tt.ctrl, tt.mask)
				r := rand.New(rand.NewPCG(seed, 1))
				untilAccess := 0
				for total := 0; total < 3*262*ppuDotsPerLine; {
					// CPU の 1 サイクル（3 ドット）と同じく、2 ドット・1 ドットに分けて進める
					dots := ppuDotsBeforeAccess
					if total%ppuDotsPerCPUCycle != 0 {
						dots = ppuDotsPerCPUCycle - ppuDotsBeforeAccess
					}
					total += dots
					wantReady := stepByDot(want, dots)
					if gotReady := got.advance(dots); wantReady != gotReady {
						t.Fatalf("wrong frame ready; seed: %d, dots: %d\nwant:%v\ngot :%v", seed, total, wantReady, gotReady)
					}
					if wantReady && !checkSamePPU(t, want, got) {
						t.Fatalf("PPU differs at frame end; seed: %d, dots: %d", seed, total)
					}
					if wantBus.nmi != gotBus.nmi {
						t.Fatalf("wrong NMI line; seed: %d, dots: %d\nwant:%v\ngot :%v", seed, total, wantBus.nmi, gotBus.nmi)
					}
					if !tt.access {
						continue
					}
					if untilAccess > 0 {
						untilAccess--
						continue
					}
					untilAccess = r.IntN(400)
					addr, data := 0x2000+uint16(r.IntN(8)), byte(r.Uint32())
					if r.IntN(2) == 0 {
						if w, g := want.readRegister(addr), got.readRegister(addr); w != g {
							t.Fatalf("wrong value read; seed: %d, dots: %d, addr: %#x\nwant:%#v\ngot :%#v", seed, total, addr, w, g)
						}
						continue
					}
					if addr == 0x2001 && r.IntN(4) != 0 {
						// 描画が止まったままにならないよう、たいていは描画を有効にする
						data |= 0x08
					}
					want.writeRegister(addr, data)
					got.writeRegister(addr, data)
				}
				if !checkSamePPU(t, want, got) {
					t.Fatalf("PPU differs; seed: %d", seed)
				}
			}
		})
	}
}

// TestPPUCatchUp は、先送りした分が catchUp で計算されるかを確かめる。
func TestPPUCatchUp(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		scanline uint16
		dot      uint16
		dots     []int // advance に順に渡すドット数
		wantDot  uint16
		wantAll  uint16 // catchUp のあとの位置
	}{
		{name: "when no event is near, defer until catch up", scanline: 10, dot: 0, dots: []int{1, 2, 1}, wantDot: 1, wantAll: 4},
		{name: "when vblank starts, do not defer past the dot", scanline: ppuVBlankLine, dot: 0, dots: []int{1, 1, 2}, wantDot: 2, wantAll: 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, _ := newTestPPU(t)
			p.scanline, p.dot, p.rendered = tt.scanline, tt.dot, true
			for _, d := range tt.dots {
				p.advance(d)
			}
			checkEqual(t, "dot before catch up", tt.wantDot, p.dot)
			p.catchUp()
			checkEqual(t, "dot after catch up", tt.wantAll, p.dot)
		})
	}
}
