package gb

import (
	"image"
	"image/color"
	"math/bits"
)

// 仕様: docs/spec/gb/ppu.md

// 画面のレジスタのアドレス。
const (
	lcdcAddr = 0xFF40
	statAddr = 0xFF41
	scyAddr  = 0xFF42
	scxAddr  = 0xFF43
	lyAddr   = 0xFF44
	lycAddr  = 0xFF45
	bgpAddr  = 0xFF47
	obp0Addr = 0xFF48
	obp1Addr = 0xFF49
	wyAddr   = 0xFF4A
	wxAddr   = 0xFF4B
)

// LCDC のビット。
const (
	lcdcBGEnable     = 0x01 // 背景とウィンドウを出す
	lcdcBGTileMap    = 0x08 // 背景のタイルマップ（1 なら $9C00）
	lcdcTileData     = 0x10 // 背景とウィンドウのタイルデータ（1 なら $8000 方式）
	lcdcWindowEnable = 0x20 // ウィンドウを出す
	lcdcWindowMap    = 0x40 // ウィンドウのタイルマップ（1 なら $9C00）
	lcdcEnable       = 0x80 // LCD と PPU を動かす
)

// STAT のビット。
const (
	statMode0   = 0x08 // モード 0 を STAT 割り込みの条件にする
	statMode1   = 0x10 // モード 1 を STAT 割り込みの条件にする
	statMode2   = 0x20 // モード 2 を STAT 割り込みの条件にする
	statLYC     = 0x40 // LYC = LY を STAT 割り込みの条件にする
	statSelect  = statMode0 | statMode1 | statMode2 | statLYC
	statLYCFlag = 0x04 // LYC = LY（読むだけ）
	statUnused  = 0x80 // 使われていない。読むと 1
)

// PPU のモード（STAT の bit 1〜0）。
const (
	modeHBlank = 0
	modeVBlank = 1
	modeOAM    = 2
	modeDraw   = 3
)

const (
	// dotsPerLine は 1 ラインのドット数。
	dotsPerLine = 456
	// linesPerFrame は 1 フレームのライン数。
	linesPerFrame = 154
	// oamScanDots はモード 2 の長さ（ドット）。
	oamScanDots = 80
	// lastLine はいちばん最後のライン。LY は lyResetDots ドット目から 0 を返す。
	lastLine = 153
	// lyResetDots は、ライン 153 で LY が 0 を返すようになるドット。Pan Docs は「数ドット」とだけ書く。mooneye-test-suite に合わせた。
	lyResetDots = 4
	// earlyOAMDots・line0OAMDelay は、モード 2 に入る位置のずれ（ドット）。Pan Docs に無いので mooneye-test-suite に合わせた
	// （docs/spec/gb/ppu.md の「フレームのタイミング」）。
	earlyOAMDots  = 4
	line0OAMDelay = 4
	// windowXOffset は WX と画面の X の差（WX − 7 が画面上の位置）。
	windowXOffset = 7
	// firstFetchDots は、モード 3 の初めにフェッチャを止めるドット数。最初のタイルは 2 回取る（1 回目は捨てる）ので、
	// 1 回ぶん（6 ドット）待ってから取り始める。2 回ぶんの 12 ドットで、モード 3 は最短 172 ドットになる
	// （docs/spec/gb/ppu.md の「フレームのタイミング」）。
	firstFetchDots = 6
	// tileMapLow・tileMapHigh は VRAM の中のタイルマップの位置（$9800・$9C00）。
	tileMapLow  = 0x1800
	tileMapHigh = 0x1C00
	// tileDataSigned は $8800 方式の基点（$9000）の VRAM の中の位置。
	tileDataSigned = 0x1000
	// bgFIFOSize は背景の FIFO の大きさ。
	bgFIFOSize = 16
	// tileWidth はタイルの幅（画素）。フェッチャは 1 回で 1 タイルの 1 行（8 画素）を FIFO へ入れる。
	tileWidth = 8
	// tileMapWidth はタイルマップの幅（タイル）。
	tileMapWidth = 32
	// tileBytes は 1 タイルのバイト数（1 行 2 バイト × 8 行）。
	tileBytes = 16
)

// フェッチャの手順（fetcher.step）。
const (
	fetchTileNumber = iota // タイル番号を取る
	fetchDataLow           // タイルデータの下位を取る
	fetchDataHigh          // タイルデータの上位を取る
	fetchPush              // 背景の FIFO が空なら 8 画素を入れる（空くまで毎ドット試す）
)

// fetchStepDots は、フェッチャの「タイル番号」「下位」「上位」の 1 手順のドット数。
const fetchStepDots = 2

// shades は階調 0〜3 の色。dmg-acid2・mealybug-tearoom-tests の参照画像と同じ RGB のグレー（$FF・$AA・$55・$00）。
var shades = [4]color.RGBA{
	{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF},
	{R: 0xAA, G: 0xAA, B: 0xAA, A: 0xFF},
	{R: 0x55, G: 0x55, B: 0x55, A: 0xFF},
	{R: 0x00, G: 0x00, B: 0x00, A: 0xFF},
}

// fetcher は背景とウィンドウのタイルを取りに行く仕組み（docs/spec/gb/ppu.md の「画素の作り方」）。
// 「タイル番号」「下位」「上位」がそれぞれ 2 ドット、そのあと背景の FIFO が空になったら 8 画素を入れる。
type fetcher struct {
	step   int  // 手順（fetchTileNumber など）
	dots   int  // いまの手順で進めたドット数
	tileX  int  // 何枚目のタイルか（背景ではスクロールを足す前、ウィンドウではウィンドウの中の位置）
	window bool // ウィンドウのタイルを取る
	tile   byte
	attr   byte // 背景マップの属性（GBC だけ。白黒の GB では 0）
	row    int  // タイルの中の行（0〜7。上下反転したあと）
	lo, hi byte
}

// ppu は画面。1 ドットずつ（tick）進める。
type ppu struct {
	// vram は VRAM。白黒の GB は先頭の 1 バンク（8KB）だけを使う。GBC は 2 バンク（16KB）で、CPU から見えるバンクを vbk で選ぶ
	vram [vramSizeCGB]byte
	vbk  byte // VRAM のバンク（GBC の VBK の bit 0）
	// bgPalette・objPalette は GBC の背景・スプライトのカラーパレット（白黒の GB では使わない）
	bgPalette, objPalette colorPalette
	oam                   [unusableStart - oamStart]byte

	lcdc, stat, scy, scx, lyc, bgp, obp0, obp1, wy, wx byte

	line int  // いまのライン（0〜153）
	dot  int  // ラインの中のドット（0〜455）
	ly   byte // LY で見える値（ライン 153 は途中から 0）
	mode byte

	statLine bool // STAT 割り込みの線
	// lycEqual は LYC = LY の比べた結果（STAT の bit 2）。PPU が動いているときだけ比べ直し、止まっているあいだは前の値のまま
	lycEqual bool

	// ウィンドウ
	// windowY はフレームの中の Y 条件。ラインの初め（LCD を入れたときも）に WY = LY なら真になり、VBlank で偽に戻る
	windowY      bool
	windowLine   int  // ウィンドウのライン番号（ウィンドウを描いたラインでだけ 1 増える）
	windowActive bool // このラインでウィンドウに切り替えた

	// モード 3
	x       int              // 次に出す画素の画面上の X
	discard int              // ラインの初めに捨てる画素の数（SCX % 8）
	stall   int              // 画素を出すのもタイルの取得も止めるドット数（ラインの初めの取得・スプライトの取り込み）
	bg      [bgFIFOSize]byte // 背景の FIFO。画素は色番号と、GBC ではパレットの番号と優先（bgPixelColor など）
	bgHead  int
	bgLen   int
	fetch   fetcher

	// スプライト
	objs    []lineObj           // モード 2 で選んだ、いまのラインのスプライト
	objFIFO [tileWidth]objPixel // スプライト用の FIFO。[0] が次に出す画素
	// objTile・objTileWindow・objTileUsed は、スプライトが背景の取得の終わりを待ったタイル（同じタイルでは 2 回待たない）
	objTile       int
	objTileWindow bool
	objTileUsed   bool
	// dmaActive は OAM DMA の転送中。バスが PPU を進める前に毎 M サイクル入れる
	dmaActive bool
	// oamBlocked は、このラインのモード 2 のあいだに OAM DMA が動いていた（OAM を正しく読めないので、スプライトを選ばない）
	oamBlocked bool
	// frozenAccess は、GBC で CPU が STOP や速さの切り替えで止まっているあいだ、画面が VRAM・OAM を使えるか（accessAll・accessNoOAM・accessNone。freezeAccess）
	frozenAccess byte

	frame *image.RGBA
	// hideFrame は、LCD を入れた最初のフレームを画面に出さないこと
	hideFrame  bool
	frameReady bool // VBlank に入った（1 フレーム描き終えた）
	// hblankStarted は、ライン 0〜143 でモード 3 を終えて HBlank に入った（GBC の HDMA に知らせる）。バスが毎 M サイクル見て下ろす
	hblankStarted bool
	// firstLine は、LCD を入れた直後のライン 0 のモード 3 の前。このあいだはモード 2 に入らずモード 0 のまま
	firstLine bool

	// model は動かしているハードの種類（白黒の GB か GBC か）
	model model
	intr  *interrupts
}

// 電源投入（起動 ROM のあと）の画面のレジスタ（docs/spec/gb/memory-map.md の「電源投入時の I/O レジスタ」）。
const (
	powerOnLCDC = 0x91
	powerOnSTAT = 0x00 // 割り込みの条件は選ばない（読むと $85: ライン 153 の LY = 0、LYC = LY、モード 1）
	powerOnBGP  = 0xFC
	// powerOnDot は電源投入時のライン 153 の中の位置。STAT が $85（LY = 0 のモード 1）になる位置のうち、Pan Docs に決まりが無いので途中にした
	powerOnDot = 100
)

// newPPU は起動 ROM が終わった直後の PPU を作る。
func newPPU(intr *interrupts, m model) *ppu {
	p := &ppu{
		model: m, bgPalette: newBGPalette(),
		lcdc: powerOnLCDC, stat: powerOnSTAT, bgp: powerOnBGP,
		line: lastLine, dot: powerOnDot, mode: modeVBlank,
		frame: image.NewRGBA(image.Rect(0, 0, screenWidth, screenHeight)),
		intr:  intr,
	}
	p.updateLY()
	p.lycEqual = p.ly == p.lyc
	p.statLine = p.statCondition(p.stat)
	p.clearFrame()
	return p
}

// tick は 1 ドット進める。
func (p *ppu) tick() {
	if p.lcdc&lcdcEnable == 0 {
		return
	}
	if p.mode == modeOAM && p.dmaActive {
		p.oamBlocked = true
	}
	if p.mode == modeDraw {
		p.drawDot()
	}
	p.dot++
	if p.dot == dotsPerLine {
		p.dot = 0
		p.nextLine()
	}
	if p.line < screenHeight && p.dot == 0 && p.line == int(p.wy) {
		p.windowY = true
	}
	switch {
	case p.line < screenHeight-1 && p.dot == dotsPerLine-earlyOAMDots:
		// 次のライン（1〜143）のモード 2 は、いまのライン（0〜142）の終わりの earlyOAMDots ドット前から始まる
		p.mode = modeOAM
	case p.line == 0 && p.dot == line0OAMDelay && !p.firstLine:
		// ライン 0 のモード 2 は、ラインが始まって line0OAMDelay ドットあとから（それまでモード 1 のまま）
		p.mode = modeOAM
	case p.line < screenHeight && p.dot == oamScanDots:
		p.firstLine = false
		p.startDraw()
	}
	p.compareLine()
}

// compareLine は、進めたあとの位置から LY・LYC = LY の結果・STAT 割り込みの線を決め直す。
func (p *ppu) compareLine() {
	p.updateLY()
	p.lycEqual = p.ly == p.lyc
	p.updateSTAT(p.stat)
}

// nextLine は次のラインへ進む。144 で VBlank に入り、153 のあとは 0 に戻る。
func (p *ppu) nextLine() {
	if p.windowActive {
		p.windowLine++
	}
	p.windowActive = false
	p.line++
	switch p.line {
	case screenHeight:
		p.mode = modeVBlank
		p.intr.request(intVBlank)
		p.windowY = false
		p.windowLine = 0
		if p.hideFrame {
			p.hideFrame = false
			p.clearFrame()
		}
		p.frameReady = true
	case linesPerFrame:
		p.line = 0
	}
}

// updateLY は LY で見える値を決める。ライン 153 は lyResetDots ドット目から 0。
func (p *ppu) updateLY() {
	p.ly = byte(p.line)
	if p.line == lastLine && p.dot >= lyResetDots {
		p.ly = 0
	}
}

// statCondition は、STAT で選んだ条件 sel のうち、いま成り立っているものがあるか（STAT 割り込みの線）を返す。
func (p *ppu) statCondition(sel byte) bool {
	switch {
	case sel&statLYC != 0 && p.lycEqual:
		return true
	case sel&statMode0 != 0 && p.mode == modeHBlank:
		return true
	case sel&statMode1 != 0 && p.mode == modeVBlank:
		return true
	case sel&statMode2 != 0 && p.mode == modeOAM:
		return true
	case sel&statMode2 != 0 && p.line == screenHeight && p.dot == 0:
		// DMG では、ライン 144 に入るとき（VBlank 割り込みと同じとき）にもモード 2 の条件が成り立つ
		return true
	}
	return false
}

// updateSTAT は、条件 sel で STAT 割り込みの線を決め直し、0 から 1 になったら STAT 割り込みを要求する。
// PPU が止まっているあいだは決め直さない（線は止めたときのまま）。
func (p *ppu) updateSTAT(sel byte) {
	if p.lcdc&lcdcEnable == 0 {
		return
	}
	line := p.statCondition(sel)
	if line && !p.statLine {
		p.intr.request(intSTAT)
	}
	p.statLine = line
}

// startDraw はモード 3 を始める。FIFO を空にし、最初のタイルの取得から始める。
func (p *ppu) startDraw() {
	p.mode = modeDraw
	p.x = 0
	p.discard = int(p.scx & 7)
	p.stall = firstFetchDots
	p.bgHead, p.bgLen = 0, 0
	p.fetch = fetcher{}
	p.objFIFO = [tileWidth]objPixel{}
	p.objTileUsed = false
	p.scanOAM()
	p.oamBlocked = false
	if p.wx < windowXOffset {
		p.checkWindow()
	}
}

// drawDot はモード 3 を 1 ドット進める。画素を 1 つ出し（出せれば）、タイルの取得を進める。160 画素を出したらモード 0 に入る。
func (p *ppu) drawDot() {
	// WX が 7 以上なら、背景の SCX % 8 を捨て終えたあと、画面の X が WX − 7 の画素を出す前に切り替える
	if p.wx >= windowXOffset && p.discard == 0 && p.x+windowXOffset == int(p.wx) {
		p.checkWindow()
	}
	if p.stall == 0 && p.discard == 0 && p.bgLen > 0 {
		// スプライトを取り込むあいだ、画素を出すのも背景の取得も止まる
		p.stall = p.fetchObjs()
	}
	if p.stall > 0 {
		p.stall--
		return
	}
	if p.bgLen > 0 {
		p.outputPixel()
	}
	p.fetchDot()
	if p.x == screenWidth {
		p.mode = modeHBlank
		p.hblankStarted = true
	}
}

// checkWindow は、ウィンドウに切り替える条件が成り立てば、背景の FIFO を空にしてウィンドウのタイルの取得から始め直す。
// 条件は、Y 条件（windowY）・LCDC の bit 5 と bit 0（白黒の GB では bit 0 が 0 なら背景もウィンドウも出さない。GBC では bit 0 はスプライトとの優先にだけ効くので見ない）・WX が 166 以下。
// WX = 166 のときの DMG の不具合（画面全体に広がり 1 ライン下にずれる）は入れていない。
func (p *ppu) checkWindow() {
	if p.windowActive || !p.windowY || p.lcdc&lcdcWindowEnable == 0 || (p.model != modelCGB && p.lcdc&lcdcBGEnable == 0) ||
		int(p.wx) >= screenWidth+windowXOffset {
		return
	}
	p.windowActive = true
	p.bgHead, p.bgLen = 0, 0
	p.fetch = fetcher{window: true}
	switch {
	case p.wx >= windowXOffset:
		// 背景の SCX % 8 を捨て終えてから切り替わるので、ウィンドウの画素は捨てない
		p.discard = 0
	case p.wx > 0:
		// 画面の左端より左から始まるウィンドウは、はみ出したぶんを捨てる
		p.discard = windowXOffset - int(p.wx)
	default:
		// WX = 0 は SCX % 8 を捨てる前に切り替わるので、ウィンドウが SCX % 8 画素左にずれる（discard はそのまま）
	}
}

// outputPixel は背景の FIFO から 1 画素取り出し、画面に描く。ラインの初めの SCX % 8 画素は捨てる。
func (p *ppu) outputPixel() {
	c := p.bg[p.bgHead]
	p.bgHead = (p.bgHead + 1) % bgFIFOSize
	p.bgLen--
	if p.discard > 0 {
		p.discard--
		return
	}
	obj := p.popObj()
	if !p.hideFrame {
		p.frame.SetRGBA(p.x, p.line, p.frozenPixel(c, obj))
	}
	p.x++
}

// pixel は背景の画素 bg とスプライトの画素 obj を重ねた画面の色を返す。GBC は cgbPixel。
func (p *ppu) pixel(c byte, obj objPixel) color.RGBA {
	if p.model == modelCGB {
		return p.cgbPixel(c, obj)
	}
	// BGP・OBP は色番号 n の階調を bit 2n+1〜2n に持つ。
	// LCDC の bit 0 が 0 なら、背景もウィンドウも BGP に関係なく白。スプライトとの優先では色番号 0 として扱う
	shade := (p.bgp >> (c * 2)) & 3
	if p.lcdc&lcdcBGEnable == 0 {
		c, shade = 0, 0
	}
	if obj.color != 0 && p.lcdc&lcdcOBJEnable != 0 && (!obj.priority || c == 0) {
		shade = (obj.palette >> (obj.color * 2)) & 3
	}
	return shades[shade]
}

// fetchDot はタイルの取得を 1 ドット進める。
func (p *ppu) fetchDot() {
	f := &p.fetch
	if f.step != fetchPush {
		f.dots++
		if f.dots < fetchStepDots {
			return
		}
		f.dots = 0
		switch f.step {
		case fetchTileNumber:
			p.fetchTile()
		case fetchDataLow:
			f.lo = p.vram[p.tileDataAddr()]
		case fetchDataHigh:
			f.hi = p.vram[p.tileDataAddr()+1]
		}
		f.step++
		if f.step != fetchPush {
			return
		}
		// 上位を取ったドットでも入れられる
	}
	if p.bgLen > 0 {
		return
	}
	// GBC では属性のパレットの番号と優先を画素と一緒に入れる（白黒の GB では属性は 0）
	attr := ((f.attr & bgAttrPalette) << bgPixelPaletteShift) | (f.attr & bgAttrPriority)
	// 左端の画素は bit 7（左右反転なら bit 0）。色番号は上位のビットが bit 1、下位のビットが bit 0
	lo, hi := f.lo, f.hi
	if f.attr&bgAttrXFlip != 0 {
		lo, hi = bits.Reverse8(lo), bits.Reverse8(hi)
	}
	p.pushTile(lo, hi, attr)
	f.tileX++
	f.step = fetchTileNumber
}

// fetchTile はタイルマップからタイル番号を取り、タイルの中の行を決める。
func (p *ppu) fetchTile() {
	f := &p.fetch
	var tileMap, x, y int
	if f.window {
		tileMap = tileMapLow
		if p.lcdc&lcdcWindowMap != 0 {
			tileMap = tileMapHigh
		}
		x = f.tileX % tileMapWidth
		y = p.windowLine
	} else {
		tileMap = tileMapLow
		if p.lcdc&lcdcBGTileMap != 0 {
			tileMap = tileMapHigh
		}
		// 256×256 の背景の右端・下端を超えたら折り返す
		x = (int(p.scx)/tileWidth + f.tileX) % tileMapWidth
		y = (p.line + int(p.scy)) % 256
	}
	mapOffset := tileMap + y/tileWidth*tileMapWidth + x // VRAM バンク 0 の中の位置
	f.tile = p.vram[mapOffset]
	f.attr = p.fetchAttr(mapOffset)
	f.row = y % tileWidth
	if f.attr&bgAttrYFlip != 0 {
		f.row = tileWidth - 1 - f.row
	}
}

// tileDataAddr は、取得中のタイルのいまの行の下位バイトの VRAM の中の位置を返す（LCDC の bit 4 で $8000 方式か $8800 方式）。
// GBC で属性のタイルのバンクが 1 なら、VRAM バンク 1 の位置。
func (p *ppu) tileDataAddr() int {
	f := &p.fetch
	bank := 0
	if f.attr&bgAttrBank != 0 {
		bank = vramBankSize
	}
	if p.lcdc&lcdcTileData != 0 {
		return bank + int(f.tile)*tileBytes + f.row*2
	}
	return bank + tileDataSigned + int(int8(f.tile))*tileBytes + f.row*2
}

// clearFrame は画面を白（階調 0 の色）で埋める。
func (p *ppu) clearFrame() {
	for y := range screenHeight {
		for x := range screenWidth {
			p.frame.SetRGBA(x, y, shades[0])
		}
	}
}

// read は画面のレジスタ addr を読む。
func (p *ppu) read(addr uint16) byte {
	switch addr {
	case lcdcAddr:
		return p.lcdc
	case statAddr:
		v := statUnused | p.stat | p.mode
		if p.lcdc&lcdcEnable == 0 {
			// PPU が止まっているときのモードは 0
			v &^= modeDraw
		}
		if p.lycEqual {
			v |= statLYCFlag
		}
		return v
	case scyAddr:
		return p.scy
	case scxAddr:
		return p.scx
	case lyAddr:
		return p.ly
	case lycAddr:
		return p.lyc
	case bgpAddr:
		return p.bgp
	case obp0Addr:
		return p.obp0
	case obp1Addr:
		return p.obp1
	case wyAddr:
		return p.wy
	case wxAddr:
		return p.wx
	default:
		return openBus
	}
}

// write は画面のレジスタ addr に書く。LY は読むだけ。
func (p *ppu) write(addr uint16, v byte) {
	switch addr {
	case lcdcAddr:
		p.writeLCDC(v)
	case statAddr:
		p.stat = v & statSelect
		// DMG の不具合: 書いた M サイクルはすべての条件を選んだ状態になる
		p.updateSTAT(statSelect)
	case scyAddr:
		p.scy = v
	case scxAddr:
		p.scx = v
	case lycAddr:
		p.lyc = v
		if p.lcdc&lcdcEnable != 0 {
			p.lycEqual = p.ly == p.lyc
			p.updateSTAT(p.stat)
		}
	case bgpAddr:
		p.bgp = v
	case obp0Addr:
		p.obp0 = v
	case obp1Addr:
		p.obp1 = v
	case wyAddr:
		p.wy = v
	case wxAddr:
		p.wx = v
	}
}

// writeLCDC は LCDC に書く。bit 7 を 0 にすると PPU を止め（LY = 0、モード 0）、1 に戻すとライン 0 から描き始める。
// 止めているあいだ、LYC = LY の結果と STAT 割り込みの線は止めたときのまま（入れ直したときに比べ直す）。
// 入れ直した最初のフレームは画面に出さない。
func (p *ppu) writeLCDC(v byte) {
	was := p.lcdc&lcdcEnable != 0
	p.lcdc = v
	switch now := v&lcdcEnable != 0; {
	case was && !now:
		p.line, p.dot, p.mode = 0, 0, modeHBlank
		p.updateLY()
		p.windowY, p.windowLine, p.windowActive = false, 0, false
		p.oamBlocked = false
		p.clearFrame()
	case !was && now:
		p.line, p.dot, p.mode = 0, 0, modeHBlank
		p.firstLine = true
		p.updateLY()
		p.windowY = p.wy == 0
		p.hideFrame = true
		p.lycEqual = p.ly == p.lyc
		p.updateSTAT(p.stat)
	}
}

// cpuCanAccessVRAM は CPU が VRAM を使えるか（モード 3 のあいだは使えない）。
func (p *ppu) cpuCanAccessVRAM() bool {
	return p.lcdc&lcdcEnable == 0 || p.mode != modeDraw
}

// cpuCanAccessOAM は CPU が OAM を使えるか（モード 2・3 のあいだは使えない）。
func (p *ppu) cpuCanAccessOAM() bool {
	return p.lcdc&lcdcEnable == 0 || (p.mode != modeOAM && p.mode != modeDraw)
}
