package nes

// 仕様: docs/spec/nes/ppu.md（背景の描画）

// ppuBackground は BG のタイルの取得結果とシフトレジスタ。
//
// パターン（下位・上位プレーン）と属性（パレット番号の 2 ビット）を 16 ビットのシフトレジスタで持つ。
// 上位 8 ビットが今描いているタイル、下位 8 ビットが次のタイル。毎ドット左へ 1 ビットずつシフトし、
// fine X で選んだビット（bit 15 - fine X）を出す。
type ppuBackground struct {
	patternL   uint16
	patternH   uint16
	attributeL uint16
	attributeH uint16

	nextTile      byte
	nextAttribute byte // 次のタイルのパレット番号（属性バイトから取り出した 2 ビット）
	nextPatternL  byte
	nextPatternH  byte
}

// shift は各シフトレジスタを 1 ビットシフトする。
func (b *ppuBackground) shift() {
	b.patternL <<= 1
	b.patternH <<= 1
	b.attributeL <<= 1
	b.attributeH <<= 1
}

// load は取得した次のタイルをシフトレジスタの下位 8 ビットに入れる。
func (b *ppuBackground) load() {
	b.patternL = (b.patternL & 0xFF00) | uint16(b.nextPatternL)
	b.patternH = (b.patternH & 0xFF00) | uint16(b.nextPatternH)

	// 1 タイルの中は同じパレットなので 8 ビットすべてをそろえる
	b.attributeL &= 0xFF00
	if b.nextAttribute&0x01 != 0 {
		b.attributeL |= 0x00FF
	}
	b.attributeH &= 0xFF00
	if b.nextAttribute&0x02 != 0 {
		b.attributeH |= 0x00FF
	}
}

// pixel は今のドットのパレット番号（0〜3）とドットの値（0〜3、0 は透明）を返す。
func (b *ppuBackground) pixel(fineX byte) (palette, value byte) {
	bit := 15 - uint16(fineX&0x07)
	value = byte((b.patternH>>bit)&0x01)<<1 | byte((b.patternL>>bit)&0x01)
	palette = byte((b.attributeH>>bit)&0x01)<<1 | byte((b.attributeL>>bit)&0x01)
	return palette, value
}
