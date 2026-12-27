package nes

import "math/bits"

// 仕様: docs/spec/nes/ppu.md（スプライト・スプライト0ヒット）

const (
	// maxLineSprites は 1 ラインに描けるスプライトの数。
	maxLineSprites = 8
	// oamSprites は OAM に入るスプライトの数（1 個 4 バイト）。
	oamSprites = 64
)

// lineSprite はラインに描くスプライト 1 個ぶんの、描画の回路の状態。
type lineSprite struct {
	// counter は X のカウンタ。ドットごとに 1 減り、0 になるとパターンのシフトレジスタを出し始める
	counter   byte
	attribute byte
	patternL  byte // シフトレジスタ。bit 7 がいまのドット（左右反転は取得したときに済ませる）
	patternH  byte
}

// ppuSprites はラインに描くスプライト 8 個ぶん（セカンダリ OAM の順）と、パターンの取得の途中の値。
type ppuSprites struct {
	lines [maxLineSprites]lineSprite
	// zero は lines[0] がスプライト0か（dot 66 で調べたスプライトが掛かったときの、セカンダリ OAM の先頭。OAM の 0 番とは限らない）
	zero bool
	// fetchY・fetchTile・fetchAttribute は、パターンの取得で読んだ Y・タイル・属性
	fetchY         byte
	fetchTile      byte
	fetchAttribute byte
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
	// resetDelay は、セカンダリ OAM のアドレスと満杯のしるしを戻すまでの残りドット数（0 なら戻さない）。
	// 描画が有効な dot 63・255・339 で 2 にし、2 ドットの終わりで戻す
	resetDelay byte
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
		// 満杯のしるしは戻さない（dot 339 の描画が有効なら、そのあと戻っている）
		e.addr = 0
		e.step = 0
	}
	if dot%2 == 1 {
		e.buffer = 0xFF
		return
	}
	e.secondary[e.addr] = e.buffer
	e.nextSecondary()
}

// clearSecondaryTile は dot から 8 ドットぶん、clearSecondary を進める。
func (e *spriteEvaluation) clearSecondaryTile(dot uint16) {
	if dot == 1 {
		e.addr = 0
		e.step = 0
	}
	e.buffer = 0xFF
	for range ppuTileDots / 2 {
		e.secondary[e.addr] = 0xFF
		e.nextSecondary()
	}
}

// scheduleReset は描画が有効な dot 63・255・339 で、セカンダリ OAM のアドレスを戻す準備をする。
func (e *spriteEvaluation) scheduleReset() {
	e.resetDelay = 2
}

// tick はドットの終わりに、戻す準備をしたセカンダリ OAM のアドレスと満杯のしるしを戻す。
func (e *spriteEvaluation) tick() {
	if e.resetDelay == 0 {
		return
	}
	e.resetDelay--
	if e.resetDelay == 0 {
		e.reset()
	}
}

// reset はセカンダリ OAM のアドレスと満杯のしるしを戻す。
func (e *spriteEvaluation) reset() {
	e.addr = 0
	e.full = false
}

// idle は描画中の dot 321〜340 と 0 で、セカンダリ OAM のアドレスの位置を読む（$2004 で見える）。
func (e *spriteEvaluation) idle() {
	e.buffer = e.secondary[e.addr]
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

// start は dot 65 でスプライト評価を始める。
func (e *spriteEvaluation) start() {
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

// fetch は描画中の可視ラインとプリレンダーラインの dot 257〜320 で、1 ドットぶんのスプライトの取得をする。
//
// スプライト 1 個につき 8 ドット。セカンダリ OAM のアドレスの位置から Y・タイル・属性・X を読み（アドレスは Y・タイル・属性と
// 8 ドット目で進む）、6 ドット目と 8 ドット目に呼ぶ側が読んだパターンの下位・上位 pattern を入れる（PPU のアドレスバスは呼ぶ側が動かす）。
// 次のラインに掛からないスプライト（空きの枠など）のパターンは 0（透明）にする。
// プリレンダーラインはスキャンラインの下位 8 ビット（5）で掛かるかを調べる。
func (s *ppuSprites) fetch(e *spriteEvaluation, dot, scanline uint16, height int, pattern byte) {
	sp := &s.lines[(dot-ppuDotSpriteFetchFirst)/8]
	v := e.secondary[e.addr]
	e.buffer = v

	switch (dot - ppuDotSpriteFetchFirst) % 8 {
	case 0:
		s.fetchY = v
		e.nextSecondary()
	case 1:
		s.fetchTile = v
		e.nextSecondary()
	case 2:
		s.fetchAttribute = v
		e.nextSecondary()
	case 3:
		sp.attribute = s.fetchAttribute
	case 4:
		sp.counter = v
	case 5:
		sp.patternL = s.decodePattern(scanline, height, pattern)
	case 7:
		sp.patternH = s.decodePattern(scanline, height, pattern)
		e.nextSecondary()
	}
}

// patternAddress は取得中のスプライトのパターンの下位（plane が 0）か上位（$08）のアドレス。
// table は 8×8 のときに使うパターンテーブル（PPUCTRL の S）。
func (s *ppuSprites) patternAddress(scanline uint16, height int, table byte, plane uint16) uint16 {
	// 行は下位ビットだけを使う（OAMADDR がずれて、Y が掛からない値のまま写っていることもある）
	row := uint16(byte(scanline)) - uint16(s.fetchY)
	if s.fetchAttribute&0x80 != 0 {
		// 上下反転
		row = ^row
	}

	tile := uint16(s.fetchTile)
	if height == 16 {
		// 8×16: タイル番号の bit 0 がパターンテーブル、bit 1〜7 が上半分のタイル（下半分は次のタイル）
		return (tile&0x01)<<12 | (tile&0xFE|row>>3&0x01)<<4 | row&0x07 | plane
	}
	return uint16(table)<<12 | tile<<4 | row&0x07 | plane
}

// decodePattern は読んだパターンを、取得中のスプライトのシフトレジスタに入れる値にする。次のラインに掛からなければ 0 を返す。
func (s *ppuSprites) decodePattern(scanline uint16, height int, pattern byte) byte {
	if row := uint16(byte(scanline)) - uint16(s.fetchY); row >= uint16(height) {
		return 0
	}
	if s.fetchAttribute&0x40 != 0 {
		// 左右反転
		pattern = bits.Reverse8(pattern)
	}
	return pattern
}

// pixel はいまのドットのスプライトのドットを返す。
//
// カウンタが 0 のスプライトのうち、不透明なドットを持つ、セカンダリ OAM で前にあるものを返す。
// value はドットの値（0〜3、0 は透明）、palette はスプライトパレットの番号（0〜3）、
// behind は優先度（OAM 属性の bit 5、BG の後ろ）、isZero はスプライト0か。
func (s *ppuSprites) pixel() (palette, value byte, behind, isZero bool) {
	for i, sp := range s.lines {
		if sp.counter != 0 {
			continue
		}
		value = (sp.patternH>>7)<<1 | sp.patternL>>7
		if value == 0 {
			continue
		}
		return sp.attribute & 0x03, value, sp.attribute&0x20 != 0, i == 0 && s.zero
	}
	return 0, 0, false, false
}

// shift は可視ラインとプリレンダーラインの dot 1〜256 の終わりに、X のカウンタを 1 減らすか、
// 0 になっていればパターンのシフトレジスタを 1 ビット進める（描画が無効なあいだシフトレジスタは止まる）。
func (s *ppuSprites) shift(renderingEnabled bool) {
	for i := range s.lines {
		sp := &s.lines[i]
		switch {
		case sp.counter > 0:
			sp.counter--
		case renderingEnabled:
			sp.patternL <<= 1
			sp.patternH <<= 1
		}
	}
}

// tile は、いまから 8 ドットぶんのスプライトのドットを返し、X のカウンタとシフトレジスタを 8 ドットぶん進める
// （pixel と、描画が有効なときの shift を 8 回）。
//
// dots は左から順に、パレットのアドレスの下位 5 ビット（透明なら 0）。front は BG の前に出るドット、
// zero はスプライト0のドットで、bit n が左から n ドット目。
func (s *ppuSprites) tile() (dots [ppuTileDots]byte, front, zero byte) {
	for i := range s.lines {
		sp := &s.lines[i]
		if sp.counter >= ppuTileDots {
			sp.counter -= ppuTileDots
			continue
		}
		start := int(sp.counter) // パターンを出し始めるドット
		sp.counter = 0
		if sp.patternL|sp.patternH == 0 {
			continue
		}
		for x := start; x < ppuTileDots; x++ {
			value := (sp.patternH>>7)<<1 | sp.patternL>>7
			sp.patternL <<= 1
			sp.patternH <<= 1
			if value == 0 || dots[x] != 0 {
				// 透明か、セカンダリ OAM で前にあるスプライトのドットがある
				continue
			}
			dots[x] = 0x10 | sp.attribute&0x03<<2 | value
			if sp.attribute&0x20 == 0 {
				front |= 1 << x
			}
			if i == 0 && s.zero {
				zero |= 1 << x
			}
		}
	}
	return dots, front, zero
}

// haltCounters は dot 339 で描画が無効なときに、X のカウンタを 0 にする（描画を有効にするとすぐにパターンを出す）。
func (s *ppuSprites) haltCounters() {
	for i := range s.lines {
		s.lines[i].counter = 0
	}
}
