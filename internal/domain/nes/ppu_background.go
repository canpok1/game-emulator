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

// attributeState は属性のシフトレジスタとラッチを、状態のファイルの 16 ビットの形にする。
// 上位 8 ビットがシフトレジスタ、下位 8 ビットはラッチのビットを 8 個並べたもの（次のタイルの属性）を、
// 最後に入れてからシフトした回数 shifts だけ 0 を入れながら左へずらしたもの（nes-go の 16 ビットのシフトレジスタと同じ値）。
func (b *ppuBackground) attributeState(shifts uint16) (low, high uint16) {
	low = uint16(b.attributeL)<<8 | latchByte(b.attributeLatch&0x01)<<shifts&0x00FF
	high = uint16(b.attributeH)<<8 | latchByte(b.attributeLatch>>1&0x01)<<shifts&0x00FF
	return low, high
}

// setAttributeState は attributeState の形の値を戻す。ラッチは下位 8 ビットの bit 7 から取る
// （nes-go の形は下位 8 ビットを 0 を入れながらシフトするので、bit 7 が次のタイルの属性のまま残る）。
func (b *ppuBackground) setAttributeState(low, high uint16) {
	b.attributeL, b.attributeH = byte(low>>8), byte(high>>8)
	b.attributeLatch = byte(low>>7&0x01) | byte(high>>7&0x01)<<1
}

// latchByte はビット bit（0 か 1）を 8 個並べたバイト。
func latchByte(bit byte) uint16 {
	if bit != 0 {
		return 0x00FF
	}
	return 0
}
