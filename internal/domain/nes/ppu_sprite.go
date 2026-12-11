package nes

import "math/bits"

// 仕様: docs/spec/nes/ppu.md（スプライト・スプライト0ヒット）

const (
	// maxLineSprites は 1 ラインに描けるスプライトの数。
	maxLineSprites = 8
	// oamSprites は OAM に入るスプライトの数（1 個 4 バイト）。
	oamSprites = 64
)

// lineSprite は次のラインに描くスプライト 1 個ぶんの取得結果。
type lineSprite struct {
	x         byte
	attribute byte
	patternL  byte // 左端のドットが bit 7（左右反転は取得したときに済ませる）
	patternH  byte
	isZero    bool // OAM の 0 番のスプライトか
}

// ppuSprites は次のラインに描くスプライト（OAM の番号の小さい順、最大 8 個）。
type ppuSprites struct {
	lines [maxLineSprites]lineSprite
	count int
}

// clear は次のラインに描くスプライトを無くす（プリレンダーラインではスプライト評価をしないため）。
func (s *ppuSprites) clear() {
	s.count = 0
}

// evaluate は scanline の次のラインに掛かるスプライトを oam から最大 8 個選び、パターンを readPPU で読む。
//
// OAM の Y は「Y + 1 のラインから描く」ので、scanline の次のライン（scanline + 1）に掛かるのは
// Y <= scanline < Y + 高さ のスプライト。9 個目が見つかったら overflow を true で返す。
// table は 8×8 のときに使うパターンテーブル（PPUCTRL の S）。
func (s *ppuSprites) evaluate(oam *[256]byte, scanline uint16, height int, table byte, readPPU func(uint16) byte) (overflow bool) {
	s.count = 0

	for n := range oamSprites {
		i := n * 4
		row := int(scanline) - int(oam[i])
		if row < 0 || row >= height {
			continue
		}

		if s.count >= maxLineSprites {
			overflow = true
			break
		}

		tile := uint16(oam[i+1])
		attribute := oam[i+2]
		if attribute&0x80 != 0 {
			// 上下反転
			row = height - 1 - row
		}

		var addr uint16
		if height == 16 {
			// 8×16: タイル番号の bit 0 がパターンテーブル、bit 1〜7 が上半分のタイル（下半分は次のタイル）
			base := (tile & 0x01) << 12
			tile &= 0xFE
			if row >= 8 {
				tile++
				row -= 8
			}
			addr = base | tile<<4 | uint16(row)
		} else {
			addr = uint16(table)<<12 | tile<<4 | uint16(row)
		}

		patternL := readPPU(addr)
		patternH := readPPU(addr | 0x0008)
		if attribute&0x40 != 0 {
			// 左右反転
			patternL = bits.Reverse8(patternL)
			patternH = bits.Reverse8(patternH)
		}

		s.lines[s.count] = lineSprite{
			x:         oam[i+3],
			attribute: attribute,
			patternL:  patternL,
			patternH:  patternH,
			isZero:    n == 0,
		}
		s.count++
	}

	return overflow
}

// pixel は x のドットのスプライトのドットを返す。
//
// 不透明なドットを持つスプライトのうち、OAM の番号が最も小さいものを返す。
// value はドットの値（0〜3、0 は透明）、palette はスプライトパレットの番号（0〜3）、
// behind は優先度（OAM 属性の bit 5、BG の後ろ）、isZero は OAM の 0 番のスプライトか。
func (s *ppuSprites) pixel(x int) (palette, value byte, behind, isZero bool) {
	for _, sp := range s.lines[:s.count] {
		offset := x - int(sp.x)
		if offset < 0 || offset > 7 {
			continue
		}

		shift := 7 - uint(offset)
		value = ((sp.patternH>>shift)&0x01)<<1 | (sp.patternL>>shift)&0x01
		if value == 0 {
			continue
		}
		return sp.attribute & 0x03, value, sp.attribute&0x20 != 0, sp.isZero
	}
	return 0, 0, false, false
}
