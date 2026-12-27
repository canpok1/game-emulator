package nes

// 仕様: docs/spec/nes/ppu.md（背景の描画）

// ppuBackground は BG のタイルの取得結果とシフトレジスタ。
//
// パターン（下位・上位プレーン）は 16 ビットのシフトレジスタで持つ。上位 8 ビットが今描いているタイル、下位 8 ビットが次のタイル。
// 属性（パレット番号の 2 ビット）は 8 ビットのシフトレジスタ 2 本と、次のタイルの属性を持つラッチ（2 ビット）で持つ。
// 毎ドット左へ 1 ビットずつシフトし、fine X で選んだビットを出す。シフトで右から入るビット（シリアル入力）は、
// パターンの下位プレーンは 0、上位プレーンは 1、属性はラッチのビット。
type ppuBackground struct {
	patternL       uint16
	patternH       uint16
	attributeL     byte
	attributeH     byte
	attributeLatch byte // 次のタイルのパレット番号。属性のシフトレジスタへ 1 ビットずつ入る

	nextTile      byte
	nextAttribute byte // 次のタイルのパレット番号（属性バイトから取り出した 2 ビット）
	nextPatternL  byte
	nextPatternH  byte
}

// shift は各シフトレジスタを 1 ビットシフトする。
func (b *ppuBackground) shift() {
	b.patternL <<= 1
	b.patternH = b.patternH<<1 | 1
	b.attributeL = b.attributeL<<1 | b.attributeLatch&0x01
	b.attributeH = b.attributeH<<1 | b.attributeLatch>>1&0x01
}

// load は取得した次のタイルをパターンのシフトレジスタの下位 8 ビットと、属性のラッチに入れる。
func (b *ppuBackground) load() {
	b.patternL = (b.patternL & 0xFF00) | uint16(b.nextPatternL)
	b.patternH = (b.patternH & 0xFF00) | uint16(b.nextPatternH)
	b.attributeLatch = b.nextAttribute
}

// pixel は今のドットのパレット番号（0〜3）とドットの値（0〜3、0 は透明）を返す。
func (b *ppuBackground) pixel(fineX byte) (palette, value byte) {
	x := fineX & 0x07
	bit := 15 - uint16(x)
	value = byte((b.patternH>>bit)&0x01)<<1 | byte((b.patternL>>bit)&0x01)
	palette = (b.attributeH>>(7-x))&0x01<<1 | (b.attributeL>>(7-x))&0x01
	return palette, value
}

// tile は、いまから 8 ドットぶんの、パレットのアドレスの下位 4 ビット（パレット番号とドットの値。透明なら 0）を返す。
// pixel と shift を 8 回くり返したときと同じ値になる。左から n ドット目を、下から n バイト目（0 から数える）に入れる。
func (b *ppuBackground) tile(fineX byte) uint64 {
	// 今から描く 8 ドットを下位 8 ビットに寄せる
	down := 8 - fineX&0x07
	valueL, valueH := byte(b.patternL>>down), byte(b.patternH>>down)
	// 属性も、パターンと同じく次のタイルの分までつなげて 16 ビットにする
	attributeL := byte((uint16(b.attributeL)<<8 | uint16(repeatBit(b.attributeLatch))) >> down)
	attributeH := byte((uint16(b.attributeH)<<8 | uint16(repeatBit(b.attributeLatch>>1))) >> down)
	opaque := valueL | valueH // 透明なドットは属性も 0 にする
	return spreadBits[valueL] | spreadBits[valueH]<<1 | spreadBits[attributeL&opaque]<<2 | spreadBits[attributeH&opaque]<<3
}

// spreadBits は、8 ビットを 1 ビットずつ 8 バイトに広げた値の表。bit 7（左端のドット）がいちばん下のバイトになる。
var spreadBits = func() (table [256]uint64) {
	for v := range table {
		for i := range ppuTileDots {
			table[v] |= uint64(v>>(7-i)&0x01) << (8 * i)
		}
	}
	return table
}()

// shiftTile は各シフトレジスタを shift を 8 回呼んだあとの値にする。属性は 8 ビットなので、すべてラッチのビットに入れ替わる。
func (b *ppuBackground) shiftTile() {
	b.patternL <<= 8
	b.patternH = b.patternH<<8 | 0xFF
	b.attributeL = repeatBit(b.attributeLatch)
	b.attributeH = repeatBit(b.attributeLatch >> 1)
}

// repeatBit は v の bit 0 を 8 ビットに並べた値を返す。
func repeatBit(v byte) byte {
	return -(v & 0x01)
}
