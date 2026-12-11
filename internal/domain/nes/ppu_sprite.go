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
	isZero    bool // スプライト0か（dot 66 で調べたスプライトが掛かったときの、セカンダリ OAM の先頭。OAM の 0 番とは限らない）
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

// spriteEvaluation は可視ラインの dot 1〜256 で次のラインのスプライトを選ぶ回路の状態。
//
// dot 1〜64 でセカンダリ OAM を $FF で埋め、dot 65〜256 で OAM を OAMADDR の位置から読み（奇数ドット）、
// 読んだ値を調べてセカンダリ OAM へ写し、OAMADDR を進める（偶数ドット）。OAMADDR がずれていたり、
// 8 個見つかったあとのオーバーフローの探し方がおかしかったりするのも実機に合わせる。
type spriteEvaluation struct {
	secondary [secondaryOAMSize]byte // セカンダリ OAM（次のラインに描くスプライト 8 個ぶん）
	buffer    byte                   // OAM から読んだ値（描画中に $2004 を読むと返る）
	addr      byte                   // セカンダリ OAM のアドレス
	full      bool                   // セカンダリ OAM が満杯か（8 個見つかった。書き込みが止まり、読むだけになる）
	// step は、いま調べているスプライトの何バイト目か（0: Y、1: タイル、2: 属性、3: X）
	step byte
	// ninthFound は 9 個目のスプライトを見つけたか（オーバーフロー）。それ以降は Y が掛かっても数えない
	ninthFound bool
	// wrapped は OAMADDR が一周したか。それ以降はセカンダリ OAM へ写さない
	wrapped bool
	// zeroFound は dot 66 で調べたスプライトが次のラインに掛かったか（セカンダリ OAM の先頭が「スプライト0」になる）
	zeroFound bool
}

const (
	// oamBytesPerSprite はスプライト 1 個の OAM のバイト数（Y・タイル・属性・X）。
	oamBytesPerSprite = 4
	// secondaryOAMSize はセカンダリ OAM の大きさ（スプライト 8 個ぶん）。
	secondaryOAMSize = maxLineSprites * oamBytesPerSprite
)

// clearSecondary は dot 1〜64 の 1 ドットぶんの処理で、セカンダリ OAM を $FF で埋める。
func (e *spriteEvaluation) clearSecondary(dot uint16) {
	if dot == 1 {
		// 前のラインで満杯になっていても、先頭から 32 バイトすべてを埋め直す
		e.addr = 0
		e.full = false
	}
	if dot%2 == 1 {
		e.buffer = 0xFF
		return
	}
	e.secondary[e.addr] = e.buffer
	e.nextSecondary()
}

// nextSecondary はセカンダリ OAM のアドレスを 1 進める。端まで来たら満杯にして先頭へ戻す。
func (e *spriteEvaluation) nextSecondary() {
	if e.full {
		return
	}
	e.addr++
	if e.addr == secondaryOAMSize {
		e.full = true
		e.addr = 0
	}
}

// start は dot 65 でスプライト評価を始める。埋め終えたセカンダリ OAM のアドレスを先頭へ戻す。
func (e *spriteEvaluation) start() {
	e.addr = 0
	e.full = false
	e.step = 0
	e.ninthFound = false
	e.wrapped = false
}

// read は dot 65〜256 の奇数ドットで、OAM の OAMADDR の位置を読む。
func (e *spriteEvaluation) read(oam *[256]byte, oamAddr byte) {
	e.buffer = oam[oamAddr]
}

// check は dot 65〜256 の偶数ドットで、読んだ値を調べてセカンダリ OAM へ写し、次に読む OAMADDR を返す。
// 9 個目のスプライトが次のラインに掛かったら overflow を true で返す。
//
// OAMADDR の進み方（AccuracyCoin のソースのコメントによる）:
//   - Y が掛かれば +1。掛からなければ +4 して下位 2 ビットを 0 にする（ずれた OAMADDR がそろう）
//   - タイル・属性は +1
//   - X も Y と同じく掛かるかを調べ、掛かれば +1、掛からなければ +1 して下位 2 ビットを 0 にする
//   - 8 個見つかったあと（9 個目を見つける前）に Y が掛からなければ、下位 2 ビットが 3 なら +1、ほかは +5（実機の不具合）。
//     8 個見つかったあと（9 個目を読み進めているとき）に X が掛かれば +4
func (e *spriteEvaluation) check(oamAddr byte, dot, scanline uint16, height int) (next byte, overflow bool) {
	if e.wrapped {
		// OAMADDR が一周したあとは写さず、次のスプライトへ進むだけ
		e.buffer = e.secondary[e.addr]
		return (oamAddr + 4) &^ 0x03, false
	}

	if !e.full {
		e.secondary[e.addr] = e.buffer
	}
	held := e.secondary[e.addr]
	next = oamAddr

	switch e.step {
	case 0:
		inRange := !e.ninthFound && e.covers(scanline, height)
		if dot == ppuDotSpriteEvaluationFirst+1 {
			e.zeroFound = inRange && !e.full
		}
		switch {
		case inRange && !e.full:
			next++
			e.nextSecondary()
			e.step++
		case inRange:
			// 9 個目
			e.ninthFound = true
			overflow = true
			next++
			e.step++
		case e.full && !e.ninthFound:
			if next&0x03 == 0x03 {
				next++
			} else {
				next += 5
			}
		default:
			next = (next + 4) &^ 0x03
		}
	case 3:
		switch {
		case !e.covers(scanline, height):
			next = (next + 1) &^ 0x03
		case e.full:
			next += 4
		default:
			next++
		}
		e.step = 0
		e.nextSecondary()
	default:
		next++
		e.step++
		e.nextSecondary()
	}

	if next < oamAddr && next < oamBytesPerSprite {
		// OAMADDR が一周した
		e.wrapped = true
	}
	// 満杯のあとは書き込みが読み出しに変わり、セカンダリ OAM の値が残る
	e.buffer = held
	return next, overflow
}

// covers は読んだ値を Y として、そのスプライトが scanline の次のラインに掛かるか。
//
// OAM の Y は「Y + 1 のラインから描く」ので、次のライン（scanline + 1）に掛かるのは
// Y <= scanline < Y + 高さ のスプライト。
func (e *spriteEvaluation) covers(scanline uint16, height int) bool {
	row := int(scanline) - int(e.buffer)
	return row >= 0 && row < height
}

// oamDataWhileRendering は、描画中の可視ラインで $2004 を読んだときに返る、そのドットでスプライトの回路が使っている値。
func (e *spriteEvaluation) oamDataWhileRendering(dot uint16) byte {
	switch {
	case dot >= 1 && dot <= ppuDotSecondaryOAMClearLast:
		return 0xFF
	case dot >= ppuDotSpriteEvaluationFirst && dot <= ppuDotSpriteEvaluationLast:
		return e.buffer
	case dot >= ppuDotOAMAddrResetFirst && dot <= ppuDotOAMAddrResetLast:
		// スプライト 1 個につき 8 ドット。Y・タイル・属性・X を読み、残りの 4 ドットは X を読む
		i := (dot - ppuDotOAMAddrResetFirst) / 8
		m := min((dot-ppuDotOAMAddrResetFirst)%8, 3)
		return e.secondary[i*4+m]
	default:
		// dot 0 と 321〜340 はセカンダリ OAM の先頭を読む
		return e.secondary[0]
	}
}

// fetch は dot 257 で、セカンダリ OAM に選んだスプライトのパターンを readPPU で読む。
// table は 8×8 のときに使うパターンテーブル（PPUCTRL の S）。
func (s *ppuSprites) fetch(e *spriteEvaluation, scanline uint16, height int, table byte, readPPU func(uint16) byte) {
	s.count = int(e.addr >> 2)
	if e.full {
		s.count = maxLineSprites
	}
	for i := range s.count {
		y := e.secondary[i*4]
		tile := uint16(e.secondary[i*4+1])
		attribute := e.secondary[i*4+2]
		// OAMADDR がずれていると、Y が掛からない値のまま写っていることがある。行は下位ビットだけを使う
		row := uint16(byte(scanline) - y)
		if attribute&0x80 != 0 {
			// 上下反転
			row = ^row
		}

		var addr uint16
		if height == 16 {
			// 8×16: タイル番号の bit 0 がパターンテーブル、bit 1〜7 が上半分のタイル（下半分は次のタイル）
			addr = (tile&0x01)<<12 | (tile&0xFE|row>>3&0x01)<<4 | row&0x07
		} else {
			addr = uint16(table)<<12 | tile<<4 | row&0x07
		}

		patternL := readPPU(addr)
		patternH := readPPU(addr | 0x0008)
		if attribute&0x40 != 0 {
			// 左右反転
			patternL = bits.Reverse8(patternL)
			patternH = bits.Reverse8(patternH)
		}

		s.lines[i] = lineSprite{
			x:         e.secondary[i*4+3],
			attribute: attribute,
			patternL:  patternL,
			patternH:  patternH,
			isZero:    i == 0 && e.zeroFound,
		}
	}
}

// pixel は x のドットのスプライトのドットを返す。
//
// 不透明なドットを持つスプライトのうち、セカンダリ OAM で前にあるもの（ふつうは OAM の番号が小さいもの）を返す。
// value はドットの値（0〜3、0 は透明）、palette はスプライトパレットの番号（0〜3）、
// behind は優先度（OAM 属性の bit 5、BG の後ろ）、isZero はスプライト0か。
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
