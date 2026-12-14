package gb

// 仕様: docs/spec/gb/ppu.md の「OAM」「1 ラインに出すスプライトの選び方」「重なったときの優先」「画素の作り方（Pixel FIFO）」

const (
	// lcdcOBJEnable・lcdcOBJSize は LCDC のスプライトのビット（出す・8×16 にする）。
	lcdcOBJEnable = 0x02
	lcdcOBJSize   = 0x04
	// objsPerLine は 1 ラインに出せるスプライトの数。
	objsPerLine = 10
	// objCount は OAM のスプライトの数。
	objCount = 40
	// objBytes は OAM の 1 スプライトのバイト数。
	objBytes = 4
	// objYOffset・objXOffset は、OAM の Y・X と画面の座標の差。
	objYOffset = 16
	objXOffset = 8
	// objFetchDots はスプライトのタイルを取る 6 ドット（docs/spec/gb/ppu.md の「画素の作り方（Pixel FIFO）」）。
	objFetchDots = 6
	// objBGWaitSubtract は、背景の取得の終わりを待つドット数の計算（タイルで右にある画素の数 − 2）で引く 2。
	objBGWaitSubtract = 2
	// objX0Dots は、OAM の X が 0 のスプライト（左に全部はみ出す）で止まるドット数。背景の取得を待つぶんを含めて 11 で、SCX によらない。
	objX0Dots = 11
	// bgSizeDots は背景の幅（256 ドット）。
	bgSizeDots = tileMapWidth * tileWidth
)

// スプライトの属性（OAM のバイト 3）。
const (
	objAttrCGBPalette = 0x07 // GBC のスプライトのカラーパレットの番号
	objAttrBank       = 0x08 // GBC でタイルを VRAM バンク 1 から取る
	objAttrPalette    = 0x10 // 1 なら OBP1（白黒の GB だけ）
	objAttrXFlip      = 0x20
	objAttrYFlip      = 0x40
	objAttrPriority   = 0x80 // 1 なら背景とウィンドウの色番号 1〜3 が手前
)

// lineObj は、OAM から選んだ、いまのラインに重なるスプライト。
type lineObj struct {
	x, y, tile, attr byte
	fetched          bool // 画素を取り込んだ（モード 3 で 1 回だけ）
}

// objPixel はスプライト用の FIFO の 1 画素。color が 0 なら透明。
type objPixel struct {
	color    byte
	palette  byte // 白黒の GB では OBP0 か OBP1 の値、GBC ではスプライトのカラーパレットの番号
	priority bool // 背景とウィンドウの色番号 1〜3 を手前にする
	// order は、この画素のスプライトの、いまのラインで選んだ中（p.objs）での添字。scanOAM が OAM の先頭から選ぶので OAM の順と同じ。
	// GBC でスプライトどうしが重なったときに小さいほうを手前にする（背景との優先は priority）
	order byte
}

// scanOAM は、いまのラインに Y が重なるスプライトを OAM の先頭から最大 objsPerLine 個選ぶ（X は見ない）。
// 実機はモード 2 のあいだに OAM を読むが、モード 3 の初めにまとめて選ぶ（モード 2 のあいだ OAM は CPU から書けないので結果は同じ）。
// モード 2 のあいだに OAM DMA が動いていたら、OAM を正しく読めないので、どれも選ばない。
func (p *ppu) scanOAM() {
	p.objs = p.objs[:0]
	if p.oamBlocked {
		return
	}
	height := p.objHeight()
	for i := range objCount {
		o := p.oam[i*objBytes : i*objBytes+objBytes]
		top := int(o[0]) - objYOffset
		if p.line < top || p.line >= top+height {
			continue
		}
		p.objs = append(p.objs, lineObj{y: o[0], x: o[1], tile: o[2], attr: o[3]})
		if len(p.objs) == objsPerLine {
			return
		}
	}
}

// objHeight はスプライトの高さ（LCDC の bit 2 で 8 か 16）。
func (p *ppu) objHeight() int {
	if p.lcdc&lcdcOBJSize != 0 {
		return 2 * tileWidth
	}
	return tileWidth
}

// fetchObjs は、画面の X が p.x の画素を出す前に、そこから始まるスプライトを 1 つ取り込み、止まるドット数を返す（無ければ 0）。
// 同じ位置に複数あれば、X の小さい順（同じなら OAM の順）に、呼ばれるたびに 1 つずつ取り込む。
// OAM の X が 8 より小さいもの（左にはみ出すもの）は、p.x が 0 のときに取り込む。
// 止まるドット数は docs/spec/gb/ppu.md の「画素の作り方（Pixel FIFO）」。
func (p *ppu) fetchObjs() int {
	if p.lcdc&lcdcOBJEnable == 0 {
		return 0
	}
	best := -1
	for i := range p.objs {
		o := &p.objs[i]
		if o.fetched || max(int(o.x)-objXOffset, 0) != p.x {
			continue
		}
		if best < 0 || o.x < p.objs[best].x {
			best = i
		}
	}
	if best < 0 {
		return 0
	}
	o := &p.objs[best]
	o.fetched = true
	p.mixObj(o, byte(best))
	if o.x == 0 {
		return objX0Dots
	}
	return p.bgWaitDots(int(o.x)-objXOffset) + objFetchDots
}

// bgWaitDots は、スプライトの左端の画素（画面の X が px。左にはみ出すスプライトでは負）があるタイル（背景かウィンドウ）の取得の終わりを待つドット数を返す。
// そのタイルでその画素より右にある画素の数から 2 を引いたもの（負なら 0）。同じタイルで 2 つ目以降のスプライトは待たない。
func (p *ppu) bgWaitDots(px int) int {
	// pos は、その画素の、背景（SCX を足した 256 ドットの背景の中）かウィンドウの中での X。負になりうるので背景の幅を足して割る
	var pos int
	if p.windowActive {
		pos = px - (int(p.wx) - windowXOffset)
	} else {
		pos = px + int(p.scx)
	}
	tile := (pos + bgSizeDots) / tileWidth
	if p.objTileUsed && tile == p.objTile && p.objTileWindow == p.windowActive {
		return 0
	}
	p.objTile, p.objTileUsed, p.objTileWindow = tile, true, p.windowActive
	rightPixels := tileWidth - 1 - (pos+bgSizeDots)%tileWidth
	return max(rightPixels-objBGWaitSubtract, 0)
}

// mixObj はスプライト o（いまのラインで選んだ中で order 番目）のいまのラインの 8 画素をスプライト用の FIFO に重ねる。
// objFIFO[0] は画面の X が p.x の画素（fetchObjs は p.x がスプライトの左端のときに呼ぶ）。左端にはみ出す画素は捨てる。
// FIFO にすでに不透明な画素があるところは、白黒の GB では先に取り込んだ（X の小さい・OAM で先の）スプライトが手前なので残す。
// GBC では X は見ず、OAM で先のスプライトが手前（docs/spec/gb/cgb.md の「スプライトの重なりの優先」）。
func (p *ppu) mixObj(o *lineObj, order byte) {
	height := p.objHeight()
	// 選んだあとで LCDC の bit 2 を 8×16 から 8×8 に変えられると、行が高さを超えるので、高さの中に収める
	row := (p.line - (int(o.y) - objYOffset)) & (height - 1)
	if o.attr&objAttrYFlip != 0 {
		row = height - 1 - row
	}
	tile := int(o.tile)
	if height == 2*tileWidth {
		// 8×16 は bit 0 を無視し、上が偶数、下が奇数のタイル
		tile = tile&^1 + row/tileWidth
		row %= tileWidth
	}
	addr := tile*tileBytes + row*2
	cgb := p.model == modelCGB
	if cgb && o.attr&objAttrBank != 0 {
		addr += vramBankSize
	}
	lo, hi := p.vram[addr], p.vram[addr+1]
	palette := p.obp0
	switch {
	case cgb:
		palette = o.attr & objAttrCGBPalette
	case o.attr&objAttrPalette != 0:
		palette = p.obp1
	}
	skip := max(objXOffset-int(o.x), 0)
	for i := skip; i < tileWidth; i++ {
		bit := tileWidth - 1 - i
		if o.attr&objAttrXFlip != 0 {
			bit = i
		}
		c := ((hi>>bit)&1)<<1 | (lo>>bit)&1
		slot := &p.objFIFO[i-skip]
		if c == 0 || (slot.color != 0 && (!cgb || slot.order < order)) {
			continue
		}
		*slot = objPixel{color: c, palette: palette, priority: o.attr&objAttrPriority != 0, order: order}
	}
}

// popObj はスプライト用の FIFO から 1 画素取り出す。
func (p *ppu) popObj() objPixel {
	px := p.objFIFO[0]
	copy(p.objFIFO[:], p.objFIFO[1:])
	p.objFIFO[tileWidth-1] = objPixel{}
	return px
}
