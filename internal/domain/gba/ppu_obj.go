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
	obj256        = 1 << 13
)

// OAM の属性 1 のビット。
const (
	objFlipX = 1 << 12
	objFlipY = 1 << 13
)

// スプライトの種類（属性 0 の bit 10〜11）。
const (
	objWindow     = 2
	objProhibited = 3
)

// objSizes は、形（属性 0 の bit 14〜15）と大きさ（属性 1 の bit 14〜15）ごとの、幅と高さ。
var objSizes = [4][4][2]int{
	{{8, 8}, {16, 16}, {32, 32}, {64, 64}},
	{{16, 8}, {32, 8}, {32, 16}, {64, 32}},
	{{8, 16}, {8, 32}, {16, 32}, {32, 64}},
}

// objLine は、スプライトだけを重ねた 1 ライン。
type objLine struct {
	color    [screenWidth]uint16
	priority [screenWidth]uint8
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
			return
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
	// 画面の下にはみ出す位置（256 を越える）は、上からはみ出しているとみなす
	top := int(attr0 & 0xFF)
	if top+boxHeight > 256 {
		top -= 256
	}
	row := b.ppu.line - top
	if mode := attr0 >> 10 & 3; row < 0 || row >= boxHeight || mode == objWindow || mode == objProhibited {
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
	if o.attr0&objAffine != 0 {
		params := b.oam[(o.attr1>>9&0x1F)*32:] // 1 組は、OAM のとなり合う 4 枚ぶん（32 バイト）に散らばる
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
	for i := max(0, -o.x); i < min(dots, screenWidth-o.x); i++ {
		b.putObjectDot(o, o.x+i, (u+du*i)>>8, (v+dv*i)>>8)
	}
}

// putObjectDot は、スプライト o の絵の中の (u, v) のドットを、画面の x に重ねる。
func (b *bus) putObjectDot(o *object, x, u, v int) {
	if uint(u) >= uint(o.width) || uint(v) >= uint(o.height) {
		return
	}
	line := &b.ppu.lines.obj
	color := b.objectColor(o, u, v)
	priority := uint8(o.attr2 >> 10 & 3)
	if line.color[x] != transparent && line.priority[x] <= priority {
		return
	}
	// 透明なドットでも、下にある、番号の小さいスプライトの優先度を上げる
	line.priority[x] = priority
	line.used |= 1 << priority
	if color != transparent {
		line.color[x] = color
	}
}

// objectColor は、スプライト o の絵の中の (u, v) のドットの色を返す。
func (b *bus) objectColor(o *object, u, v int) uint16 {
	// タイル番号は、256 色でも 32 バイト単位
	tile, step := int(o.attr2&0x3FF), 1
	if o.attr0&obj256 != 0 {
		step = 2
	}
	row, column := v/tileSize, u/tileSize*step
	if b.ppu.dispcnt&dispOBJ1D != 0 {
		tile = (tile + row*(o.width/tileSize)*step + column) & 0x3FF
	} else {
		// 32×32 のタイルの表から切り取る。端を越えると反対側に戻る
		first := tile % 32 &^ (step - 1)
		tile = (tile/32+row)%32*32 + (first+column)%32
	}
	if tile < objBitmapTile && b.ppu.dispcnt&dispMode >= 3 {
		return transparent
	}
	addr := objVRAM + tile*32
	u, v = u%tileSize, v%tileSize
	if step == 2 {
		// 最後のタイル（番号 $3FF）の後ろ半分は、VRAM の終わりを越えるので、繰り返しで戻る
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
