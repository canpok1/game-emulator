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
	dispHBlankFree  = 1 << 5 // HBlank のあいだ OAM を使えるようにする
	dispOBJ1D       = 1 << 6 // スプライトのタイルを 1 次元に並べる
	dispForcedBlank = 1 << 7
	dispBG0         = 1 << 8 // 背景 n は 8 + n ビット目
	dispOBJ         = 1 << 12
	dispWindow0     = 1 << 13 // WIN1 は次のビット
	dispWindow1     = 1 << 14
	dispOBJWindow   = 1 << 15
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
	greenSwap         uint16 // 値を持つだけで、効かない
	bg                [bgCount]background
	affine            [2]affineBG // BG2・BG3
	windows           windows
	mosaic            uint16
	blend             blend
	lines             lineBuffers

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
		p.stepAffine() // 描き終えたので、次のラインの位置にする。見えるラインのぶんだけ進める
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
		p.reloadAffine()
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
		for x := range screenWidth {
			putPixel(out, x, colorWhite)
		}
		return
	}
	for x, c := range b.composeLine() {
		putPixel(out, x, uint16(c)) // 色だけにする
	}
}

func putPixel(out []byte, x int, color uint16) {
	binary.LittleEndian.PutUint32(out[x*bytesPerRGBA:], rgbaTable[color&colorMask])
}
