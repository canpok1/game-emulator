package gba

import "math/bits"

// 仕様: docs/spec/gba/dma.md

const (
	dmaCount = 4
	// dmaRegisters は DMA 1 本のレジスタの大きさ
	dmaRegisters = 12
	dmaLast      = dmaCount - 1
	// dmaLengthMax は写す回数の最大（DMA3。DMA0〜2 はこれより少ない）
	dmaLengthMax = 1 << 16
)

// CNT_H のビット。
const (
	dmaRepeat      = 1 << 9
	dmaWord        = 1 << 10
	dmaIRQ         = 1 << 14
	dmaEnable      = 1 << 15
	dmaControlMask = 0xFFE0
	dmaGamePakDRQ  = 1 << 11 // DMA3 だけにある。値を持つだけで、まだ効かない
)

// アドレスの動かし方（CNT_H の bit 5〜6・7〜8）。
const (
	dmaDecrement = 1
	dmaFixed     = 2
	dmaReload    = 3 // 写し先だけ
)

// 始めるとき（CNT_H の bit 12〜13）。dmaSpecial は、DMA1・2 では音の FIFO が続きを頼んだとき。DMA3 のビデオキャプチャはまだ始まらない。
const (
	dmaImmediate = 0
	dmaAtVBlank  = 1
	dmaAtHBlank  = 2
	dmaSpecial   = 3
)

// dmaChannel は DMA 1 本。
type dmaChannel struct {
	// source・dest・length・control はレジスタ（SAD・DAD・CNT_L・CNT_H）
	source, dest    uint32
	length, control uint16

	// src・dst・left は写している最中の写し元・写し先・残りの回数。写し終えると left は 0 になる
	src, dst, left uint32
	// started は、1 回目を写したあとか（1 回目は N、続きは S）
	started bool
}

// dmaController は DMA 4 本。
type dmaController struct {
	ch [dmaCount]dmaChannel
	// active は写している DMA のビット
	active uint8
}

// addressMask は DMA i の写し元・写し先のアドレスで使うビットを返す。
func addressMask(i int) (source, dest uint32) {
	source, dest = 1<<28-1, 1<<27-1
	if i == 0 {
		source = 1<<27 - 1
	}
	if i == dmaLast {
		dest = 1<<28 - 1
	}
	return source, dest
}

func (d *dmaController) read(off uint32) (v uint16, ok bool) {
	c := &d.ch[off/dmaRegisters]
	switch off % dmaRegisters {
	case 8: // 回数は書くだけで、設定と同じ 32 ビットのまとまりにあるので 0 が読める
		return 0, true
	case 10:
		return c.control, true
	default:
		return 0, false
	}
}

// write は、DMA のレジスタの先頭から off の位置に書く。すぐ始まるなら true を返す。
func (d *dmaController) write(off uint32, v, mask uint16) bool {
	i := int(off / dmaRegisters)
	c := &d.ch[i]
	switch off % dmaRegisters {
	case 0, 2:
		mergeHalf(&c.source, off%dmaRegisters, v, mask)
	case 4, 6:
		mergeHalf(&c.dest, off%dmaRegisters-4, v, mask)
	case 8:
		merge(&c.length, v, mask)
	default:
		return d.writeControl(i, v, mask)
	}
	return false
}

// mergeHalf は、32 ビットのレジスタの下位（half = 0）か上位（half = 2）の 16 ビットに書く。
func mergeHalf(r *uint32, half uint32, v, mask uint16) {
	shift := half * 8
	*r = *r&^(uint32(mask)<<shift) | uint32(v&mask)<<shift
}

func (d *dmaController) writeControl(i int, v, mask uint16) bool {
	c := &d.ch[i]
	wasEnabled := c.control&dmaEnable != 0
	mask &= dmaControlMask
	if i != dmaLast {
		mask &^= dmaGamePakDRQ
	}
	merge(&c.control, v, mask)
	if c.control&dmaEnable == 0 {
		d.active &^= 1 << i
		return false
	}
	if wasEnabled {
		return false
	}
	sourceMask, destMask := addressMask(i)
	c.src, c.dst = c.source&sourceMask, c.dest&destMask
	c.left = c.count(i)
	c.started = false
	if c.timing() != dmaImmediate {
		return false
	}
	d.active |= 1 << i
	return true
}

func (c *dmaChannel) timing() uint16 {
	return c.control >> 12 & 3
}

// feedsFIFO は、音の FIFO に続きを写す DMA かを返す。回数・幅・写し先の動かし方の設定によらず、32 ビットを 4 回、同じ場所に写す。
func (c *dmaChannel) feedsFIFO(i int) bool {
	return (i == 1 || i == 2) && c.timing() == dmaSpecial
}

// count は写す回数を返す。CNT_L の 0 は最大の回数。
func (c *dmaChannel) count(i int) uint32 {
	if c.feedsFIFO(i) {
		return fifoTransfers
	}
	limit := uint32(1 << 14)
	if i == dmaLast {
		limit = dmaLengthMax
	}
	if n := uint32(c.length) & (limit - 1); n != 0 {
		return n
	}
	return limit
}

// trigger は、timing で始まる DMA を始める。
func (d *dmaController) trigger(timing uint16) {
	for i := range d.ch {
		c := &d.ch[i]
		if c.control&dmaEnable == 0 || c.timing() != timing {
			continue
		}
		d.start(i)
	}
}

// start は DMA i を始める。繰り返しの 2 回目からは、回数と写し先を入れ直す。
func (d *dmaController) start(i int) {
	c := &d.ch[i]
	d.active |= 1 << i
	if c.left != 0 { // 1 回目か、まだ写している途中
		return
	}
	c.left = c.count(i)
	if c.control>>5&3 == dmaReload {
		_, mask := addressMask(i)
		c.dst = c.dest & mask
	}
}

// triggerFIFO は、I/O レジスタの先頭から fifo の位置にある音の FIFO に写す DMA を始める。始めたら true を返す。
func (d *dmaController) triggerFIFO(fifo uint32) bool {
	started := false
	for i := range d.ch {
		c := &d.ch[i]
		if c.control&dmaEnable != 0 && c.feedsFIFO(i) && regionOf(c.dst) == regionIO && c.dst&ioMask == fifo {
			d.start(i)
			started = true
		}
	}
	return started
}

// runDMA は、写している DMA のうち番号のいちばん小さいものを、次のイベントの時刻か終わりまで進める。
func (b *bus) runDMA() {
	i := bits.TrailingZeros8(b.dma.active)
	c := &b.dma.ch[i]
	size := uint32(2)
	if c.control&dmaWord != 0 {
		size = 4
	}
	srcStep := dmaStep(c.control>>7&3, size)
	dstStep := dmaStep(c.control>>5&3, size)
	if c.feedsFIFO(i) {
		size, srcStep, dstStep = 4, dmaStep(c.control>>7&3, 4), 0
	}
	if i == dmaLast && !c.started && b.cart.eepromAt(c.dst) {
		b.cart.eeprom.begin(int(c.left)) // ビット列の長さは DMA の回数で決まる
	}
	for {
		b.transfer(c, size)
		c.src += srcStep
		c.dst += dstStep
		c.left--
		if c.left == 0 {
			b.finishDMA(i)
			return
		}
		if b.clk.now >= b.clk.next {
			return
		}
	}
}

// transfer は 1 回ぶんを写す。
func (b *bus) transfer(c *dmaChannel, size uint32) {
	b.clk.now += b.wait.dmaCycles(c.src, size, c.started) + b.wait.dmaCycles(c.dst, size, c.started)
	if !c.started {
		c.started = true
		b.clk.now += 2 // 準備
		if usesGamePakBus(regionOf(c.src)) && usesGamePakBus(regionOf(c.dst)) {
			b.clk.now += 2
		}
	}
	if size == 4 {
		b.write32(c.dst&^3, b.read32(c.src&^3))
		return
	}
	b.write16(c.dst&^1, b.read16(c.src&^1))
}

// dmaCycles は、DMA が addr を 1 回読み書きするサイクル数を返す。sequential は 2 回目からか（S で数える）。
func (w *waitStates) dmaCycles(addr, size uint32, sequential bool) int64 {
	region := regionOf(addr)
	if isROM(region) && addr&^(size-1)&romBlockMask == 0 {
		sequential = false
	}
	switch {
	case size == 4 && sequential:
		return w.s32[region]
	case size == 4:
		return w.n32[region]
	case sequential:
		return w.s16[region]
	default:
		return w.n16[region]
	}
}

// dmaStep は、1 回写すごとにアドレスに足す値を返す。
func dmaStep(mode uint16, size uint32) uint32 {
	switch mode {
	case dmaDecrement:
		return -size
	case dmaFixed:
		return 0
	default:
		return size
	}
}

// finishDMA は DMA i の終わりの処理をする。
func (b *bus) finishDMA(i int) {
	c := &b.dma.ch[i]
	b.dma.active &^= 1 << i
	c.started = false
	b.cpu.fetchN = true
	if c.control&dmaRepeat == 0 || c.timing() == dmaImmediate {
		c.control &^= dmaEnable
	}
	if c.control&dmaIRQ != 0 {
		b.request(intDMA0 << i)
	}
}
