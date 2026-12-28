package nes

// 画面を使わないフレーム（ppu.hidden）の可視ラインを、色を決めずにまとめて進める。
//
// 倍速では、ウィンドウに出る前に次のフレームへ進むことが多く、そのフレームの色は誰も見ない。省くのは色を決める計算と、
// 結果が残らない途中のタイルの取得だけで、CPU から見えるもの（スプライト0ヒット・オーバーフロー・スクロール）と
// ラインの終わりの状態は、stepTile で進めたときと同じになる（ppu_hidden_test.go で比べる）。
//
// タイルの取得を省くので、PPU のアドレスバスを見張るマッパー（MMC3 の IRQ など）を足すときは、ここも見直す。

// hiddenLineDots は stepHiddenLine で進めるドット数（dot 1 からスプライトの取得の終わりまで）。
const hiddenLineDots = ppuDotSpriteFetchLast

// canHideLine は、いまのラインの色を決めなくてよいか。画面を使わないフレームでも、スプライト0ヒットが起きうるラインは、
// 起きるドットを BG とスプライトの色から決めるので省けない。
func (p *ppu) canHideLine() bool {
	if !p.hidden || p.spriteZeroHitPending {
		return false
	}
	canHit := p.sprites.zero && !p.status.spriteZeroHit && p.mask.bgEnabled() && p.mask.spriteEnabled()
	return !canHit
}

// stepHiddenLine は、描画が有効な可視ラインの dot 1 から hiddenLineDots ドットぶんの処理をする（stepTile をくり返したときと同じ状態になる）。
// stepTile と違い、dot も進める。
func (p *ppu) stepHiddenLine() {
	// BG のシフトレジスタに残るのは最後に取得したタイルだけなので、それより前はスクロールの位置だけを進める
	// （シフトレジスタは 2 タイルぶんなので、2 タイルを取得すれば前の中身は残らない）
	const fetchedTiles = 2
	const skippedTiles = screenWidth/ppuTileDots - fetchedTiles
	for range skippedTiles {
		p.scroll.incrementHorizontal()
	}
	for p.dot = skippedTiles*ppuTileDots + 1; p.dot <= screenWidth; p.dot += ppuTileDots {
		p.fetchTile()
	}

	if p.oamAddr == 0 && p.eval.addr == 0 && !p.eval.full {
		p.evaluateLine()
	} else {
		for p.dot = 1; p.dot <= screenWidth; p.dot += ppuTileDots {
			p.evaluateTile()
		}
	}

	// スプライトの X のカウンタとシフトレジスタは、ここで 8 個とも入れ直すので、dot 1〜256 のあいだ進めなくてよい
	for p.dot = screenWidth + 1; p.dot <= ppuDotSpriteFetchLast; p.dot += ppuTileDots {
		p.fetchSpriteTile()
	}
}

// evaluateLine は、OAMADDR とセカンダリ OAM のアドレスが 0 から始まるふつうのラインの、dot 1〜256 のスプライト評価をまとめて進める。
// evaluateTile をくり返すのとの違いは、次の 2 つを省くこと。
//   - 次のラインに掛からないスプライトの、check の場合分け
//   - OAMADDR が一周したあとの読み出し（変わるのは OAMADDR と buffer だけで、どちらも dot 257 からの取得で入れ直す）
func (p *ppu) evaluateLine() {
	e := &p.eval
	for i := range e.secondary {
		e.secondary[i] = 0xFF
	}
	e.step = 0
	e.start()
	height := p.ctrl.spriteHeight()
	for dot := uint16(ppuDotSpriteEvaluationFirst + 1); dot <= screenWidth && !e.wrapped; dot += 2 {
		e.read(&p.oam, p.oamAddr)
		if e.step == 0 && !e.full && !e.covers(p.scanline, height) {
			// check の default と同じ
			e.secondary[e.addr] = e.buffer
			if dot == ppuDotSpriteEvaluationFirst+1 {
				// 最初に見るスプライトが掛からないので、次のラインにスプライト0は無い
				e.zeroFound = false
			}
			p.oamAddr = (p.oamAddr + oamBytesPerSprite) &^ (oamBytesPerSprite - 1)
			e.wrapped = p.oamAddr == 0
			continue
		}
		next, overflow := e.check(p.oamAddr, dot, p.scanline, height)
		p.oamAddr = next
		if overflow {
			p.status.spriteOverflow = true
		}
	}
	// scheduleReset が dot 255 で準備し、tick が dot 256 の終わりに戻すのと同じ
	e.reset()
}
