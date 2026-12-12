package gb

// 仕様: docs/spec/gb/memory-map.md

// CPU から見たアドレスの範囲の先頭。
const (
	vramStart     = 0x8000 // VRAM（8KB）
	extRAMStart   = 0xA000 // カートリッジの外部 RAM（8KB）
	wramStart     = 0xC000 // WRAM（8KB）
	echoStart     = 0xE000 // エコー RAM（$C000〜$DDFF と同じものが見える）
	oamStart      = 0xFE00 // OAM（160 バイト）
	unusableStart = 0xFEA0 // 使えない領域
	ioStart       = 0xFF00 // I/O レジスタ
	hramStart     = 0xFF80 // HRAM（127 バイト）
	ieAddr        = 0xFFFF // IE（割り込みの許可）

	ifAddr = 0xFF0F // IF（割り込みの要求）
)

// bus は CPU から見た 16 ビットのアドレス空間。アドレスごとに読み書きの行き先を振り分ける。
type bus struct {
	cart cartridge
	vram [extRAMStart - vramStart]byte
	wram [echoStart - wramStart]byte
	oam  [unusableStart - oamStart]byte
	hram [ieAddr - hramStart]byte

	intr  interrupts
	timer timer
	dma   dma
}

// 電源投入（起動 ROM のあと）の I/O レジスタの値（docs/spec/gb/memory-map.md の「電源投入時の I/O レジスタ」）。
const (
	// powerOnSystemCounter は電源投入時のシステムカウンタ。上位 8 ビット（DIV）は $AB。
	// 下位 6 ビット（DIV が次に進むまでの位置）は Pan Docs に無いので、mooneye-test-suite の boot_div-dmgABCmgb に合わせた。
	powerOnSystemCounter = 0x2AF2
	powerOnIF            = 0x01 // 読むと $E1
	powerOnDMA           = 0xFF
)

// newBus は cart を差したバスを作る。RAM の中身は 0 で始め、I/O レジスタは電源投入時の値にする。
func newBus(cart cartridge) *bus {
	b := &bus{cart: cart}
	b.intr.flag = powerOnIF
	b.timer = timer{counter: powerOnSystemCounter, intr: &b.intr}
	b.dma.reg = powerOnDMA
	return b
}

// tick は I/O の部品（タイマー・OAM DMA）を 1 M サイクル進める。
func (b *bus) tick() {
	b.timer.tick()
	b.dma.tick(b.read, &b.oam)
}

// readIO は I/O レジスタ addr（$FF00〜$FF7F）を読む。まだ作っていない部品と表に無いアドレスは openBus。
func (b *bus) readIO(addr uint16) byte {
	switch {
	case addr >= divAddr && addr <= tacAddr:
		return b.timer.read(addr)
	case addr == ifAddr:
		return b.intr.readFlag()
	case addr == dmaAddr:
		return b.dma.reg
	default:
		return openBus
	}
}

// writeIO は I/O レジスタ addr（$FF00〜$FF7F）に書く。まだ作っていない部品と表に無いアドレスへの書き込みは無視する。
func (b *bus) writeIO(addr uint16, data byte) {
	switch {
	case addr >= divAddr && addr <= tacAddr:
		b.timer.write(addr, data)
	case addr == ifAddr:
		b.intr.writeFlag(data)
	case addr == dmaAddr:
		b.dma.write(data)
	}
}

// read は addr を読む。
//
// 使えない領域（$FEA0〜$FEFF）は、PPU が OAM を使っていないときの値 $00 を返す。PPU がまだ無いので、
// PPU が OAM を使っているあいだ（モード 2・3）に $FF を返す振る舞いは、PPU と一緒に足す。
func (b *bus) read(addr uint16) byte {
	switch {
	case addr < vramStart:
		return b.cart.read(addr)
	case addr < extRAMStart:
		return b.vram[addr-vramStart]
	case addr < wramStart:
		return b.cart.read(addr)
	case addr < echoStart:
		return b.wram[addr-wramStart]
	case addr < oamStart:
		return b.wram[addr-echoStart]
	case addr < unusableStart:
		return b.oam[addr-oamStart]
	case addr < ioStart:
		return 0x00
	case addr < hramStart:
		return b.readIO(addr)
	case addr < ieAddr:
		return b.hram[addr-hramStart]
	default:
		return b.intr.enable
	}
}

// write は addr に書く。使えない領域への書き込みは無視する。
func (b *bus) write(addr uint16, data byte) {
	switch {
	case addr < vramStart:
		b.cart.write(addr, data)
	case addr < extRAMStart:
		b.vram[addr-vramStart] = data
	case addr < wramStart:
		b.cart.write(addr, data)
	case addr < echoStart:
		b.wram[addr-wramStart] = data
	case addr < oamStart:
		b.wram[addr-echoStart] = data
	case addr < unusableStart:
		b.oam[addr-oamStart] = data
	case addr < ioStart:
		// 使えない領域
	case addr < hramStart:
		b.writeIO(addr, data)
	case addr < ieAddr:
		b.hram[addr-hramStart] = data
	default:
		b.intr.enable = data
	}
}
