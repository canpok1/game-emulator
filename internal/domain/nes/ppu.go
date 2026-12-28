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
	// ppuDotDummyNametableFirst は、ラインの終わりにネームテーブルを 2 回読む範囲（dot 337〜340）の最初
	ppuDotDummyNametableFirst = 337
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
	// paletteRAM はパレットの中身（$3F00〜$3F1F）を返す。$3F10・$3F14・$3F18・$3F1C は使わない（ミラー先の $3F00 などを読む）。
	paletteRAM() *[0x20]byte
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

	// maskPending は PPUMASK に書いた値で、maskDelay ドットあとに表示のビットを mask へ写す（ppu_mask.go）
	maskPending ppuMask
	maskDelay   byte
	// oamCorruption は描画中に描画を止めたことで起きる OAM の破損の、待っているもの（ppu_mask.go）
	oamCorruption oamCorruption

	readBuffer byte // PPUDATA の読み出しバッファ
	ioLatch    byte // I/O ラッチ（書き込み専用のレジスタを読んだときに返る値）
	// data は PPUDATA の読み書きの途中の状態
	data ppuDataAccess
	// vUpdateDelay は $2006 の 2 回目の書き込みから、t を v へ写すまでの残りドット数（0 なら写し終えた）
	vUpdateDelay byte
	// addressBus は PPU のアドレスバス（14 ビット）。下位 8 ビットのピンはデータと共用で、読んだ値が残る
	addressBus uint16
	// octalLatch はアドレスの下位 8 ビットを持つラッチ。読み書きはこの値を下位 8 ビットのアドレスとして使う
	octalLatch byte
	// busALE・busRead は、今のドットでアドレスをオクタルラッチに取るか・読むか（step の初めに決める）
	busALE  bool
	busRead bool
	// ioLatchDecay は I/O ラッチのビットごとの、0 に消えるまでの残りフレーム数。ビットを入れ直すと ioLatchDecayFrames に戻る
	ioLatchDecay [8]uint8

	rendered bool // このフレームの画面をもう返したか

	// hidden は、いま描いているフレームの画面を使わないか（machine.Input.SkipFrame）。true なら色を決めるのを省く（ppu_hidden.go）
	hidden bool

	// deferredDots は進めるのを先送りしているドット数。deferLimit 以上になったら計算する（advance）。
	// deferLimit は次に CPU へ知らせるドットまでの残りで、計算を進めたぶん減る。CPU の読み書きの合間は、いつも deferredDots < deferLimit
	deferredDots int
	deferLimit   int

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
	p.catchUp()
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
		// OAMDATA: 読んでも OAMADDR は増えない。描画中の可視ラインでは、スプライトの回路が使っている値が読める。
		// ここで返すのは読み出しの途中の値で、バスが読み出しの終わりの値に置き換える（latchOAMData）
		if p.oamDataFromSpriteCircuit() {
			data = p.eval.buffer
		} else {
			data = p.oam[p.oamAddr]
		}
	case 7:
		// PPUDATA: 読み出しバッファの値を返し、数ドットあとに v の位置を読んでバッファに入れる（dataAccess）。
		// パレットはすぐに返す（上位2ビットはオープンバス）。バッファにはパレットの「下」のネームテーブルの値が入る
		data = p.readBuffer
		if vramAddr := p.scroll.vramAddress(); vramAddr >= paletteBase {
			v := p.bus.readPPU(vramAddr)
			if p.mask.grayscale() {
				// グレースケールのときは、色と同じく下位 4 ビットを 0 にして返す
				v &= grayscaleMask
			}
			data = (v & 0x3F) | (p.ioLatch & 0xC0)
			latchMask = 0x3F
		}
		startDataAccess(&p.data.read)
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
// 終わりは始めの約 1.9 ドットあとで、呼ぶ時点（CPU のサイクルの終わり）の 1 ドット先なので、次のドットの初めに
// 変わるフラグ（スプライト0ヒットが立つ、プリレンダーラインの dot 1 で下りる）はその値にする。
// スプライトオーバーフローが次のドットで立つことは見ていない。
func (p *ppu) latchSpriteFlags(data byte) byte {
	p.catchUp()
	const spriteFlags = 0x60
	st := p.status
	if p.spriteZeroHitPending {
		st.spriteZeroHit = true
	}
	if p.scanline == ppuPreRenderLine && p.dot == 1 {
		st.spriteZeroHit, st.spriteOverflow = false, false
	}
	data = data&^spriteFlags | st.toByte()&spriteFlags
	p.ioLatch = p.ioLatch&^spriteFlags | data&spriteFlags
	return data
}

// latchOAMData は、CPU の読み出しサイクルの終わり（PPU が 3 ドット進んだあと）に、readRegister で読んだ OAMDATA の値 data を置き換える。
// 描画中の可視ラインでは、そのときスプライトの回路が使っている値にして、I/O ラッチにも入れる（減衰のカウンタは readRegister が戻し済み）。
// それ以外は data のまま。AccuracyCoin の $2004 Stress Test のコメント「it's the value at the end of the read that we care about」に合わせ、
// latchSpriteFlags と違って次のドットの値は先取りしない（先取りすると 341 ドットぶんの読み出しが 1 ドット遅い値になる）
func (p *ppu) latchOAMData(data byte) byte {
	p.catchUp()
	if p.oamDataFromSpriteCircuit() {
		data = p.eval.buffer
		p.ioLatch = data
	}
	return data
}

// oamDataFromSpriteCircuit は、OAMDATA の読み出しが OAM ではなくスプライトの回路が使っている値を返すか（描画中の可視ライン）。
func (p *ppu) oamDataFromSpriteCircuit() bool {
	return p.mask.renderingEnabled() && p.scanline < screenHeight
}

// writeRegister は $2000〜$3FFF に書く。
func (p *ppu) writeRegister(addr uint16, data byte) {
	p.catchUp()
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
		p.writeMask(data)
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
		second := p.scroll.w == 1
		v := p.scroll.v
		p.scroll.writeAddr(data)
		if second {
			// t を v へ写すのは数ドットあと
			p.scroll.v = v
			p.vUpdateDelay = ppuVUpdateDots
		}
	case 7:
		// 数ドットあとに書く（dataAccess）
		startDataAccess(&p.data.write)
		p.data.value = data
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

// step は今のドットの処理をする。
//
// 次の仕様にしたがって更新する（docs/spec/nes/ppu.md）
// https://www.nesdev.org/wiki/PPU_rendering
func (p *ppu) step() {
	p.stepMask()
	if p.spriteZeroHitPending {
		p.spriteZeroHitPending = false
		p.status.spriteZeroHit = true
	}

	renderingEnabled := p.mask.renderingEnabled()
	renderLine := p.scanline < screenHeight || p.scanline == ppuPreRenderLine

	p.drawDot(renderingEnabled)

	blank := !renderingEnabled || !renderLine
	access := p.startBusCycle(blank)

	if renderLine {
		p.stepSprites(renderingEnabled)
	}

	// このドットで coarse X と Y を進めたか（PPUDATA の読み書きで二重に進めない）
	var incrementedX, incrementedY bool
	if !blank {
		incrementedX, incrementedY = p.stepBackground()
	}

	p.stepDataAccess(access, blank, incrementedX, incrementedY)

	p.eval.tick()

	p.stepStatus()
}

// visibleDot は今のドットが描くドット（dot 1〜256）か。
func (p *ppu) visibleDot() bool {
	return p.dot >= 1 && p.dot <= screenWidth
}

// drawDot は可視ラインの dot 1〜256 で、今のドットの色を決める。
func (p *ppu) drawDot(renderingEnabled bool) {
	if p.scanline >= screenHeight || !p.visibleDot() {
		return
	}
	if renderingEnabled {
		p.renderPixel()
		return
	}
	// 描画が無効なときは背景色を出す。v がパレットを指していれば、その色を出す
	addr := uint16(paletteBase)
	if v := p.scroll.vramAddress(); v >= paletteBase {
		addr = v
	}
	p.setPixel(int(p.dot)-1, int(p.scanline), p.bus.readPPU(addr))
}

// startBusCycle はドットの初めに、$2006 で遅れて写す v を写し、このドットでアドレスを出すか・読むかを決めて、
// PPUDATA の読み書きのこのドットでする処理を返す。blank は描画中でない（PPU のバスを描画で使わない）か。
func (p *ppu) startBusCycle(blank bool) ppuDataStep {
	if p.vUpdateDelay > 0 {
		p.vUpdateDelay--
		if p.vUpdateDelay == 0 {
			p.scroll.v = p.scroll.t
			p.addressBus = p.scroll.v & 0x3FFF
		}
	}
	access := p.data.next()
	// 描画中は、奇数ドットでアドレスを出し（ALE）、偶数ドットで読む
	p.busALE = access.ale || (!blank && p.dot%2 == 1)
	p.busRead = access.read || (!blank && p.dot%2 == 0)
	if access.ale && !p.busRead {
		p.setAddressBus(p.scroll.v)
	}
	if p.busALE && p.busRead {
		// アドレスを取りながら読む（PPUDATA の読み書きと描画中の読み書きが重なった）と、バスに残った値をオクタルラッチに取る。
		// 同じドットで出すアドレスは、オクタルラッチに入らない（setAddressBus）
		p.octalLatch = byte(p.addressBus)
	}
	return access
}

// stepBackground は描画中（可視ラインとプリレンダーライン）に、BG のシフトと取得、v・OAMADDR の更新を 1 ドットぶん進める。
// このドットで coarse X と Y を進めたかを返す。
func (p *ppu) stepBackground() (incrementedX, incrementedY bool) {
	visibleDot := p.visibleDot()
	prefetchDot := p.dot >= ppuDotPrefetchFirst && p.dot <= ppuDotPrefetchLast
	preRenderLine := p.scanline == ppuPreRenderLine

	if visibleDot || p.dot == ppuDotSpriteFetchFirst || prefetchDot {
		// 描いたドットのぶんシフトする（dot 257 も 1 回シフトするが、次のラインまでに押し出される）
		p.bg.shift()
	}
	if visibleDot || p.dot >= ppuDotPrefetchFirst {
		p.fetchBackground()
	}
	if p.dot == 0 {
		// 読むドットなので、前のドットで読んだ値をオクタルラッチに取る（TriCNES の PPU_Render_ShiftRegistersAndBitPlanes_DummyNT）
		p.octalLatch = byte(p.addressBus)
		if !preRenderLine {
			// 最後に読んだタイル番号のパターンのアドレスを出す（使わない）
			p.setAddressBus(p.scroll.patternAddress(p.ctrl.bgPatternTable(), p.bg.nextTile))
		}
	}

	incrementedX = p.dot%8 == 0 && (visibleDot || p.dot >= ppuDotPrefetchFirst) && p.dot <= ppuDotPrefetchLast
	if p.dot == ppuDotIncrementVertical {
		p.scroll.incrementVertical()
		incrementedY = true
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
	return incrementedX, incrementedY
}

// stepStatus は VBlank の始まり（ライン 241 の dot 1）とプリレンダーラインの dot 1 で、PPUSTATUS のフラグと NMI の線を変える。
func (p *ppu) stepStatus() {
	if p.dot != 1 {
		return
	}
	switch p.scanline {
	case ppuVBlankLine:
		if p.vblankSuppressed {
			p.vblankSuppressed = false
			return
		}
		p.status.vblank = true
		p.sendNMI()
	case ppuPreRenderLine:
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
func (p *ppu) stepSprites(renderingEnabled bool) {
	visibleDot := p.visibleDot()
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
			p.fetchSprite()
		}
	case visibleDot:
		// プリレンダーラインではスプライト評価をしない
		if renderingEnabled && p.scanline < screenHeight {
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

// fetchSprite は dot 257〜320 で、スプライトの取得を 1 ドットぶん進める。
//
// PPU のアドレスバスは 8 ドットで、ネームテーブル・ネームテーブル・パターンの下位・上位の順にアドレスを出して読む
// （ネームテーブルは使わない。AccuracyCoin の $2007 Stress Test のコメント）。
func (p *ppu) fetchSprite() {
	height := p.ctrl.spriteHeight()
	step := (p.dot - ppuDotSpriteFetchFirst) % 8
	var addr uint16
	if step < 4 {
		addr = p.scroll.tileAddress()
	} else {
		plane := uint16(0)
		if step >= 6 {
			plane = 0x08
		}
		// 読むドットで求め直す（Y・タイル・属性はこの前のドットで読み終えている）
		addr = p.sprites.patternAddress(p.scanline, height, p.ctrl.spritePatternTable(), plane)
	}
	var data byte
	if step%2 == 0 {
		p.setAddressBus(addr)
	} else {
		data = p.readAddressBus(addr)
	}
	p.sprites.fetch(&p.eval, p.dot, p.scanline, height, data)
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

// fetchBackground は BG のタイルの取得を 1 ドットぶん進める（dot 1〜256 と 321〜340）。
//
// 読み出しは 2 ドットで 1 回。1 ドット目に PPU のアドレスバスにアドレスを出し、下位 8 ビットをオクタルラッチに取る。
// 2 ドット目に読む。読むアドレスは、上位 6 ビットがそのドットで求め直したアドレス、下位 8 ビットがオクタルラッチ
// （v がそのあいだに変わると、2 つが混ざったアドレスを読む）。8 ドットでネームテーブル・属性・パターンの下位・上位を読み、
// 最後に次のタイルとしてシフトレジスタに入れて coarse X を進める。dot 337〜340 はネームテーブルを 2 回読む（使わない）。
func (p *ppu) fetchBackground() {
	step := (p.dot - 1) % 8
	if p.dot >= ppuDotDummyNametableFirst {
		// ネームテーブル、ネームテーブルの順
		step = (p.dot - ppuDotDummyNametableFirst) % 2
	}
	addr := p.backgroundAddress(step)
	if step%2 == 0 {
		p.setAddressBus(addr)
		return
	}
	data := p.readAddressBus(addr)
	if p.dot >= ppuDotDummyNametableFirst {
		if step == 1 && p.dot < ppuDotDummyNametableFirst+2 {
			// 1 回目に読んだタイル番号は、dot 0 に出すパターンのアドレスに使う（2 回目は使わない）
			p.bg.nextTile = data
		}
		return
	}
	switch step {
	case 1:
		p.bg.nextTile = data
	case 3:
		p.bg.nextAttribute = (data >> p.scroll.attributeShift()) & 0x03
	case 5:
		p.bg.nextPatternL = data
	case 7:
		p.bg.nextPatternH = data
		p.bg.load()
		p.scroll.incrementHorizontal()
	}
}

// backgroundAddress は BG のタイルの取得の step（0〜7）で読むアドレス。
func (p *ppu) backgroundAddress(step uint16) uint16 {
	switch step / 2 {
	case 0:
		return p.scroll.tileAddress()
	case 1:
		return p.scroll.attributeAddress()
	case 2:
		return p.scroll.patternAddress(p.ctrl.bgPatternTable(), p.bg.nextTile)
	default:
		return p.scroll.patternAddress(p.ctrl.bgPatternTable(), p.bg.nextTile) | 0x0008
	}
}

// setAddressBus は PPU のアドレスバスに addr を出す。同じドットで読んでいなければ、下位 8 ビットをオクタルラッチに取る（ALE）。
func (p *ppu) setAddressBus(addr uint16) {
	p.addressBus = addr & 0x3FFF
	if !p.busRead {
		p.octalLatch = byte(addr)
	}
}

// stepDataAccess は PPUDATA の読み書きを 1 ドットぶん進める（アドレスを出すのは step の初め）。
//
// 読み書きするアドレスは、上位 6 ビットがアドレスバス、下位 8 ビットがオクタルラッチ。描画中に BG の取得と重なると、
// 取得のアドレスと混ざったアドレスを読み書きする（AccuracyCoin の ALE + Read のコメント、TriCNES の PPU_DATA_StateMachine）。
// 描画中は、読み書きのあとに v の coarse X と Y を同時に進める（そのドットで BG の取得が進めた分は二重に進めない）。
func (p *ppu) stepDataAccess(access ppuDataStep, blank, incrementedX, incrementedY bool) {
	addr := p.addressBus&0x3F00 | uint16(p.octalLatch)
	if access.write {
		p.bus.writePPU(addr, p.data.value)
	}
	if access.read {
		if blank && addr >= paletteBase {
			// パレットの「下」のネームテーブルを読む
			addr -= 0x1000
		}
		data := p.bus.readPPU(addr)
		p.readBuffer = data
		p.addressBus = p.addressBus&0x3F00 | uint16(data)
		if p.busALE {
			p.octalLatch = data
		}
	}
	if !access.increment {
		return
	}
	if blank {
		p.scroll.incrementV(p.ctrl)
		return
	}
	if !incrementedX {
		p.scroll.incrementHorizontal()
	}
	if !incrementedY {
		p.scroll.incrementVertical()
	}
}

// readAddressBus は、上位 6 ビットが addr、下位 8 ビットがオクタルラッチのアドレスを読む。
// 読んだ値はアドレスバスの下位 8 ビットに残る（アドレスとデータで同じピンを使う）。
func (p *ppu) readAddressBus(addr uint16) byte {
	data := p.bus.readPPU(addr&0x3F00 | uint16(p.octalLatch))
	p.addressBus = addr&0x3F00 | uint16(data)
	return data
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
	i := p.frame.PixOffset(x, y)
	copy(p.frame.Pix[i:i+4], systemRGBA[c][:])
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
