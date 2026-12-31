package gba

// 仕様: docs/spec/gba/memory-map.md の「I/O レジスタ」「使われていない場所の読み出し」

const (
	ioSize = 0x400
	// ioMask は I/O レジスタのアドレスから、先頭からの位置を取り出す
	ioMask = 0xFFFFFF
	// memoryControlInitial は $04000800 の電源投入時の値
	memoryControlInitial = 0x0D000020
	// waitcntMask は WAITCNT の書けるビット（bit 13 は未使用、bit 15 は読むだけ）
	waitcntMask = 0x5FFF
	// haltcntStop は、HALTCNT の STOP のビット（POSTFLG と合わせた 16 ビットの中の位置）。0 なら HALT
	haltcntStop = 1 << 15
)

// I/O レジスタの、先頭（$04000000）からの位置。
const (
	regDISPCNT  = 0x000
	regDISPSTAT = 0x004
	regVCOUNT   = 0x006
	regBG0CNT   = 0x008
	regBG0HOFS  = 0x010
	regWININ    = 0x048
	regMOSAIC   = 0x04C
	regBLDCNT   = 0x050
	regBLDY     = 0x054
	regSOUND    = 0x060
	regFIFO     = 0x0A0

	regDMA0      = 0x0B0
	regDMAEnd    = 0x0E0
	regTimer0    = 0x100
	regTimers    = 0x110 // タイマーのレジスタの終わり
	regSerial    = 0x120
	regKEYINPUT  = 0x130
	regKEYCNT    = 0x132
	regRCNT      = 0x134
	regSerialEnd = 0x15A

	regIE      = 0x200
	regIF      = 0x202
	regWAITCNT = 0x204
	regIME     = 0x208
	regPOSTFLG = 0x300 // 上位の 8 ビット（$301）は HALTCNT

	regMemoryControl = 0x800
)

// ioRegisters は、どの部品のものでもない I/O レジスタ。
type ioRegisters struct {
	// stored は、まだ作っていない部品（タイルの背景・特殊効果・音・通信）のレジスタに書いた値。読むと同じ値を返す
	stored  [ioSize / 2]uint16
	waitcnt uint16
	// postflg は POSTFLG（$300）。同じ 16 ビットの上位の HALTCNT（$301）は書くだけなので、値を持たない
	postflg       uint16
	memoryControl uint32
}

// readIO32 は、addr からの 32 ビットのまとまりを読む。まとまりの全部が読めないときだけ、openBus の値になる。
func (b *bus) readIO32(addr uint32) uint32 {
	if addr&0xFFFF == regMemoryControl {
		return b.io.memoryControl
	}
	lo, loOK := b.readIO16(addr & ioMask)
	hi, hiOK := b.readIO16(addr&ioMask + 2)
	if !loOK && !hiOK {
		return b.openBus()
	}
	return uint32(lo) | uint32(hi)<<16
}

// readIO16 は、先頭から off の位置にある 16 ビットのレジスタを読む。読めないレジスタなら ok が false。
func (b *bus) readIO16(off uint32) (v uint16, ok bool) {
	switch {
	case off == regDISPCNT:
		return b.ppu.dispcnt, true
	case off == regDISPSTAT:
		return b.ppu.dispstat, true
	case off == regVCOUNT:
		return uint16(b.ppu.line), true
	case off >= regDMA0 && off < regDMAEnd:
		return b.dma.read(off - regDMA0)
	case off >= regTimer0 && off < regTimers:
		b.overflowTimers()
		return b.timers.read(off-regTimer0, b.clk.now), true
	case off == regKEYINPUT:
		return b.keys.input, true
	case off == regKEYCNT:
		return b.keys.control, true
	case off == regIE:
		return b.intr.enable, true
	case off == regIF:
		return b.intr.flag, true
	case off == regWAITCNT:
		return b.io.waitcnt, true
	case off == regIME:
		return b.intr.master, true
	case off == regPOSTFLG:
		return b.io.postflg, true
	case isStoredReadable(off):
		return b.io.stored[off/2], true
	default:
		return 0, false
	}
}

// isStoredReadable は、まだ作っていない部品のレジスタのうち、読めるものかを返す。
func isStoredReadable(off uint32) bool {
	return off < regBG0HOFS ||
		off >= regWININ && off < regMOSAIC ||
		off >= regBLDCNT && off < regBLDY ||
		off >= regSOUND && off < regFIFO ||
		off >= regSerial && off < regSerialEnd
}

// writeIO16 は、addr にある 16 ビットのレジスタのうち、mask のビットに v を書く。
func (b *bus) writeIO16(addr uint32, v, mask uint16) {
	off := addr & ioMask
	switch {
	case off == regDISPCNT:
		b.ppu.writeDISPCNT(v, mask)
	case off == regDISPSTAT:
		b.ppu.writeDISPSTAT(v, mask)
	case off == regVCOUNT, off == regKEYINPUT: // 読むだけ
	case off >= regDMA0 && off < regDMAEnd:
		if b.dma.write(off-regDMA0, v, mask) {
			b.clk.yield()
		}
	case off >= regTimer0 && off < regTimers:
		b.overflowTimers()
		b.timers.write(off-regTimer0, v, mask, b.clk.now)
		b.clk.yield()
	case off == regKEYCNT:
		merge(&b.keys.control, v, mask&keyControlMask)
		b.checkKeys()
	case off == regIE:
		merge(&b.intr.enable, v, mask&interruptMask)
		b.updateInterrupt()
	case off == regIF:
		b.intr.flag &^= v & mask
		b.updateInterrupt()
	case off == regWAITCNT:
		merge(&b.io.waitcnt, v, mask&waitcntMask)
		b.wait.setWAITCNT(b.io.waitcnt)
		b.cpu.updateCodeWait(b.cpu.r[regPC])
	case off == regIME:
		merge(&b.intr.master, v, mask&1)
		b.updateInterrupt()
	case off == regPOSTFLG:
		b.io.postflg |= v & mask & 1
		if mask&0xFF00 != 0 {
			b.halt(v&haltcntStop != 0)
		}
	case off < ioSize:
		merge(&b.io.stored[off/2], v, mask)
	}
}

// merge は、*r のうち mask のビットだけを v に変える。
func merge(r *uint16, v, mask uint16) {
	*r = *r&^mask | v&mask
}

// writeMemoryControl は $04000800 に書く。32 ビットの書き込みだけを受け付ける。
func (b *bus) writeMemoryControl(v uint32) {
	b.io.memoryControl = v
	b.wait.setEWRAM(int64(15 - v>>24&0xF))
	b.cpu.updateCodeWait(b.cpu.r[regPC])
}
