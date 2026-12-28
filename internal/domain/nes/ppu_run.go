package nes

// PPU を進める入口。計算を速くするために、CPU から見えない範囲でまとめて進める。
//   - advance は、CPU が PPU に触るか、PPU が CPU に何かを知らせるまで、進めるのを先送りする
//   - stepMany（run から呼ぶ）は、遅れて効くものを待っていない（settled）とき、描画中のラインでは 8 ドットずつ（画面を使わないフレームでは、ラインの dot 320 までを一度に。ppu_hidden.go）、VBlank ではラインの終わりまでを一度に進める
//
// どちらも step を 1 ドットずつ呼ぶのと同じ結果になる（ppu_run_test.go で比べる）。

// ppuTileDots は BG のタイル 1 つぶんのドット数。
const ppuTileDots = 8

// advance は PPU の時間を dots ドット進める。計算は先送りし、PPU のほうから CPU に何かを知らせるドット（dotsToNextEvent）が来るか、
// catchUp が呼ばれたときにまとめてする。ポストレンダーラインに入ったら（1フレームに1回）true を返す。
func (p *ppu) advance(dots int) bool {
	p.deferredDots += dots
	if p.deferredDots < p.deferLimit {
		return false
	}
	dots = p.deferredDots
	p.deferredDots = 0
	frameReady := p.run(dots)
	p.deferLimit = p.dotsToNextEvent()
	return frameReady
}

// deferrableDots は、計算を先送りしたまま進められる残りのドット数（このあいだ、PPU のほうから CPU に知らせるものは無い）。
func (p *ppu) deferrableDots() int {
	return p.deferLimit - p.deferredDots - 1
}

// deferDots は PPU の時間を dots ドット進め、計算は先送りする。deferrableDots の範囲で呼ぶ。
func (p *ppu) deferDots(dots int) {
	p.deferredDots += dots
}

// catchUp は先送りした分を計算し、PPU の状態を今の時刻に合わせる。CPU が PPU のレジスタを読み書きする・カートリッジのバンクを変える・
// ステートや実行ログのために位置を見る前に呼ぶ。
func (p *ppu) catchUp() {
	if p.deferredDots == 0 {
		return
	}
	dots := p.deferredDots
	p.deferredDots = 0
	p.deferLimit -= dots
	// 先送りは知らせるドットの手前までなので、ここで画面ができあがることは無い
	p.run(dots)
}

// dotsToNextEvent は、PPU のほうから CPU に何かを知らせるドットを終えるまでのドット数を返す。知らせるものを足したら、ここにも足す。
// いま知らせるのは、画面ができた
// （ポストレンダーラインに入った）、VBlank が始まった・終わった（NMI の線が変わる）の 3 つ。
func (p *ppu) dotsToNextEvent() int {
	const (
		frameReady  = ppuPostRenderLine * ppuDotsPerLine
		vblankStart = ppuVBlankLine*ppuDotsPerLine + 2 // dot 1 を終えたところ
		vblankEnd   = ppuPreRenderLine*ppuDotsPerLine + 2
		// プリレンダーラインは奇数フレームで 1 ドット短くなり、次の frameReady までの長さがここを過ぎるまで決まらないので、一度区切る
		// （描画を途中で切り替えられるので、偶数フレームでも同じにする）
		frameEnd = ppuPreRenderLine*ppuDotsPerLine + ppuDotOddFrameSkip
	)
	now := int(p.scanline)*ppuDotsPerLine + int(p.dot)
	for _, event := range [...]int{frameReady, vblankStart, vblankEnd, frameEnd} {
		if now < event {
			return event - now
		}
	}
	// フレームの最後の 1〜2 ドット。1 ドットずつ進めて次のフレームに入る
	return 1
}

// run は dots ドット進める。ポストレンダーラインに入ったら（1フレームに1回）true を返す。
// OAMDMA などで dots が大きいと、1回の呼び出しの中でポストレンダーラインを通り過ぎることがあるので、
// ループの中で見る。
func (p *ppu) run(dots int) bool {
	frameReady := false
	for dots > 0 {
		if n := p.stepMany(dots); n > 0 {
			dots -= n
			continue
		}
		p.step()
		p.nextDot()
		dots--

		if p.scanline == ppuPostRenderLine && !p.rendered {
			p.rendered = true
			frameReady = true
		}
	}
	return frameReady
}

// stepMany は、step を 1 ドットずつ呼ぶより速く進められるところなら limit ドット以内で進め、進めたドット数を返す。
// 進められないところなら何もせずに 0 を返す。ラインの終わりはまたがない（ラインを進めるのは nextDot）。
func (p *ppu) stepMany(limit int) int {
	if !p.settled() {
		return 0
	}
	switch {
	case p.scanline < screenHeight:
		// 可視ライン。BG・スプライトの取得は 8 ドットごとにそろっている（dot 1〜336）
		if limit < ppuTileDots || p.dot%ppuTileDots != 1 || p.dot > ppuDotPrefetchLast || !p.mask.renderingEnabled() {
			return 0
		}
		if p.dot == 1 && limit >= hiddenLineDots && p.canHideLine() {
			p.stepHiddenLine()
			return hiddenLineDots
		}
		p.stepTile()
		p.dot += ppuTileDots
		return ppuTileDots
	case p.scanline < ppuPreRenderLine && p.dot > 1:
		// ポストレンダーラインと VBlank。フラグが変わるのは dot 1 だけで、ほかは何もしない
		n := min(limit, ppuDotsPerLine-1-int(p.dot))
		p.dot += uint16(n)
		return n
	}
	return 0
}

// settled は、数ドットあとに効くものがもう残っていないか。残りうるのは、レジスタの読み書き（PPUMASK・$2006・PPUDATA）・OAM の破損・
// セカンダリ OAM のアドレスを戻すこと。遅れて効くものを足したら、ここにも足す。
// レジスタの読み書きから遅れるものは CPU が読み書きしたときにだけ増える。
func (p *ppu) settled() bool {
	return p.maskDelay == 0 && p.vUpdateDelay == 0 && p.data.read|p.data.write == 0 &&
		!p.oamCorruption.pending && p.eval.resetDelay == 0
}

// stepTile は、描画が有効な可視ラインの、BG かスプライトの取得を始めるドットから 8 ドットぶんの処理をする（dot は進めない）。
func (p *ppu) stepTile() {
	switch {
	case p.dot <= screenWidth:
		// 8 ドットのあいだ、色を決める回路・BG の取得・スプライト評価は互いの結果を使わないので、順に 8 ドットぶんずつ進める
		p.renderTile()
		p.fetchTile()
		p.evaluateTile()
	case p.dot <= ppuDotSpriteFetchLast:
		p.fetchSpriteTile()
	default:
		// 次のラインの最初の 2 タイルの取得。スプライトの回路はセカンダリ OAM の同じ位置を読むだけ
		p.fetchTile()
		p.eval.idle()
	}
}

// renderTile は今のドットから 8 ドットの色を決め、スプライトの X のカウンタとシフトレジスタを 8 ドットぶん進める（renderPixel の 8 ドットぶん）。
func (p *ppu) renderTile() {
	left := int(p.dot) - 1

	var bg uint64 // パレットの番号（0 は透明）。左から n ドット目が下から n バイト目
	if p.mask.bgEnabled() && (left >= ppuTileDots || p.mask.bgLeftEnabled()) {
		bg = p.bg.tile(p.scroll.x)
	}
	// front はスプライトが BG の前に出るドット、zero はスプライト0のドット（bit n が左から n ドット目）
	sprites, front, zero := p.sprites.tile()
	if !p.mask.spriteEnabled() || (left < ppuTileDots && !p.mask.spriteLeftEnabled()) {
		sprites = [ppuTileDots]byte{}
	}

	palette := p.bus.paletteRAM()
	colorMask := byte(0x3F)
	if p.mask.grayscale() {
		colorMask = grayscaleMask
	}
	offset := p.frame.PixOffset(left, int(p.scanline))
	pix := p.frame.Pix[offset : offset+ppuTileDots*4]
	if sprites == [ppuTileDots]byte{} && !p.spriteZeroHitPending {
		// 多くのタイルにはスプライトが無い
		for i := range ppuTileDots {
			copy(pix[i*4:i*4+4], systemRGBA[palette[byte(bg)&0x1F]&colorMask][:])
			bg >>= 8
		}
		return
	}
	for i := range ppuTileDots {
		if p.spriteZeroHitPending {
			p.spriteZeroHitPending = false
			p.status.spriteZeroHit = true
		}
		index := byte(bg)
		bg >>= 8
		if sprite := sprites[i]; sprite != 0 {
			if index != 0 && zero>>i&0x01 != 0 && left+i != screenWidth-1 {
				// フラグが立つのは次のドット
				p.spriteZeroHitPending = true
			}
			if index == 0 || front>>i&0x01 != 0 {
				index = sprite
			}
		}
		copy(pix[i*4:i*4+4], systemRGBA[palette[index&0x1F]&colorMask][:])
	}
}

// evaluateTile は dot 1〜256 のスプライト評価を 8 ドットぶん進める。
func (p *ppu) evaluateTile() {
	if p.dot <= ppuDotSecondaryOAMClearLast {
		p.eval.clearSecondaryTile(p.dot)
	} else {
		if p.dot == ppuDotSpriteEvaluationFirst {
			p.eval.start()
		}
		height := p.ctrl.spriteHeight()
		for i := uint16(1); i < ppuTileDots; i += 2 {
			p.eval.read(&p.oam, p.oamAddr)
			next, overflow := p.eval.check(p.oamAddr, p.dot+i, p.scanline, height)
			p.oamAddr = next
			if overflow {
				p.status.spriteOverflow = true
			}
		}
	}
	switch p.dot + ppuTileDots - 2 {
	case ppuDotSecondaryResetBeforeEvaluation, ppuDotSecondaryResetBeforeFetch:
		// 7 ドット目で戻す準備をし、8 ドット目の終わりで戻る（spriteEvaluation.scheduleReset と tick）
		p.eval.reset()
	}
}

// fetchSpriteTile は dot 257〜320 のスプライト 1 個ぶん（8 ドット）の取得をする。
func (p *ppu) fetchSpriteTile() {
	if p.dot == ppuDotCopyHorizontal {
		p.bg.shift()
		p.scroll.copyHorizontal()
	}
	p.sprites.zero = p.eval.zeroFound
	p.oamAddr = 0

	height := p.ctrl.spriteHeight()
	for step := range uint16(ppuTileDots) {
		var pattern byte
		if step == 5 || step == 7 {
			// パターンの下位・上位を読む。その前のネームテーブルの読み出しは使われず、バスにも残らないので省く
			plane := (step - 5) << 2
			addr := p.sprites.patternAddress(p.scanline, height, p.ctrl.spritePatternTable(), plane)
			pattern = p.bus.readPPU(addr)
			p.setReadAddress(addr, pattern)
		}
		p.sprites.fetch(&p.eval, p.dot+step, p.scanline, height, pattern)
	}
}

// fetchTile は BG のシフトレジスタを 8 ドットぶん進め、次のタイルを読んで入れる（fetchBackground の 8 ドットぶん）。
func (p *ppu) fetchTile() {
	p.bg.shiftTile()

	p.bg.nextTile = p.bus.readPPU(p.scroll.tileAddress())
	p.bg.nextAttribute = (p.bus.readPPU(p.scroll.attributeAddress()) >> p.scroll.attributeShift()) & 0x03
	addr := p.scroll.patternAddress(p.ctrl.bgPatternTable(), p.bg.nextTile)
	p.bg.nextPatternL = p.bus.readPPU(addr)
	addr |= 0x0008
	p.bg.nextPatternH = p.bus.readPPU(addr)
	p.setReadAddress(addr, p.bg.nextPatternH)

	p.bg.load()
	p.scroll.incrementHorizontal()
	if p.dot+ppuTileDots-1 == ppuDotIncrementVertical {
		p.scroll.incrementVertical()
	}
}

// setReadAddress は、addr にアドレスを出して data を読んだあとの、アドレスバスとオクタルラッチの値にする
// （setAddressBus と readAddressBus の結果と同じ）。
func (p *ppu) setReadAddress(addr uint16, data byte) {
	p.octalLatch = byte(addr)
	p.addressBus = addr&0x3F00 | uint16(data)
}
