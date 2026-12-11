package nes

import (
	"image"
)

// 仕様: docs/spec/nes/ppu.md

const (
	// screenWidth・screenHeight は画面の大きさ（ドット）。
	screenWidth  = 256
	screenHeight = 240

	// ppuDotsPerLine は1スキャンラインのドット数。
	ppuDotsPerLine = 341
	// ppuPostRenderLine はポストレンダーライン。ここに入ったら1フレームぶんの画面ができている。
	ppuPostRenderLine = 240
	// ppuVBlankLine は VBlank が始まるライン。
	ppuVBlankLine = 241
	// ppuPreRenderLine はプリレンダーライン。
	ppuPreRenderLine = 261

	// 描画が有効なとき、可視ラインとプリレンダーラインで v を更新するドット
	ppuDotIncrementVertical = 256 // Y のインクリメント
	ppuDotCopyHorizontal    = 257 // 水平コピー（次のラインの左端へ）
	ppuDotPrefetchFirst     = 321 // 次のラインの最初の 2 タイルを読む範囲
	ppuDotPrefetchLast      = 336
	ppuDotCopyVerticalFirst = 280 // プリレンダーラインの垂直コピーの範囲
	ppuDotCopyVerticalLast  = 304
	// ppuDotOddFrameSkip は、描画が有効な奇数フレームでプリレンダーラインを打ち切るドット。この次が (0, 0) になる
	ppuDotOddFrameSkip = 339
	// ppuDotSecondaryOAMClearLast はセカンダリ OAM を $FF で埋める範囲（dot 1〜）の最後
	ppuDotSecondaryOAMClearLast = 64
	// ppuDotSpriteEvaluationFirst はスプライト評価（dot 〜256）の最初のドット
	ppuDotSpriteEvaluationFirst = 65
	ppuDotSpriteEvaluationLast  = 256
	// 描画が有効なとき、可視ラインとプリレンダーラインで OAMADDR を 0 にする範囲
	ppuDotOAMAddrResetFirst = 257
	ppuDotOAMAddrResetLast  = 320
	// スプライトのパターンを取得する範囲（スプライト 1 個 8 ドット）。OAMADDR を 0 にする範囲と同じ
	ppuDotSpriteFetchFirst = ppuDotOAMAddrResetFirst
	ppuDotSpriteFetchLast  = ppuDotOAMAddrResetLast
	// 描画が有効なら、セカンダリ OAM のアドレスを戻す準備をするドット
	ppuDotSecondaryResetBeforeEvaluation = 63
	ppuDotSecondaryResetBeforeFetch      = 255
	ppuDotSecondaryResetBeforeClear      = 339
	// ppuDotSpriteCounterHalt は、描画が無効ならスプライトの X のカウンタを 0 にするドット
	ppuDotSpriteCounterHalt = 339

	// ioLatchDecayFrames は、I/O ラッチのビットが入れ直されないまま 0 に消えるまでのフレーム数。
	// 実機はアナログな動きで温度などで変わる（Wiki は 3〜30ms で少なくとも 1 ビット消える）。
	// AccuracyCoin のすすめる 5〜30 フレームの中から、Wiki の値に近い短いほうを選んだ
	ioLatchDecayFrames = 5

	// grayscaleMask は、グレースケールのときに色と AND する値（明るさだけを残し、色相を 0 にする）
	grayscaleMask = 0x30

	// paletteBase はパレットの先頭のアドレス。ここの色が背景色
	paletteBase = 0x3F00
)

// ppuBus は PPU から見たバス。
type ppuBus interface {
	// readPPU・writePPU は PPU のアドレス空間（14 ビット）を読み書きする。
	readPPU(addr uint16) byte
	writePPU(addr uint16, data byte)
	// sendNMI は NMI の線の状態（VBlank かつ NMI 有効）を CPU へ伝える。
	sendNMI(active bool)
}

// ppu は PPU（2C02）。
type ppu struct {
	bus ppuBus

	ctrl   ppuCtrl // $2000 に書いた値
	mask   ppuMask // $2001 に書いた値
	status ppuStatus
	// vblankSuppressed は VBlank フラグが立つ直前のドットで $2002 を読んだか。そのフレームはフラグを立てない（NMI も出ない）
	vblankSuppressed bool
	// spriteZeroHitPending は、前のドットでスプライト0ヒットが起きたか（フラグは次のドットで立つ）
	spriteZeroHitPending bool
	oamAddr              byte // $2003
	oam                  [256]byte

	scroll  ppuScroll        // 内部レジスタ v・t・x・w
	bg      ppuBackground    // BG のシフトレジスタ
	eval    spriteEvaluation // スプライト評価（次のラインのスプライトを選ぶ）
	sprites ppuSprites       // 次のラインに描くスプライト

	frame *image.RGBA // 描いている画面。フレームをまたいで同じものを使う

	dot      uint16
	scanline uint16
	oddFrame bool

	readBuffer byte // PPUDATA の読み出しバッファ
	ioLatch    byte // I/O ラッチ（書き込み専用のレジスタを読んだときに返る値）
	// ioLatchDecay は I/O ラッチのビットごとの、0 に消えるまでの残りフレーム数。ビットを入れ直すと ioLatchDecayFrames に戻る
	ioLatchDecay [8]uint8

	rendered bool // このフレームの画面をもう返したか

	// ignoreWrites は電源投入直後で、$2000・$2001・$2005・$2006 への書き込みを無視しているあいだ true。
	// 最初のプリレンダーラインで false になる
	ignoreWrites bool
}

// newPPU は電源を入れた直後の PPU を作る。
func newPPU(bus ppuBus) *ppu {
	return &ppu{
		bus:          bus,
		frame:        image.NewRGBA(image.Rect(0, 0, screenWidth, screenHeight)),
		ignoreWrites: true,
		ioLatchDecay: fullIOLatchDecay(),
		eval:         initialSpriteEvaluation(),
	}
}

// readRegister は $2000〜$3FFF（8バイトごとのミラー）を読む。
func (p *ppu) readRegister(addr uint16) byte {
	var data byte
	latchMask := byte(0xFF) // 読んだ値で I/O ラッチを入れ直すビット（オープンバスのビットは入れ直さない）
	switch addr % 8 {
	case 2:
		// PPUSTATUS: 下位5ビットはオープンバス
		data = p.status.toByte() | (p.ioLatch & 0x1F)
		latchMask = 0xE0
		p.scroll.clearW()
		p.status.vblank = false
		if p.scanline == ppuVBlankLine && p.dot == 1 {
			// VBlank フラグが立つ直前（次に進むドットで立つ）に読むと、0 が読め、そのフレームはフラグが立たない
			p.vblankSuppressed = true
		}
		// VBlank フラグが下りたので、NMI の線も下ろす
		p.sendNMI()
	case 4:
		// OAMDATA: 読んでも OAMADDR は増えない。描画中の可視ラインでは、そのドットでスプライトの回路が使っている値が読める
		if p.mask.renderingEnabled() && p.scanline < screenHeight {
			data = p.eval.buffer
		} else {
			data = p.oam[p.oamAddr]
		}
	case 7:
		// PPUDATA: パレット以外は1回遅れて読める
		vramAddr := p.scroll.vramAddress()
		v := p.bus.readPPU(vramAddr)
		if vramAddr >= paletteBase {
			// パレットはすぐに返す（上位2ビットはオープンバス）。バッファにはパレットの「下」のネームテーブルの値が入る
			if p.mask.grayscale() {
				// グレースケールのときは、色と同じく下位 4 ビットを 0 にして返す
				v &= grayscaleMask
			}
			data = (v & 0x3F) | (p.ioLatch & 0xC0)
			latchMask = 0x3F
			p.readBuffer = p.bus.readPPU(vramAddr - 0x1000)
		} else {
			data = p.readBuffer
			p.readBuffer = v
		}
		p.scroll.incrementV(p.ctrl)
	default:
		// 書き込み専用のレジスタはオープンバス
		return p.ioLatch
	}

	p.refreshIOLatch(data, latchMask)
	return data
}

// refreshIOLatch は I/O ラッチの mask のビットを data で入れ直し、消えるまでのフレーム数を戻す。
func (p *ppu) refreshIOLatch(data, mask byte) {
	p.ioLatch = p.ioLatch&^mask | data&mask
	for i := range p.ioLatchDecay {
		if mask&(1<<i) != 0 {
			p.ioLatchDecay[i] = ioLatchDecayFrames
		}
	}
}

// decayIOLatch は 1 フレームぶん I/O ラッチのビットを古くし、入れ直されないまま ioLatchDecayFrames たったビットを 0 にする。
func (p *ppu) decayIOLatch() {
	for i := range p.ioLatchDecay {
		if p.ioLatchDecay[i] == 0 {
			continue
		}
		p.ioLatchDecay[i]--
		if p.ioLatchDecay[i] == 0 {
			p.ioLatch &^= 1 << i
		}
	}
}

// latchSpriteFlags は、CPU の読み出しサイクルの終わりに PPUSTATUS の読み出し値 data のスプライトのフラグ（bit 6・5）を
// いまの値に置き換え、I/O ラッチにも入れ直す。
//
// 実機は VBlank フラグを読み出しの始め（M2 が上がったとき）に取り、スプライトのフラグは終わり（M2 が下がったとき）の値が返る。
func (p *ppu) latchSpriteFlags(data byte) byte {
	const spriteFlags = 0x60
	data = data&^spriteFlags | p.status.toByte()&spriteFlags
	p.ioLatch = p.ioLatch&^spriteFlags | data&spriteFlags
	return data
}

// writeRegister は $2000〜$3FFF に書く。
func (p *ppu) writeRegister(addr uint16, data byte) {
	p.refreshIOLatch(data, 0xFF)

	if p.ignoreWrites && ignoredAfterPowerOn(addr) {
		// 電源投入直後は、最初のプリレンダーラインまで無視する
		return
	}

	switch addr % 8 {
	case 0:
		p.ctrl = ppuCtrl(data)
		p.scroll.writeCtrl(data)
		// VBlank 中に NMI を有効にすると、すぐに NMI が出る
		p.sendNMI()
	case 1:
		p.mask = ppuMask(data)
	case 2:
		// PPUSTATUS は読み出し専用。書いても I/O ラッチが変わるだけ
	case 3:
		p.oamAddr = data
	case 4:
		if p.renderingLine() {
			// 描画中は OAM を変えず、OAMADDR の上位 6 ビットだけが増え、下位 2 ビットは 0 になる
			p.oamAddr = (p.oamAddr + 4) &^ 0x03
			return
		}
		p.writeOAM(p.oamAddr, data)
		p.oamAddr++
	case 5:
		p.scroll.writeScroll(data)
	case 6:
		p.scroll.writeAddr(data)
	case 7:
		p.bus.writePPU(p.scroll.vramAddress(), data)
		p.scroll.incrementV(p.ctrl)
	}
}

// writeOAM は OAM の addr に書く。属性の bit 2〜4 は存在しない（読むと 0）。
func (p *ppu) writeOAM(addr, data byte) {
	if addr%4 == 2 {
		data &= 0xE3
	}
	p.oam[addr] = data
}

// ignoredAfterPowerOn は、電源投入直後に書き込みを無視するレジスタ（$2000・$2001・$2005・$2006）か。
func ignoredAfterPowerOn(addr uint16) bool {
	switch addr % 8 {
	case 0, 1, 5, 6:
		return true
	}
	return false
}

// renderingLine は描画が有効で、可視ラインかプリレンダーラインにいるか（描画中か）。
func (p *ppu) renderingLine() bool {
	return p.mask.renderingEnabled() && (p.scanline < screenHeight || p.scanline == ppuPreRenderLine)
}

// sendNMI は NMI の線の状態（VBlank かつ NMI 有効）を CPU へ伝える。
func (p *ppu) sendNMI() {
	p.bus.sendNMI(p.ctrl.nmiEnabled() && p.status.vblank)
}

// run は dots ドット進める。ポストレンダーラインに入ったら（1フレームに1回）true を返す。
// OAMDMA などで dots が大きいと、1回の呼び出しの中でポストレンダーラインを通り過ぎることがあるので、
// ループの中で見る。
func (p *ppu) run(dots int) bool {
	frameReady := false
	for range dots {
		p.step()
		p.nextDot()

		if p.scanline == ppuPostRenderLine && !p.rendered {
			p.rendered = true
			frameReady = true
		}
	}
	return frameReady
}

// step は今のドットの処理をする。
//
// 次の仕様にしたがって更新する（docs/spec/nes/ppu.md）
// https://www.nesdev.org/wiki/PPU_rendering
func (p *ppu) step() {
	if p.spriteZeroHitPending {
		p.spriteZeroHitPending = false
		p.status.spriteZeroHit = true
	}

	renderingEnabled := p.mask.renderingEnabled()
	visibleLine := p.scanline < screenHeight
	preRenderLine := p.scanline == ppuPreRenderLine
	renderLine := visibleLine || preRenderLine
	visibleDot := p.dot >= 1 && p.dot <= screenWidth
	prefetchDot := p.dot >= ppuDotPrefetchFirst && p.dot <= ppuDotPrefetchLast

	if visibleLine && visibleDot {
		if renderingEnabled {
			p.renderPixel()
		} else {
			// 描画が無効なときは背景色を出す。v がパレットを指していれば、その色を出す
			addr := uint16(paletteBase)
			if v := p.scroll.vramAddress(); v >= paletteBase {
				addr = v
			}
			p.setPixel(int(p.dot)-1, int(p.scanline), p.bus.readPPU(addr))
		}
	}

	if renderLine {
		p.stepSprites(renderingEnabled, visibleLine, visibleDot)
	}

	if renderingEnabled && renderLine {
		if visibleDot || prefetchDot {
			p.bg.shift()
			p.fetchBackground()
		}

		if p.dot == ppuDotIncrementVertical {
			p.scroll.incrementVertical()
		}
		if p.dot == ppuDotCopyHorizontal {
			p.scroll.copyHorizontal()
		}
		if preRenderLine && p.dot >= ppuDotCopyVerticalFirst && p.dot <= ppuDotCopyVerticalLast {
			p.scroll.copyVertical()
		}
		if p.dot >= ppuDotOAMAddrResetFirst && p.dot <= ppuDotOAMAddrResetLast {
			p.oamAddr = 0
		}
	}

	p.eval.tick()

	if p.scanline == ppuVBlankLine && p.dot == 1 {
		if p.vblankSuppressed {
			p.vblankSuppressed = false
		} else {
			p.status.vblank = true
			p.sendNMI()
		}
	}

	if preRenderLine && p.dot == 1 {
		p.decayIOLatch()
		p.ignoreWrites = false
		p.status.vblank = false
		p.status.spriteZeroHit = false
		p.status.spriteOverflow = false
		p.rendered = false
		p.sendNMI()
	}
}

// stepSprites は可視ラインとプリレンダーラインで、スプライトの回路を 1 ドットぶん進める。
func (p *ppu) stepSprites(renderingEnabled, visibleLine, visibleDot bool) {
	if visibleDot {
		// 描いたドットのぶん、X のカウンタかシフトレジスタを進める
		p.sprites.shift(renderingEnabled)
	}

	switch {
	case p.dot >= ppuDotSpriteFetchFirst && p.dot <= ppuDotSpriteFetchLast:
		// このラインの評価でスプライト0が見つかったかを、次のラインへ渡す（プリレンダーラインでは前の評価のまま）。
		// 描画が無効でも渡す（TriCNES の PPU_Render_SpriteEvaluation と同じ）
		p.sprites.zero = p.eval.zeroFound
		if renderingEnabled {
			p.sprites.fetch(&p.eval, p.dot, p.scanline, p.ctrl.spriteHeight(), p.ctrl.spritePatternTable(), p.bus.readPPU)
		}
	case visibleDot:
		// プリレンダーラインではスプライト評価をしない
		if renderingEnabled && visibleLine {
			p.evaluateSprites()
		}
	case renderingEnabled:
		// dot 0 と 321〜340
		p.eval.idle()
	}

	switch p.dot {
	case ppuDotSecondaryResetBeforeEvaluation, ppuDotSecondaryResetBeforeFetch, ppuDotSecondaryResetBeforeClear:
		if renderingEnabled {
			p.eval.scheduleReset()
		}
	}
	if p.dot == ppuDotSpriteCounterHalt && !renderingEnabled {
		p.sprites.haltCounters()
	}
}

// evaluateSprites は描画中の可視ラインの dot 1〜256 で、スプライト評価を 1 ドットぶん進める。
func (p *ppu) evaluateSprites() {
	switch {
	case p.dot <= ppuDotSecondaryOAMClearLast:
		p.eval.clearSecondary(p.dot)
	case p.dot%2 == 1:
		if p.dot == ppuDotSpriteEvaluationFirst {
			p.eval.start()
		}
		p.eval.read(&p.oam, p.oamAddr)
	default:
		next, overflow := p.eval.check(p.oamAddr, p.dot, p.scanline, p.ctrl.spriteHeight())
		p.oamAddr = next
		if overflow {
			p.status.spriteOverflow = true
		}
	}
}

// fetchBackground は 8 ドット周期の BG のタイル取得をする。
func (p *ppu) fetchBackground() {
	switch p.dot % 8 {
	case 1:
		p.bg.nextTile = p.bus.readPPU(p.scroll.tileAddress())
	case 3:
		attr := p.bus.readPPU(p.scroll.attributeAddress())
		p.bg.nextAttribute = (attr >> p.scroll.attributeShift()) & 0x03
	case 5:
		p.bg.nextPatternL = p.bus.readPPU(p.scroll.patternAddress(p.ctrl.bgPatternTable(), p.bg.nextTile))
	case 7:
		p.bg.nextPatternH = p.bus.readPPU(p.scroll.patternAddress(p.ctrl.bgPatternTable(), p.bg.nextTile) | 0x0008)
	case 0:
		p.bg.load()
		p.scroll.incrementHorizontal()
	}
}

// renderPixel は今のドット（x = dot - 1）の色を決める。
func (p *ppu) renderPixel() {
	x := int(p.dot) - 1
	y := int(p.scanline)

	var bgPalette, bgPixel byte
	if p.mask.bgEnabled() && (x >= 8 || p.mask.bgLeftEnabled()) {
		bgPalette, bgPixel = p.bg.pixel(p.scroll.x)
	}

	var spPalette, spPixel byte
	var behind, isZero bool
	if p.mask.spriteEnabled() && (x >= 8 || p.mask.spriteLeftEnabled()) {
		spPalette, spPixel, behind, isZero = p.sprites.pixel()
	}

	// スプライト0ヒット: 0 番のスプライトと BG の不透明なドットが重なった（X = 255 は除く）
	if isZero && bgPixel != 0 && spPixel != 0 && x != 255 {
		// フラグが立つのは次のドット
		p.spriteZeroHitPending = true
	}

	// パレットのアドレス（$3F00 からのオフセット）
	var paletteAddr byte
	switch {
	case bgPixel == 0 && spPixel == 0:
		paletteAddr = 0
	case bgPixel == 0 || (spPixel != 0 && !behind):
		paletteAddr = 0x10 | spPalette<<2 | spPixel
	default:
		paletteAddr = bgPalette<<2 | bgPixel
	}

	p.setPixel(x, y, p.bus.readPPU(paletteBase|uint16(paletteAddr)))
}

// setPixel は (x, y) のドットを、パレットに書く値 c（$00〜$3F）が表す色にする。
// PPUMASK のグレースケールが 1 なら、色を $30 と AND して灰色か白にする。
func (p *ppu) setPixel(x, y int, c byte) {
	c &= 0x3F
	if p.mask.grayscale() {
		c &= grayscaleMask
	}
	rgb := systemColors[c]
	i := p.frame.PixOffset(x, y)
	p.frame.Pix[i+0] = rgb[0]
	p.frame.Pix[i+1] = rgb[1]
	p.frame.Pix[i+2] = rgb[2]
	p.frame.Pix[i+3] = 0xFF
}

// nextDot は dot・scanline を1つ進める。
func (p *ppu) nextDot() {
	// 描画が有効なとき、奇数フレームはプリレンダーラインの dot 339 の次が (0, 0) になる
	if p.scanline == ppuPreRenderLine && p.dot == ppuDotOddFrameSkip && p.oddFrame && p.mask.renderingEnabled() {
		p.dot = ppuDotsPerLine - 1
	}

	p.dot++
	if p.dot < ppuDotsPerLine {
		return
	}
	p.dot = 0

	p.scanline++
	if p.scanline <= ppuPreRenderLine {
		return
	}
	p.scanline = 0
	p.oddFrame = !p.oddFrame
}
