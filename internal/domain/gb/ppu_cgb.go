package gb

import "image/color"

// 仕様: docs/spec/gb/cgb.md（背景マップの属性・カラーパレット・背景とスプライトの優先）

// GBC（CGB モード）のカラーパレットのレジスタのアドレス。
const (
	bgpiAddr = 0xFF68 // 背景のパレットの番地
	bgpdAddr = 0xFF69 // 背景のパレットのデータ
	obpiAddr = 0xFF6A // スプライトのパレットの番地
	obpdAddr = 0xFF6B // スプライトのパレットのデータ
)

// 背景マップの属性（VRAM バンク 1 の $9800〜$9FFF）のビット。
const (
	bgAttrPalette  = 0x07 // 背景のカラーパレットの番号
	bgAttrBank     = 0x08 // タイルを VRAM バンク 1 から取る
	bgAttrXFlip    = 0x20 // 左右反転
	bgAttrYFlip    = 0x40 // 上下反転
	bgAttrPriority = 0x80 // 色番号 1〜3 をスプライトより手前に出す
)

// 背景の FIFO の 1 画素（ppu.bg）のビット。白黒の GB では色番号だけを使う。
// GBC では背景マップの属性からパレットの番号と優先を一緒に入れる（属性のビットの位置をそのまま使い、パレットは色番号の上へずらす）。
const (
	bgPixelColor        = 0x03 // 色番号（0〜3）
	bgPixelPaletteShift = 2    // パレットの番号（bit 2〜4）の位置
	bgPixelPalette      = bgAttrPalette << bgPixelPaletteShift
	bgPixelPriority     = bgAttrPriority // 色番号 1〜3 をスプライトより手前に出す
)

const (
	// cramSize はパレットのメモリ（背景用・スプライト用それぞれ）の大きさ。8 パレット × 4 色 × 2 バイト。
	cramSize = 64
	// paletteBytes は 1 パレットのバイト数（4 色 × 2 バイト）。
	paletteBytes = 8
	// paletteColors はパレットのメモリの色の数（8 パレット × 4 色）。
	paletteColors = cramSize / colorBytes
	// cramIndexMask は BGPI・OBPI の番地のビット（bit 0〜5）。
	cramIndexMask = 0x3F
	// cramAutoIncrement は BGPI・OBPI の自動加算のビット。
	cramAutoIncrement = 0x80
	// cramIndexUnused は BGPI・OBPI の使われないビット（bit 6）。読むと 1。
	cramIndexUnused = 0x40
	// colorChannelBits は 15 ビットの色の 1 色ぶんのビット数（赤・緑・青の順に下から）。
	colorChannelBits = 5
	// colorChannelMask は 15 ビットの色の 1 色ぶんのビット。
	colorChannelMask = 1<<colorChannelBits - 1
	// powerOnBGColor は電源投入時の背景のパレットの色（白、$7FFF）。起動 ROM がすべて白にする。
	powerOnBGColor = 0x7FFF
	// colorBytes は 1 色のバイト数（下位バイトが先）。
	colorBytes = 2
)

// colorPalette は GBC のパレットのメモリ（CRAM）と、それを読み書きする番地のレジスタ（BGPI か OBPI）。
type colorPalette struct {
	ram   [cramSize]byte
	index byte // 番地のレジスタ（bit 0〜5 = 番地、bit 7 = 自動加算）
	// colors は ram の色を画面の色にしたもの（packRGBA）。添字はパレットの番号 × 4 + 色番号。ram を変えたら setColor で合わせる
	colors [paletteColors]uint32
}

// setColor は、ram の番地 i を含む色の colors を決め直す。
func (c *colorPalette) setColor(i int) {
	n := i / colorBytes
	c.colors[n] = packRGBA(c.rgba(byte(n>>bgPixelPaletteShift), byte(n&bgPixelColor)))
}

// readIndex は番地のレジスタを読む。bit 6 は 1 で読める。
func (c *colorPalette) readIndex() byte {
	return c.index | cramIndexUnused
}

// writeIndex は番地のレジスタに書く。
func (c *colorPalette) writeIndex(v byte) {
	c.index = v &^ cramIndexUnused
}

// readData はデータのレジスタを読む。blocked（モード 3）なら $FF。読んでも番地は増えない。
func (c *colorPalette) readData(blocked bool) byte {
	if blocked {
		return openBus
	}
	return c.ram[c.index&cramIndexMask]
}

// writeData はデータのレジスタに書く。blocked（モード 3）なら書き込みは無視されるが、自動加算は効く。
func (c *colorPalette) writeData(v byte, blocked bool) {
	i := c.index & cramIndexMask
	if !blocked {
		c.ram[i] = v
		c.setColor(int(i))
	}
	if c.index&cramAutoIncrement != 0 {
		c.index = cramAutoIncrement | ((i + 1) & cramIndexMask)
	}
}

// rgba はパレット palette の色 n を、画面の色にする。5 ビットの各色を 8 ビットに広げる（(x << 3) | (x >> 2)）。
// GBC の液晶の色の見え方には合わせない（docs/spec/gb/cgb.md の「カラーパレット」）。
func (c *colorPalette) rgba(palette, n byte) color.RGBA {
	i := int(palette)*paletteBytes + int(n)*colorBytes
	v := uint16(c.ram[i]) | uint16(c.ram[i+1])<<8
	expand := func(x uint16) uint8 {
		x &= colorChannelMask
		return uint8(x<<3 | x>>2)
	}
	return color.RGBA{R: expand(v), G: expand(v >> colorChannelBits), B: expand(v >> (2 * colorChannelBits)), A: 0xFF}
}

// newBGPalette は電源投入時（起動 ROM のあと）の背景のパレット。すべての色が白。
func newBGPalette() colorPalette {
	var c colorPalette
	white := uint16(powerOnBGColor)
	for i := 0; i < cramSize; i += colorBytes {
		c.ram[i], c.ram[i+1] = byte(white), byte(white>>8)
		c.setColor(i)
	}
	return c
}

// readPalette は GBC のカラーパレットのレジスタ addr を読む。ok が false なら、このハードには無いレジスタ。
func (p *ppu) readPalette(addr uint16) (v byte, ok bool) {
	if p.model != modelCGB {
		return 0, false
	}
	switch addr {
	case bgpiAddr:
		return p.bgPalette.readIndex(), true
	case bgpdAddr:
		return p.bgPalette.readData(!p.cpuCanAccessVRAM()), true
	case obpiAddr:
		return p.objPalette.readIndex(), true
	case obpdAddr:
		return p.objPalette.readData(!p.cpuCanAccessVRAM()), true
	}
	return 0, false
}

// writePalette は GBC のカラーパレットのレジスタ addr に書く。白黒の GB では無視する。
// データのレジスタを読み書きできない時間は VRAM と同じ（モード 3）。
func (p *ppu) writePalette(addr uint16, v byte) {
	if p.model != modelCGB {
		return
	}
	switch addr {
	case bgpiAddr:
		p.bgPalette.writeIndex(v)
	case bgpdAddr:
		p.bgPalette.writeData(v, !p.cpuCanAccessVRAM())
	case obpiAddr:
		p.objPalette.writeIndex(v)
	case obpdAddr:
		p.objPalette.writeData(v, !p.cpuCanAccessVRAM())
	}
}

// fetchAttr は、GBC で、タイルマップの位置 mapOffset（VRAM バンク 0 の中の位置）に対応する背景マップの属性を VRAM バンク 1 から取る。
// 白黒の GB では 0。
func (p *ppu) fetchAttr(mapOffset int) byte {
	if p.model != modelCGB {
		return 0
	}
	return p.vram[vramBankSize+mapOffset]
}

// cgbPixel は、GBC で背景の画素 bg とスプライトの画素 obj を重ねた画面の色を返す（docs/spec/gb/cgb.md の「背景とスプライトの優先」）。
// 白黒の GB（pixel）との違い: LCDC の bit 0 は背景を消さず、0 ならスプライトがいつも手前になる。背景マップの属性の優先も見る。
func (p *ppu) cgbPixel(bg byte, obj objPixel) color.RGBA {
	c := bg & bgPixelColor
	objOnTop := obj.color != 0 && p.lcdc&lcdcOBJEnable != 0 &&
		(c == 0 || p.lcdc&lcdcBGEnable == 0 || (bg&bgPixelPriority == 0 && !obj.priority))
	if objOnTop {
		return p.objPalette.rgba(obj.palette, obj.color)
	}
	return p.bgPalette.rgba((bg&bgPixelPalette)>>bgPixelPaletteShift, c)
}

// GBC で CPU が止まっているあいだ（STOP・速さの切り替えのあとの待ち）に、画面が VRAM・OAM を使えるか（docs/spec/gb/cgb.md の「倍速モード」）。
// 止まり始めたときのモードで決まり、CPU が動き出すまで変わらない。
const (
	accessAll   = iota // どれも使える（CPU が止まっていない、または止まり始めたのがモード 3。ゼロ値）
	accessNoOAM        // OAM だけ使えない（背景を描き、スプライトを描かない）
	accessNone         // VRAM・OAM を使えない（黒を出す）
)

// blackPixel は accessNone のときに出す色。
var blackPixel = color.RGBA{A: 0xFF}

// freezeAccess は、CPU が止まり始めたときのモードで frozenAccess を決める。switching は速さの切り替えのあとの待ちか（偽なら STOP）。
// 速さの切り替えでは、HBlank・VBlank なら accessNone、モード 2 なら accessNoOAM、モード 3 なら accessAll。
// STOP では、モード 3 なら accessAll、ほかは accessNone（画面が黒くなる）。
func (p *ppu) freezeAccess(switching bool) {
	switch {
	case p.mode == modeDraw:
		p.frozenAccess = accessAll
	case p.mode == modeOAM && switching:
		p.frozenAccess = accessNoOAM
	default:
		p.frozenAccess = accessNone
	}
}

// unfreezeAccess は、CPU が動き出したので、画面がどれも使えるように戻す。
func (p *ppu) unfreezeAccess() {
	p.frozenAccess = accessAll
}

// frozenPixel は、frozenAccess に合わせて、背景の画素 c とスプライトの画素 obj から画面の色を決める。
func (p *ppu) frozenPixel(c byte, obj objPixel) color.RGBA {
	switch p.frozenAccess {
	case accessNone:
		return blackPixel
	case accessNoOAM:
		return p.pixel(c, objPixel{})
	default:
		return p.pixel(c, obj)
	}
}
