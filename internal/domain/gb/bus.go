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
)

// bus は CPU から見た 16 ビットのアドレス空間。アドレスごとに読み書きの行き先を振り分ける。
type bus struct {
	cart cartridge
	vram [extRAMStart - vramStart]byte
	wram [echoStart - wramStart]byte
	oam  [unusableStart - oamStart]byte
	hram [ieAddr - hramStart]byte
	ie   byte
}

// newBus は cart を差したバスを作る。RAM の中身は 0 で始める。
func newBus(cart cartridge) *bus {
	return &bus{cart: cart}
}

// read は addr を読む。
//
// まだ作っていない部品の I/O レジスタ（$FF00〜$FF7F）は、表に無いアドレスと同じく openBus を返す。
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
		return openBus
	case addr < ieAddr:
		return b.hram[addr-hramStart]
	default:
		return b.ie
	}
}

// write は addr に書く。使えない領域と、まだ作っていない部品の I/O レジスタへの書き込みは無視する。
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
	case addr < hramStart:
		// 使えない領域・まだ作っていない I/O レジスタ
	case addr < ieAddr:
		b.hram[addr-hramStart] = data
	default:
		b.ie = data
	}
}
