package gba

import "encoding/binary"

// 仕様: docs/spec/gba/ppu.md の「スプライト」

const (
	objCount = 128
	// objVRAM は、スプライトのタイル 0 の、VRAM の中の位置
	objVRAM = bgVRAMSize
	// objPalette は、スプライトのパレットの先頭の番号
	objPalette = 256
	// objBitmapTile は、ビットマップのモードで使える最初のタイル
	objBitmapTile = 512
	// objCycles・objCyclesHBlankFree は、1 ラインで絵を読むのに使えるサイクル数
	objCycles           = 1210
	objCyclesHBlankFree = 954
	// objAffineCycles は、回転・拡大縮小のあるスプライト 1 枚に余分にかかるサイクル数
	objAffineCycles = 10
)

// OAM の属性 0 のビット。
const (
	objAffine     = 1 << 8
	objDisable    = 1 << 9 // 回転・拡大縮小が無いとき
	objDoubleSize = 1 << 9 // 回転・拡大縮小があるとき
	objMosaic     = 1 << 12
	obj256        = 1 << 13
)

// OAM の属性 1 のビット。
const (
	objFlipX = 1 << 12
	objFlipY = 1 << 13
)

// スプライトの種類（属性 0 の bit 10〜11）。
const (
	objSemiTransparent = 1
	objWindow          = 2
	objProhibited      = 3
)

// objSizes は、形（属性 0 の bit 14〜15）と大きさ（属性 1 の bit 14〜15）ごとの、幅と高さ。
// 形 3 は禁止の値で、大きさ 0（出ない）とする。
var objSizes = [4][4][2]int{
	{{8, 8}, {16, 16}, {32, 32}, {64, 64}},
	{{16, 8}, {32, 8}, {32, 16}, {64, 32}},
	{{8, 16}, {8, 32}, {16, 32}, {32, 64}},
}

// objLine は、スプライトだけを重ねた 1 ライン。
type objLine struct {
	color    [screenWidth]uint16
	priority [screenWidth]uint8
	semi     [screenWidth]bool // 半透明か
	window   [screenWidth]bool // スプライトのウィンドウの中か
	// used は、使われている優先度のビット
	used uint8
}

// object は、描いている最中のスプライト 1 枚。
type object struct {
	attr0, attr1, attr2 uint16
	// width・height は絵の大きさ、boxWidth・boxHeight は画面に出す範囲の大きさ（倍の大きさにすると 2 倍）
	width, height       int
	boxWidth, boxHeight int
	// x は、出す範囲の左端、row は、範囲の上端から今のラインまで
	x, row int
}

// drawObjects は、今のラインのスプライトを重ねる。番号の小さい順に描く。
func (b *bus) drawObjects() {
	line := &b.ppu.lines.obj
	for x := range line.color {
		line.color[x] = transparent
	}
	clear(line.window[:])
	line.used = 0
	cycles := objCycles
	if b.ppu.dispcnt&dispHBlankFree != 0 {
		cycles = objCyclesHBlankFree
	}
	for i := range objCount {
		var o object
		if !b.readObject(&o, i) {
			continue
		}
		dots := min(o.boxWidth, cycles)
		cost := o.boxWidth
		if o.attr0&objAffine != 0 {
			dots = min(o.boxWidth, (cycles-objAffineCycles)/2)
			cost = objAffineCycles + o.boxWidth*2
		}
		if dots <= 0 {
			return // 使い切った。残りの（番号の大きい）スプライトは出ない
		}
		b.drawObject(&o, dots)
		cycles -= cost
	}
}

// readObject は i 番のスプライトを o に読む。今のラインに無ければ false を返す。
func (b *bus) readObject(o *object, i int) bool {
	oam := b.oam[i*8:][:8]
	attr0, attr1 := binary.LittleEndian.Uint16(oam), binary.LittleEndian.Uint16(oam[2:])
	affine := attr0&objAffine != 0
	if !affine && attr0&objDisable != 0 {
		return false
	}
	size := &objSizes[attr0>>14][attr1>>14]
	boxWidth, boxHeight := size[0], size[1]
	if affine && attr0&objDoubleSize != 0 {
		boxWidth, boxHeight = 2*boxWidth, 2*boxHeight
	}
	// Y は 256 で一周する。下端が 256 を越えるスプライトは、画面の上にはみ出しているとみなす
	top := int(attr0 & 0xFF)
	if top+boxHeight > 256 {
		top -= 256
	}
	row := b.ppu.line - top
	if row < 0 || row >= boxHeight || attr0>>10&3 == objProhibited {
		return false
	}
	*o = object{
		attr0: attr0, attr1: attr1, attr2: binary.LittleEndian.Uint16(oam[4:]),
		width: size[0], height: size[1], boxWidth: boxWidth, boxHeight: boxHeight,
		x: int(attr1 & 0x1FF), row: row,
	}
	if o.x >= screenWidth {
		o.x -= 512
	}
	return true
}

// drawObject は、スプライト o の今のラインを、左から dots ドットだけ重ねる。
func (b *bus) drawObject(o *object, dots int) {
	// (u, v) は絵の中の位置（1/256 ドット単位）、du・dv は右に 1 ドット進んだときに進む量
	var u, v, du, dv int
	row := o.row
	mosaicX := 1
	if o.attr0&objMosaic != 0 {
		mosaicX = int(b.ppu.mosaic>>8&0xF) + 1
		row = max(0, row-b.ppu.line%(int(b.ppu.mosaic>>12)+1))
	}
	if o.attr0&objAffine != 0 {
		params := b.oam[(o.attr1>>9&0x1F)*32:] // 1 組は、OAM のとなり合う 4 枚ぶん（32 バイト）に散らばる
		// param(0)〜param(3) は PA・PB・PC・PD
		param := func(i int) int { return int(int16(binary.LittleEndian.Uint16(params[i*8+6:]))) }
		du, dv = param(0), param(2)
		// 絵の中心を、出す範囲の中心に合わせる
		cx, cy := -o.boxWidth/2, row-o.boxHeight/2
		u = o.width/2<<8 + du*cx + param(1)*cy
		v = o.height/2<<8 + dv*cx + param(3)*cy
	} else {
		u, du = 0, 1<<8
		if o.attr1&objFlipX != 0 {
			u, du = (o.width-1)<<8, -1<<8
		}
		if o.attr1&objFlipY != 0 {
			row = o.height - 1 - row
		}
		v = row << 8
	}
	// モザイクの最後のまとまりは、範囲の外まで続く。サイクルが足りずに途中で切れるときは、そこで終わる
	if over := (o.x + dots) % mosaicX; dots == o.boxWidth && over > 0 {
		dots += mosaicX - over
	}
	for i := max(0, -o.x); i < min(dots, screenWidth-o.x); i++ {
		at := i
		if mosaicX > 1 {
			at = max(0, i-(o.x+i)%mosaicX) // まとまりの左端の色。範囲より左なら、範囲の左端の色
		}
		b.putObjectDot(o, o.x+i, (u+du*at)>>8, (v+dv*at)>>8)
	}
}

// putObjectDot は、スプライト o の絵の中の (u, v) のドットを、画面の x に重ねる。
//
// 優先度の値が小さいほうが手前。同じなら、先に描いた（番号の小さい）ほうが手前。
func (b *bus) putObjectDot(o *object, x, u, v int) {
	if uint(u) >= uint(o.width) || uint(v) >= uint(o.height) {
		return
	}
	tile := b.objectTile(o, u/tileSize, v/tileSize)
	if tile < objBitmapTile && b.ppu.dispcnt&dispMode >= 3 {
		return // ビットマップの場所なので、スプライトには使えない
	}
	line, mode := &b.ppu.lines.obj, o.attr0>>10&3
	if mode == objWindow {
		if b.objectColor(o, tile, u%tileSize, v%tileSize) != transparent {
			line.window[x] = true
		}
		return
	}
	priority := uint8(o.attr2 >> 10 & 3)
	if line.color[x] != transparent && line.priority[x] <= priority {
		return
	}
	// ここに来たドットは、透明でも優先度は書く（色は、下にあるスプライトのまま）
	line.priority[x] = priority
	line.used |= 1 << priority
	if color := b.objectColor(o, tile, u%tileSize, v%tileSize); color != transparent {
		line.color[x] = color
		line.semi[x] = mode == objSemiTransparent
	}
}

// objectTile は、スプライト o の絵の、左から column 枚目、上から row 段目のタイルの番号を返す。
// 番号は 32 バイト単位なので、256 色のタイル（64 バイト）は 2 つぶん使う。
func (b *bus) objectTile(o *object, column, row int) int {
	tile, step := int(o.attr2&0x3FF), 1
	if o.attr0&obj256 != 0 {
		step = 2
	}
	if b.ppu.dispcnt&dispOBJ1D != 0 {
		return (tile + (row*(o.width/tileSize)+column)*step) & 0x3FF
	}
	// 32×32 のタイルの表から切り取る。端を越えると反対側に戻る
	left, top := tile%32, tile/32
	if step == 2 {
		left &^= 1
	}
	return (top+row)%32*32 + (left+column*step)%32
}

// objectColor は、スプライト o のタイルの中の (u, v) のドットの色を返す。
func (b *bus) objectColor(o *object, tile, u, v int) uint16 {
	addr := objVRAM + tile*32
	if o.attr0&obj256 != 0 {
		// 64 バイト読むので、最後の番号（$3FF）では VRAM の終わりを越える。越えたぶんは繰り返しで戻る
		dot := int(b.vram[vramOffset(uint32(addr+v*8+u))])
		if dot == 0 {
			return transparent
		}
		return b.color(objPalette + dot)
	}
	dot := int(b.vram[addr+v*4+u/2]>>(u%2*4)) & 0xF
	if dot == 0 {
		return transparent
	}
	return b.color(objPalette + int(o.attr2>>12)*16 + dot)
}
