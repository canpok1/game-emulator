package gb

// 仕様: docs/spec/gb/cartridge.md の「MBC1」

const (
	// mbc1Bank1Mask は ROM のバンク番号の 5 ビットのレジスタ（$2000〜$3FFF）。
	mbc1Bank1Mask = 0x1F
	// mbc1Bank2Mask は 2 ビットのレジスタ（$4000〜$5FFF）。
	mbc1Bank2Mask = 0x03
	// mbc1Bank2Shift は 2 ビットのレジスタが ROM のバンク番号の何ビット目から効くか。
	mbc1Bank2Shift = 5
)

// mbc1 は MBC1 のカートリッジ。ROM は最大 2MB、RAM は最大 32KB。
// 複数のゲームを 1 本にまとめたもの（MBC1M。2 ビットのレジスタが bit 4〜5 に効く）は見分けずに、ふつうの MBC1 として扱う。
type mbc1 struct {
	rom     []byte
	romMask int // ROM のバンク数 − 1（バンク番号を ROM の大きさで切り捨てる）
	ram     *extRAM
	bank1   byte // 5 ビットのレジスタ
	bank2   byte // 2 ビットのレジスタ
	mode    byte // バンクのモード（bit 0）
}

// newMBC1 は rom（parseHeader で確かめた大きさのもの）と外部 RAM を差した MBC1 を作る。レジスタはすべて 0 で始まる。
func newMBC1(rom []byte, ram *extRAM) *mbc1 {
	return &mbc1{rom: rom, romMask: len(rom)/romBankSize - 1, ram: ram}
}

// read は ROM か外部 RAM を読む。
func (c *mbc1) read(addr uint16) byte {
	switch {
	case addr < romBankSize:
		return c.rom[c.lowBank()*romBankSize+int(addr)]
	case addr < romOnlySize:
		return c.rom[c.highBank()*romBankSize+int(addr-romBankSize)]
	default:
		return c.ram.read(c.ramBank(), addr)
	}
}

// write は $0000〜$7FFF ならレジスタに、$A000〜$BFFF なら外部 RAM に書く。
func (c *mbc1) write(addr uint16, data byte) {
	switch {
	case addr < 0x2000:
		c.ram.setEnable(data)
	case addr < 0x4000:
		c.bank1 = data & mbc1Bank1Mask
	case addr < 0x6000:
		c.bank2 = data & mbc1Bank2Mask
	case addr < romOnlySize:
		c.mode = data & 1
	default:
		c.ram.write(c.ramBank(), addr, data)
	}
}

// lowBank は $0000〜$3FFF に出す ROM のバンク。モード 1 なら 2 ビットのレジスタが効く。
func (c *mbc1) lowBank() int {
	if c.mode == 0 {
		return 0
	}
	return (int(c.bank2) << mbc1Bank2Shift) & c.romMask
}

// highBank は $4000〜$7FFF に出す ROM のバンク。5 ビットのレジスタが 0 なら 1 として扱う。
// 実機はこの読み替えを 5 ビットのレジスタの値だけで行うので、ROM の大きさで切り捨てる前に判定する（docs/spec/gb/cartridge.md の MBC1）。
func (c *mbc1) highBank() int {
	b1 := c.bank1
	if b1 == 0 {
		b1 = 1
	}
	return (int(c.bank2)<<mbc1Bank2Shift | int(b1)) & c.romMask
}

// ramBank は $A000〜$BFFF に出す RAM のバンク。モード 0 なら 0、モード 1 なら 2 ビットのレジスタ。
func (c *mbc1) ramBank() int {
	if c.mode == 0 {
		return 0
	}
	return int(c.bank2)
}

// battery は電池付きの外部 RAM を返す。電池が無ければ nil。
func (c *mbc1) battery() batteryStore {
	return batteryOf(c.ram)
}

// advance は何もしない（時計が無い）。
func (*mbc1) advance(int) {}
