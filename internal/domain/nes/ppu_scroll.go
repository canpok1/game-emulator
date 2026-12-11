package nes

// 仕様: docs/spec/nes/ppu.md（内部レジスタ v / t / x / w）

const (
	// nametableRows はネームテーブルのタイルの行数。
	nametableRows = 30
	// maxCoarseY は v の coarse Y（5 ビット）の最大値。30・31 は属性テーブルの領域にあたる
	maxCoarseY = 31
)

// ppuScroll は PPU の内部レジスタ v・t・x・w。
//
// v と t のビット配置（yyy NN YYYYY XXXXX）
//   - bit 0〜4   coarse X（タイル単位の横位置）
//   - bit 5〜9   coarse Y（タイル単位の縦位置）
//   - bit 10〜11 ネームテーブルの番号
//   - bit 12〜14 fine Y（タイル内の縦位置）
type ppuScroll struct {
	v uint16 // 今の VRAM アドレス
	t uint16 // 一時 VRAM アドレス（画面左上のタイルの位置）
	x byte   // fine X（3 ビット）
	w byte   // $2005 / $2006 の1回目か2回目か（1 ビット）
}

// writeCtrl は $2000 の書き込み。t: ...BA.. ........ = d: ......BA
func (s *ppuScroll) writeCtrl(data byte) {
	s.t = (s.t & 0xF3FF) | (uint16(data)&0x03)<<10
}

// clearW は $2002 の読み出し。
func (s *ppuScroll) clearW() {
	s.w = 0
}

// writeScroll は $2005 の書き込み。
func (s *ppuScroll) writeScroll(data byte) {
	if s.w == 0 {
		// t: ....... ...HGFED = d: HGFED...
		s.t = (s.t & 0xFFE0) | uint16(data)>>3
		s.x = data & 0x07
		s.w = 1
		return
	}

	// t: CBA..HG FED..... = d: HGFEDCBA
	s.t = (s.t & 0x0C1F) | (uint16(data)&0x07)<<12 | (uint16(data)&0xF8)<<2
	s.w = 0
}

// writeAddr は $2006 の書き込み。2回目で t を v へコピーする。
// 実機は数ドット後にコピーするので、PPU はこれを呼んだあと v を戻し、ppuVUpdateDots ドット後にコピーし直す（ppu.writeRegister）。
func (s *ppuScroll) writeAddr(data byte) {
	if s.w == 0 {
		// t: .FEDCBA ........ = d: ..FEDCBA、t: X...... ........ = 0
		s.t = (s.t & 0x00FF) | (uint16(data)&0x3F)<<8
		s.w = 1
		return
	}

	// t: ....... HGFEDCBA = d: HGFEDCBA
	s.t = (s.t & 0xFF00) | uint16(data)
	s.v = s.t
	s.w = 0
}

// copyHorizontal は水平コピー。v: ....F.. ...EDCBA = t: ....F.. ...EDCBA
func (s *ppuScroll) copyHorizontal() {
	s.v = (s.v & 0xFBE0) | (s.t & 0x041F)
}

// copyVertical は垂直コピー。v: IHGF.ED CBA..... = t: IHGF.ED CBA.....
func (s *ppuScroll) copyVertical() {
	s.v = (s.v & 0x041F) | (s.t & 0x7BE0)
}

// incrementHorizontal は coarse X を進める。31 なら 0 に戻して横のネームテーブルを切り替える。
func (s *ppuScroll) incrementHorizontal() {
	if s.v&0x001F != 0x001F {
		s.v++
		return
	}
	s.v &^= 0x001F
	s.v ^= 0x0400
}

// incrementVertical は Y を 1 ドット進める。
func (s *ppuScroll) incrementVertical() {
	if s.v&0x7000 != 0x7000 {
		// fine Y が 7 未満なら fine Y だけ進める
		s.v += 0x1000
		return
	}
	s.v &^= 0x7000

	y := (s.v & 0x03E0) >> 5
	switch y {
	case nametableRows - 1:
		// 縦のネームテーブルを切り替える
		y = 0
		s.v ^= 0x0800
	case maxCoarseY:
		// 属性テーブルの領域をタイルとして読んでいた。ネームテーブルは切り替えない
		y = 0
	default:
		y++
	}
	s.v = (s.v &^ 0x03E0) | y<<5
}

// incrementV は PPUDATA にアクセスしたあとに v を進める。
func (s *ppuScroll) incrementV(ctrl ppuCtrl) {
	s.v = (s.v + ctrl.vramIncrement()) & 0x7FFF
}

// vramAddress は PPUDATA でアクセスするアドレス（v の下位 14 ビット）。
func (s *ppuScroll) vramAddress() uint16 {
	return s.v & 0x3FFF
}

// tileAddress は今のタイルのタイル番号のアドレス。
func (s *ppuScroll) tileAddress() uint16 {
	return 0x2000 | (s.v & 0x0FFF)
}

// attributeAddress は今のタイルの属性のアドレス。$23C0 | (v & $0C00) | ((v >> 4) & $38) | ((v >> 2) & $07)
func (s *ppuScroll) attributeAddress() uint16 {
	return 0x23C0 | (s.v & 0x0C00) | ((s.v >> 4) & 0x38) | ((s.v >> 2) & 0x07)
}

// attributeShift は属性バイトのうち、今のタイルのパレット番号が入っているビットの位置（0, 2, 4, 6）。
// coarse Y の bit 1 で上下、coarse X の bit 1 で左右を選ぶ。
func (s *ppuScroll) attributeShift() byte {
	return byte(((s.v >> 4) & 0x04) | (s.v & 0x02))
}

// patternAddress はパターンテーブル table のタイル tile の、今の fine Y の行の下位プレーンのアドレス。
// 上位プレーンは | $0008。
func (s *ppuScroll) patternAddress(table, tile byte) uint16 {
	return uint16(table)<<12 | uint16(tile)<<4 | (s.v&0x7000)>>12
}
