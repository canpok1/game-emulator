package gba

import "encoding/binary"

// 仕様: docs/spec/gba/ppu.md の「背景のレジスタ」から「ビットマップのモード」まで

const (
	bgCount = 4
	// bgVRAMSize は、タイルの背景が使える VRAM の大きさ。これを越えるタイルは透明にする
	bgVRAMSize = 64 << 10
	// mapBlock は、タイルを並べた表（32×32）の大きさ、tileBlock は、タイルの絵の置き場所の単位
	mapBlock  = 2 << 10
	tileBlock = 16 << 10
	tileSize  = 8

	bitmapFrame1 = 0xA000 // モード 4・5 のフレーム 1 の、VRAM の中の位置
	mode5Width   = 160
	mode5Height  = 128
)

// BGxCNT のビット。
const (
	bgPriority = 3
	bgMosaic   = 1 << 6
	bg256      = 1 << 7
	bgWrap     = 1 << 13 // BG2・BG3 だけ
)

// タイルの表の 1 マスのビット。
const (
	mapTile  = 0x3FF
	mapFlipX = 1 << 10
	mapFlipY = 1 << 11
)

// background は、背景 1 枚のレジスタ。
type background struct {
	// control は BGxCNT、x・y は BGxHOFS・BGxVOFS
	control, x, y uint16
}

// affineBG は、背景 1 枚の、回転・拡大縮小のレジスタ。
type affineBG struct {
	// pa〜pd は、画面を右・下に 1 ドット進んだときに、背景の中を進む量（1/256 ドット単位）
	// pa・pc は右に進んだときの x・y、pb・pd は下に進んだときの x・y
	pa, pb, pc, pd uint16
	// refX・refY は、画面の左上に出す背景の位置（BGxX・BGxY）
	refX, refY uint32
	// x・y は、今のラインの左端に出す背景の位置
	x, y int32
}

// reload は、ラインの左端の位置をレジスタの値に戻す。
func (a *affineBG) reload() {
	a.x, a.y = signExtend28(a.refX), signExtend28(a.refY)
}

func signExtend28(v uint32) int32 {
	return int32(v<<4) >> 4
}

// reloadAffine は、VBlank に入るときに、次のフレームの先頭のラインの位置を決める。
func (p *ppu) reloadAffine() {
	for i := range p.affine {
		p.affine[i].reload()
	}
}

// stepAffine は、ラインの左端の位置を次のラインに進める。
func (p *ppu) stepAffine() {
	for i := range p.affine {
		a := &p.affine[i]
		a.x += int32(int16(a.pb))
		a.y += int32(int16(a.pd))
	}
}

// bgKind は、背景の描き方。
type bgKind uint8

const (
	bgNone bgKind = iota
	bgText
	bgAffine
	bgBitmap3 // モード 3〜5 のビットマップ
	bgBitmap4
	bgBitmap5
)

// bgKinds は、モードごとの、BG0〜BG3 の描き方。
var bgKinds = [8][bgCount]bgKind{
	0: {bgText, bgText, bgText, bgText},
	1: {bgText, bgText, bgAffine},
	2: {2: bgAffine, 3: bgAffine},
	3: {2: bgBitmap3},
	4: {2: bgBitmap4},
	5: {2: bgBitmap5},
}

// drawBG は、背景 i の今のラインの色を返す。
func (b *bus) drawBG(i int, kind bgKind) []uint16 {
	p := &b.ppu
	// width はモザイクのまとまりの幅、back は、まとまりのいちばん上のラインまでの距離
	width, back := 1, 0
	if p.bg[i].control&bgMosaic != 0 {
		width = int(p.mosaic&0xF) + 1
		back = p.line % (int(p.mosaic>>4&0xF) + 1)
	}
	var out []uint16
	if kind == bgText {
		out = b.drawText(i, back)
	} else {
		out = b.drawAffine(i, kind, back)
	}
	if width > 1 {
		for x := range out { // まとまりの左端の色を広げる
			out[x] = out[x-x%width]
		}
	}
	return out
}

// drawText は、回転なしのタイルの背景を描く。モザイクのために、今のラインの back ライン上を描く。
func (b *bus) drawText(i, back int) []uint16 {
	p := &b.ppu
	bg := &p.bg[i]
	y := p.line - back + int(bg.y)
	// 表は 32×32 のタイル（1 行 64 バイト）ごとに分かれ、右の表、下の段の表の順に後ろに続く
	size := bg.control >> 14 // bit 0 が 1 なら横が、bit 1 が 1 なら縦が 512 ドット
	rowStart := int(bg.control>>8&0x1F)*mapBlock + y/tileSize%32*64
	right := 0 // 右の表までの距離
	if size&1 != 0 {
		right = mapBlock
	}
	if size&2 != 0 && y&256 != 0 {
		rowStart += mapBlock + right
	}
	// 左端のタイルの途中から始まるので、1 枚多く描いて、はみ出しを除く
	line := &p.lines.bg
	for t := range screenWidth/tileSize + 1 {
		column := int(bg.x)/tileSize + t
		entry := rowStart + column%32*2
		if column&32 != 0 {
			entry += right
		}
		out := (*[tileSize]uint16)(line[t*tileSize:])
		b.drawMapTile(out, bg.control, binary.LittleEndian.Uint16(b.vram[entry:]), y%tileSize)
	}
	fine := int(bg.x) % tileSize
	return line[fine : fine+screenWidth]
}

// drawMapTile は、表の 1 マス entry のタイルの、上から row 行目を描く。
func (b *bus) drawMapTile(out *[tileSize]uint16, control, entry uint16, row int) {
	if entry&mapFlipY != 0 {
		row = tileSize - 1 - row
	}
	base := int(control>>2&3) * tileBlock
	tile := int(entry & mapTile)
	if control&bg256 != 0 {
		b.drawTile8(out, base+tile*64+row*8, 0, entry&mapFlipX != 0)
		return
	}
	b.drawTile4(out, base+tile*32+row*4, int(entry>>12)*16, entry&mapFlipX != 0)
}

// drawTile4 は、背景の 16 色のタイルの 1 行を描く。addr は VRAM の中の位置、palette はパレットの先頭の番号。
func (b *bus) drawTile4(out *[tileSize]uint16, addr, palette int, flip bool) {
	if addr >= bgVRAMSize {
		*out = transparentTile
		return
	}
	dots := binary.LittleEndian.Uint32(b.vram[addr:])
	if dots == 0 {
		*out = transparentTile
		return
	}
	for x := range out {
		dot := int(dots & 0xF)
		dots >>= 4
		if flip {
			x = tileSize - 1 - x
		}
		out[x] = transparent
		if dot != 0 {
			out[x] = b.color(palette + dot)
		}
	}
}

// drawTile8 は、背景の 256 色のタイルの 1 行を描く。引数は drawTile4 と同じ。
func (b *bus) drawTile8(out *[tileSize]uint16, addr, palette int, flip bool) {
	if addr >= bgVRAMSize {
		*out = transparentTile
		return
	}
	dots := b.vram[addr:][:tileSize]
	for x := range out {
		dot := int(dots[x])
		if flip {
			dot = int(dots[tileSize-1-x])
		}
		out[x] = transparent
		if dot != 0 {
			out[x] = b.color(palette + dot)
		}
	}
}

// drawAffine は、回転・拡大縮小のある背景（タイルかビットマップ）を描く。i は 2 か 3、back は drawText と同じ。
func (b *bus) drawAffine(i int, kind bgKind, back int) []uint16 {
	p := &b.ppu
	a := &p.affine[i-2]
	// 1 ラインで (pb, pd) ずつ進んできたので、back ラインぶん戻す
	x, y := a.x-int32(back)*int32(int16(a.pb)), a.y-int32(back)*int32(int16(a.pd))
	dx, dy := int32(int16(a.pa)), int32(int16(a.pc))
	out := p.lines.bg[:screenWidth]
	switch kind {
	case bgBitmap3:
		drawDirect(out, b.vram[:], screenWidth, screenHeight, x, y, dx, dy)
	case bgBitmap4:
		b.drawIndexed(out, x, y, dx, dy)
	case bgBitmap5:
		drawDirect(out, b.vram[p.frameOffset():], mode5Width, mode5Height, x, y, dx, dy)
	default:
		b.drawAffineTiles(out, p.bg[i].control, x, y, dx, dy)
	}
	return out
}

// drawAffineTiles は、回転・拡大縮小のあるタイルの背景の 1 ラインを、背景の (x, y) から、1 ドットごとに (dx, dy) ずつ進みながら描く。
// x・y・dx・dy は 1/256 ドット単位。
func (b *bus) drawAffineTiles(out []uint16, control uint16, x, y, dx, dy int32) {
	size := 128 << (control >> 14) // 1 辺のドット数
	tiles := size / tileSize
	tileMap := int(control>>8&0x1F) * mapBlock
	base := int(control>>2&3) * tileBlock
	wrap := control&bgWrap != 0
	for i := range out {
		px, py := int(x>>8), int(y>>8)
		x, y = x+dx, y+dy
		out[i] = transparent
		if wrap {
			px, py = px&(size-1), py&(size-1)
		} else if uint(px) >= uint(size) || uint(py) >= uint(size) {
			continue
		}
		entry := tileMap + py/tileSize*tiles + px/tileSize
		if dot := b.vram[base+int(b.vram[entry])*64+py%tileSize*tileSize+px%tileSize]; dot != 0 {
			out[i] = b.color(int(dot))
		}
	}
}

// drawIndexed は、モード 4 のビットマップを描く。引数は drawAffineTiles と同じ。
func (b *bus) drawIndexed(out []uint16, x, y, dx, dy int32) {
	bitmap := b.vram[b.ppu.frameOffset():]
	for i := range out {
		px, py := int(x>>8), int(y>>8)
		x, y = x+dx, y+dy
		out[i] = transparent
		if uint(px) >= screenWidth || uint(py) >= screenHeight {
			continue
		}
		if dot := bitmap[py*screenWidth+px]; dot != 0 {
			out[i] = b.color(int(dot))
		}
	}
}

// drawDirect は、幅 width・高さ height の、15 ビット色のビットマップを描く。ほかの引数は drawAffineTiles と同じ。
func drawDirect(out []uint16, bitmap []byte, width, height int, x, y, dx, dy int32) {
	for i := range out {
		px, py := int(x>>8), int(y>>8)
		x, y = x+dx, y+dy
		out[i] = transparent
		if uint(px) < uint(width) && uint(py) < uint(height) {
			out[i] = binary.LittleEndian.Uint16(bitmap[(py*width+px)*2:]) & colorMask
		}
	}
}

// frameOffset は、モード 4・5 で出すフレームの、VRAM の中の位置を返す。
func (p *ppu) frameOffset() int {
	if p.dispcnt&dispFrame1 != 0 {
		return bitmapFrame1
	}
	return 0
}

// color はパレットの i 番の色を返す。スプライトのパレットは 256 番から。
func (b *bus) color(i int) uint16 {
	return binary.LittleEndian.Uint16(b.palette[i*2&(paletteSize-2):]) & colorMask
}
