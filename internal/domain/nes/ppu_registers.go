package nes

// 仕様: docs/spec/nes/ppu.md（レジスタ）

// ppuCtrl は PPUCTRL（$2000、VPHB SINN）。
type ppuCtrl byte

// nmiEnabled は V（VBlank で NMI を出す）。
func (c ppuCtrl) nmiEnabled() bool { return c&0x80 != 0 }

// spriteHeight はスプライトの高さ（H が 0 なら 8、1 なら 16）。
func (c ppuCtrl) spriteHeight() int {
	if c&0x20 != 0 {
		return 16
	}
	return 8
}

// spritePatternTable は S（8×8 スプライトのパターンテーブル 0 か 1）。
func (c ppuCtrl) spritePatternTable() byte { return byte(c>>3) & 0x01 }

// bgPatternTable は B（BG のパターンテーブル 0 か 1）。
func (c ppuCtrl) bgPatternTable() byte { return byte(c>>4) & 0x01 }

// vramIncrement は I（PPUDATA にアクセスしたあとのアドレスの増分 1 か 32）。
func (c ppuCtrl) vramIncrement() uint16 {
	if c&0x04 != 0 {
		return 32
	}
	return 1
}

// ppuMask は PPUMASK（$2001、BGRs bMmG）。色の強調は使っていない。
type ppuMask byte

// grayscale は G（グレースケール）。
func (m ppuMask) grayscale() bool { return m&0x01 != 0 }

// spriteEnabled は s（スプライトを描く）。
func (m ppuMask) spriteEnabled() bool { return m&0x10 != 0 }

// bgEnabled は b（BG を描く）。
func (m ppuMask) bgEnabled() bool { return m&0x08 != 0 }

// spriteLeftEnabled は M（左端 8 ドットにスプライトを描く）。
func (m ppuMask) spriteLeftEnabled() bool { return m&0x04 != 0 }

// bgLeftEnabled は m（左端 8 ドットに BG を描く）。
func (m ppuMask) bgLeftEnabled() bool { return m&0x02 != 0 }

// renderingEnabled は BG かスプライトの描画が有効か。
func (m ppuMask) renderingEnabled() bool { return m.bgEnabled() || m.spriteEnabled() }

// ppuStatus は PPUSTATUS（$2002、VSO- ----）のフラグ。
type ppuStatus struct {
	vblank         bool // V
	spriteZeroHit  bool // S
	spriteOverflow bool // O
}

// toByte は上位3ビットを返す。下位5ビット（オープンバス）は呼び出し側で足す。
func (s ppuStatus) toByte() byte {
	var b byte
	if s.vblank {
		b |= 0x80
	}
	if s.spriteZeroHit {
		b |= 0x40
	}
	if s.spriteOverflow {
		b |= 0x20
	}
	return b
}
