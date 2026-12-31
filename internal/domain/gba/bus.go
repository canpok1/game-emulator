package gba

import "encoding/binary"

// 仕様: docs/spec/gba/memory-map.md

const (
	ewramSize   = 256 << 10
	iwramSize   = 32 << 10
	paletteSize = 1 << 10
	vramSize    = 96 << 10
	oamSize     = 1 << 10

	// vramMirror は VRAM が繰り返す単位、vramTail はその最後の、1 つ前と同じ中身が見える部分の大きさ
	vramMirror = 128 << 10
	vramTail   = 32 << 10
)

// bus はメモリと部品をつなぐ。cpuBus を満たす。
type bus struct {
	clk  clock
	wait *waitStates
	cpu  *cpu

	bios  []byte
	ewram [ewramSize]byte
	iwram [iwramSize]byte
	vram  [vramSize]byte
	oam   [oamSize]byte
	// palette はパレット RAM
	palette [paletteSize]byte
	cart    *cartridge

	io     ioRegisters
	ppu    ppu
	apu    apu
	timers timers
	dma    dmaController
	intr   interrupts
	keys   keypad
	// stopped は STOP で止まっているか
	stopped bool
}

func newBus(cart *cartridge) *bus {
	b := &bus{bios: biosImage, cart: cart, wait: newWaitStates()}
	b.io.memoryControl = memoryControlInitial
	b.ppu.powerOn()
	b.apu.powerOn()
	b.timers.powerOn()
	b.cpu = newCPU(b, &b.clk, b.wait)
	return b
}

// vramOffset は、アドレスを VRAM の中の位置にする。
func vramOffset(addr uint32) uint32 {
	off := addr % vramMirror
	if off >= vramSize {
		off -= vramTail
	}
	return off
}

// memory は、そのまま読める場所なら、addr の場所のメモリとその中の位置を返す。無ければ nil。
func (b *bus) memory(addr uint32) (mem []byte, off uint32) {
	switch regionOf(addr) {
	case regionEWRAM:
		return b.ewram[:], addr % ewramSize
	case regionIWRAM:
		return b.iwram[:], addr % iwramSize
	case regionPalette:
		return b.palette[:], addr % paletteSize
	case regionVRAM:
		return b.vram[:], vramOffset(addr)
	case regionOAM:
		return b.oam[:], addr % oamSize
	default:
		if !isROM(regionOf(addr)) {
			return nil, 0
		}
		if off := addr % romWindow; off < uint32(len(b.cart.rom)) && !b.cart.eepromAt(addr) {
			return b.cart.rom, off
		}
	}
	return nil, 0
}

// codeWindow は cpuBus を満たす。
func (b *bus) codeWindow(addr uint32) (mem []byte, base uint32) {
	if addr < biosSize {
		return b.bios, biosStart
	}
	mem, off := b.memory(addr)
	return mem, addr - off
}

func (b *bus) fetch16(addr uint32) uint32 { return b.read16(addr) }
func (b *bus) fetch32(addr uint32) uint32 { return b.read32(addr) }

func (b *bus) read32(addr uint32) uint32 {
	if usesSRAM(addr) {
		return uint32(b.cart.readSRAM(addr)) * 0x01010101
	}
	addr &^= 3
	if mem, off := b.memory(addr); mem != nil {
		return binary.LittleEndian.Uint32(mem[off:])
	}
	return b.readSpecial(addr)
}

func (b *bus) read16(addr uint32) uint32 {
	if usesSRAM(addr) {
		return uint32(b.cart.readSRAM(addr)) * 0x0101
	}
	addr &^= 1
	if mem, off := b.memory(addr); mem != nil {
		return uint32(binary.LittleEndian.Uint16(mem[off:]))
	}
	return b.readSpecial(addr) >> ((addr & 2) * 8) & 0xFFFF
}

func (b *bus) read8(addr uint32) uint32 {
	if usesSRAM(addr) {
		return uint32(b.cart.readSRAM(addr))
	}
	if mem, off := b.memory(addr); mem != nil {
		return uint32(mem[off])
	}
	return b.readSpecial(addr) >> ((addr & 3) * 8) & 0xFF
}

// readSpecial は、そのまま読めるメモリでない場所の、addr を含む 32 ビットのまとまりを返す。
func (b *bus) readSpecial(addr uint32) uint32 {
	switch region := regionOf(addr); {
	case addr < biosSize:
		if b.cpu.r[regPC] < biosSize {
			return binary.LittleEndian.Uint32(b.bios[addr&^3:])
		}
		return b.cpu.biosLatch
	case region == regionIO:
		return b.readIO32(addr &^ 3)
	case b.cart.eepromAt(addr):
		return b.cart.eeprom.read() * 0x00010001 // 上位と下位のどちらの 16 ビットを読んでも同じ
	case isROM(region):
		// ROM の終わりより先は、アドレスを 2 で割った値が見える
		half := (addr &^ 3) / 2
		return half&0xFFFF | ((half+1)&0xFFFF)<<16
	default:
		return b.openBus()
	}
}

// openBus は、何も無い場所を読んだときの値（CPU が最後に先読みした命令）を返す。
// 命令が 16 ビットの Thumb では、残りの 16 ビットに何が見えるかが、命令のある場所のバスの作りで変わる（GBATEK の表のとおり）。
func (b *bus) openBus() uint32 {
	c := b.cpu
	last := c.pipe[1]
	if !c.thumb {
		return last
	}
	pc := c.r[regPC] // 実行中の命令 + 4
	aligned := pc&2 == 0
	switch regionOf(pc) {
	case regionBIOS, regionOAM:
		if aligned {
			return last | c.peek16(pc+2)<<16
		}
		return c.pipe[0] | last<<16
	case regionIWRAM:
		if aligned {
			return last | c.pipe[0]<<16
		}
		return c.pipe[0] | last<<16
	default:
		return last | last<<16
	}
}

func (b *bus) write32(addr, v uint32) {
	if usesSRAM(addr) {
		b.cart.writeSRAM(addr, byte(v>>((addr&3)*8)))
		return
	}
	switch regionOf(addr) {
	case regionIO:
		addr &^= 3
		if addr&0xFFFF == regMemoryControl {
			b.writeMemoryControl(v)
			return
		}
		b.writeIO16(addr, uint16(v), 0xFFFF)
		b.writeIO16(addr+2, uint16(v>>16), 0xFFFF)
	default:
		if mem, off := b.memory(addr &^ 3); mem != nil && !isROM(regionOf(addr)) {
			binary.LittleEndian.PutUint32(mem[off:], v)
		}
	}
}

func (b *bus) write16(addr, v uint32) {
	if usesSRAM(addr) {
		b.cart.writeSRAM(addr, byte(v>>((addr&1)*8)))
		return
	}
	switch regionOf(addr) {
	case regionIO:
		b.writeIO16(addr&^1, uint16(v), 0xFFFF)
	case regionEEPROM:
		if b.cart.eepromAt(addr) {
			b.cart.eeprom.write(byte(v))
		}
	default:
		if mem, off := b.memory(addr &^ 1); mem != nil && !isROM(regionOf(addr)) {
			binary.LittleEndian.PutUint16(mem[off:], uint16(v))
		}
	}
}

func (b *bus) write8(addr, v uint32) {
	if usesSRAM(addr) {
		b.cart.writeSRAM(addr, byte(v))
		return
	}
	switch regionOf(addr) {
	case regionEWRAM:
		b.ewram[addr%ewramSize] = byte(v)
	case regionIWRAM:
		b.iwram[addr%iwramSize] = byte(v)
	case regionIO:
		shift := (addr & 1) * 8
		b.writeIO16(addr&^1, uint16((v&0xFF)<<shift), 0xFF<<shift)
	case regionPalette:
		b.write16(addr, (v&0xFF)*0x0101)
	case regionVRAM:
		// スプライトの VRAM には 8 ビットで書けない
		if vramOffset(addr) < b.ppu.objectVRAMStart() {
			b.write16(addr, (v&0xFF)*0x0101)
		}
	}
}

// usesSRAM は、addr がカートリッジの SRAM の場所かを返す。
func usesSRAM(addr uint32) bool {
	return regionOf(addr) >= regionSRAM
}
