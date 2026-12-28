package gb

// 仕様: docs/spec/gb/cartridge.md の「MBC5」

const (
	// mbc5RAMBankMask は RAM のバンク番号（$4000〜$5FFF の bit 0〜3）。
	mbc5RAMBankMask = 0x0F
	// mbc5RumbleBit は振動付きのカートリッジで、$4000〜$5FFF の振動のモーターのビット（RAM のバンクには使わない）。
	mbc5RumbleBit = 0x08
)

// mbc5 は MBC5 のカートリッジ。ROM は最大 8MB、RAM は最大 128KB。振動のモーターは真似ない。
type mbc5 struct {
	rom     []byte
	romMask int // ROM のバンク数 − 1
	ram     *extRAM
	rumble  bool // 振動付き（$4000〜$5FFF の bit 3 は RAM のバンクに使わない）
	romBank int  // ROM のバンク番号（9 ビット）。0 は本当にバンク 0
	ramBank int
}

// newMBC5 は rom（parseHeader で確かめた大きさのもの）と外部 RAM を差した MBC5 を作る。
// 電源投入時の ROM のバンク番号は Pan Docs に無いので、MBC1 と同じく 1 で始める（docs/spec/gb/cartridge.md の MBC5）。
func newMBC5(rom []byte, ram *extRAM, rumble bool) *mbc5 {
	return &mbc5{rom: rom, romMask: len(rom)/romBankSize - 1, ram: ram, rumble: rumble, romBank: 1}
}

// read は ROM か外部 RAM を読む。$0000〜$3FFF はバンク 0 に固定。
func (c *mbc5) read(addr uint16) byte {
	switch {
	case addr < romBankSize:
		return c.rom[addr]
	case addr < romOnlySize:
		return c.rom[(c.romBank&c.romMask)*romBankSize+int(addr-romBankSize)]
	default:
		return c.ram.read(c.ramBank, addr)
	}
}

// write は $0000〜$7FFF ならレジスタに、$A000〜$BFFF なら外部 RAM に書く。$6000〜$7FFF には何も無い。
func (c *mbc5) write(addr uint16, data byte) {
	switch {
	case addr < 0x2000:
		c.ram.setEnable(data)
	case addr < 0x3000:
		c.romBank = c.romBank&0x100 | int(data)
	case addr < 0x4000:
		c.romBank = c.romBank&0xFF | int(data&1)<<8
	case addr < 0x6000:
		mask := byte(mbc5RAMBankMask)
		if c.rumble {
			mask &^= mbc5RumbleBit
		}
		c.ramBank = int(data & mask)
	case addr < romOnlySize:
		// $6000〜$7FFF にはレジスタが無い
	default:
		c.ram.write(c.ramBank, addr, data)
	}
}

// battery は電池付きの外部 RAM を返す。電池が無ければ nil。
func (c *mbc5) battery() batteryStore {
	return batteryOf(c.ram)
}

// advance は何もしない（時計が無い）。
func (*mbc5) advance(int) {}
