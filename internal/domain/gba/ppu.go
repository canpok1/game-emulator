package gba

import (
	"encoding/binary"
	"image"
)

// 仕様: docs/spec/gba/ppu.md

const (
	screenWidth  = 240
	screenHeight = 160
	// linesPerFrame は 1 フレームのライン数（VBlank を含む）
	linesPerFrame = 228
	// cyclesPerLine は 1 ラインのサイクル数
	cyclesPerLine = 1232
	// hblankStart は、ラインの頭から DISPSTAT の HBlank のフラグが 1 になるまでのサイクル数
	hblankStart    = 1006
	cyclesPerFrame = cyclesPerLine * linesPerFrame
)

// DISPCNT のビット。
const (
	dispMode        = 7
	dispGBCMode     = 1 << 3
	dispFrame1      = 1 << 4
	dispForcedBlank = 1 << 7
	dispBG2         = 1 << 10
)

// DISPSTAT のビット。
const (
	statVBlank    = 1 << 0
	statHBlank    = 1 << 1
	statVCount    = 1 << 2
	statVBlankIRQ = 1 << 3
	statHBlankIRQ = 1 << 4
	statVCountIRQ = 1 << 5
	statWritable  = 0xFF38 // 割り込みの 3 ビットと、比べるライン（bit 8〜15）
)

const (
	bitmapFrame1 = 0xA000 // モード 4・5 のフレーム 1 の、VRAM の中の位置
	mode5Width   = 160
	mode5Height  = 128
	colorMask    = 0x7FFF
	colorWhite   = 0x7FFF
	bytesPerRGBA = 4
)

// rgbaTable は、15 ビットの色から RGBA（メモリに R・G・B・A の順に並ぶ値）を引く表。
var rgbaTable = buildRGBATable()

func buildRGBATable() [colorMask + 1]uint32 {
	var t [colorMask + 1]uint32
	expand := func(v int) uint32 { // 5 ビットを 8 ビットに広げる
		v &= 0x1F
		return uint32(v<<3 | v>>2)
	}
	for i := range t {
		t[i] = expand(i) | expand(i>>5)<<8 | expand(i>>10)<<16 | 0xFF<<24
	}
	return t
}

// ppu は画面。ラインごとに、HBlank に入るときにまとめて描く。
type ppu struct {
	dispcnt, dispstat uint16
	// line は今のライン（VCOUNT）
	line int
	// nextAt は、次に HBlank かラインの頭になる時刻
	nextAt int64
	// frame は描いている画面。skip なら描かない
	frame *image.RGBA
	skip  bool
	// frameDone は、VBlank に入って 1 枚描き終えたか
	frameDone bool
}

func (p *ppu) powerOn() {
	p.frame = image.NewRGBA(image.Rect(0, 0, screenWidth, screenHeight))
	p.nextAt = hblankStart
	p.updateVCount()
}

// writeDISPCNT は DISPCNT に書く。GBC モードのビットは BIOS しか変えられない。
func (p *ppu) writeDISPCNT(v, mask uint16) {
	merge(&p.dispcnt, v, mask&^dispGBCMode)
}

func (p *ppu) writeDISPSTAT(v, mask uint16) {
	merge(&p.dispstat, v, mask&statWritable)
	p.updateVCount()
}

// updateVCount は、VCOUNT が比べるラインと同じかを DISPSTAT に入れ、同じなら true を返す。
func (p *ppu) updateVCount() bool {
	if p.line == int(p.dispstat>>8) {
		p.dispstat |= statVCount
		return true
	}
	p.dispstat &^= statVCount
	return false
}

// objectVRAMStart は、スプライトの VRAM が始まる位置を返す。
func (p *ppu) objectVRAMStart() uint32 {
	if p.dispcnt&dispMode >= 3 {
		return 0x14000
	}
	return 0x10000
}

// stepPPU は、HBlank に入る処理か、次のラインに移る処理をする。
func (b *bus) stepPPU() {
	if b.ppu.dispstat&statHBlank == 0 {
		b.enterHBlank()
		return
	}
	b.nextLine()
}

func (b *bus) enterHBlank() {
	p := &b.ppu
	p.nextAt += cyclesPerLine - hblankStart
	p.dispstat |= statHBlank
	if p.line < screenHeight {
		if !p.skip {
			b.drawLine()
		}
		b.dma.trigger(dmaAtHBlank)
	}
	if p.dispstat&statHBlankIRQ != 0 {
		b.request(intHBlank)
	}
}

func (b *bus) nextLine() {
	p := &b.ppu
	p.nextAt += hblankStart
	p.dispstat &^= statHBlank
	p.line++
	switch p.line {
	case screenHeight:
		p.frameDone = true
		p.dispstat |= statVBlank
		b.dma.trigger(dmaAtVBlank)
		if p.dispstat&statVBlankIRQ != 0 {
			b.request(intVBlank)
		}
	case linesPerFrame - 1:
		p.dispstat &^= statVBlank
	case linesPerFrame:
		p.line = 0
	}
	if p.updateVCount() && p.dispstat&statVCountIRQ != 0 {
		b.request(intVCount)
	}
}

// drawLine は今のラインを描く。
func (b *bus) drawLine() {
	p := &b.ppu
	out := p.frame.Pix[p.line*p.frame.Stride:][:screenWidth*bytesPerRGBA]
	if p.dispcnt&dispForcedBlank != 0 {
		fillLine(out, colorWhite)
		return
	}
	backdrop := b.color(0)
	if p.dispcnt&dispBG2 == 0 { // ビットマップは BG2 として出る
		fillLine(out, backdrop)
		return
	}
	switch p.dispcnt & dispMode {
	case 3:
		b.drawDirect(out, b.vram[p.line*screenWidth*2:])
	case 4:
		row := b.vram[p.frameOffset()+p.line*screenWidth:]
		for x := range screenWidth {
			putPixel(out, x, b.color(int(row[x])))
		}
	case 5:
		fillLine(out, backdrop)
		if p.line < mode5Height {
			b.drawDirect(out[:mode5Width*bytesPerRGBA], b.vram[p.frameOffset()+p.line*mode5Width*2:])
		}
	default: // タイルの背景はまだ描けない（docs/development/roadmap.md）
		fillLine(out, backdrop)
	}
}

// frameOffset は、モード 4・5 で出すフレームの、VRAM の中の位置を返す。
func (p *ppu) frameOffset() int {
	if p.dispcnt&dispFrame1 != 0 {
		return bitmapFrame1
	}
	return 0
}

// drawDirect は、15 ビット色が並んだ row を out に描く。
func (b *bus) drawDirect(out, row []byte) {
	for x := range len(out) / bytesPerRGBA {
		putPixel(out, x, binary.LittleEndian.Uint16(row[x*2:]))
	}
}

// color はパレットの i 番の色を返す。
func (b *bus) color(i int) uint16 {
	return binary.LittleEndian.Uint16(b.palette[i*2:])
}

func fillLine(out []byte, color uint16) {
	for x := range len(out) / bytesPerRGBA {
		putPixel(out, x, color)
	}
}

func putPixel(out []byte, x int, color uint16) {
	binary.LittleEndian.PutUint32(out[x*bytesPerRGBA:], rgbaTable[color&colorMask])
}
