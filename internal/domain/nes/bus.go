package nes

// 仕様: docs/spec/nes/memory-map.md

// busPPU はバスから見た PPU。
type busPPU interface {
	// readRegister は $2000〜$3FFF（8バイトごとのミラー）を読む。
	readRegister(addr uint16) byte
	// writeRegister は $2000〜$3FFF と $4014（OAMDMA）に書く。
	writeRegister(addr uint16, data byte)
}

// busAPU はバスから見た APU。
type busAPU interface {
	// readStatus は $4015 を読む（読むとフレーム割り込みフラグが下りる）。bit 5 は 0。
	readStatus() byte
	// peekStatus は $4015 の値を、フレーム割り込みフラグを下ろさずに返す。
	peekStatus() byte
	// writeRegister は $4000〜$4013・$4015・$4017 に書く。
	writeRegister(addr uint16, data byte)
	// cpuCycles は電源投入から進めた CPU サイクル数を返す。
	cpuCycles() uint64
}

// busCPU はバスから見た CPU（割り込みの線）。
type busCPU interface {
	// receiveNMI は NMI の線の状態を受け取る。
	receiveNMI(active bool)
	// receiveIRQ は IRQ の線の状態を受け取る。
	receiveIRQ(active bool)
}

// oamDMABaseCycles は OAMDMA で CPU が止まる基本のサイクル数（止まる 1 + 読み書き 256 回ずつ）。
const oamDMABaseCycles = 513

// bus は CPU と PPU のアドレス空間をつなぐ。
type bus struct {
	ram  [0x0800]byte // $0000〜$07FF（$1FFF までミラー）
	io   [0x0020]byte // $4000〜$401F に最後に書いた値。読み出しには使わない（読むとオープンバス）が、nes-go の状態のファイルと同じ形にするため持つ
	cart *cartridge

	nametables [4][0x0400]byte // ネームテーブルと属性テーブル。2面を使うか4面を使うかはカートリッジのミラーリングで決まる
	palette    [0x20]byte      // $3F00〜$3F1F

	cpu  busCPU
	ppu  busPPU
	apu  busAPU
	pads [2]controller

	padStrobe   bool // $4016 の bit 0。1 のあいだは A ボタンの状態を返し続ける
	openBus     byte // CPU のデータバスに最後に載った値。何もつながっていないアドレスを読むとこれが返る
	stallCycles int  // OAMDMA などで CPU が止まるサイクル数（CPU が takeStallCycles で受け取る）

	// clock は CPU の 1 サイクルぶん PPU・APU を進める。CPU の読み書きのたびに、読み書きの前に呼ぶ。nil なら何もしない（バスだけのテスト）
	clock func()
}

// newBus は電源を入れた直後のバスを作る。cpu・ppu・apu はあとからつなぐ（つなぐ前に読み書きしない）。
func newBus(cart *cartridge) *bus {
	return &bus{cart: cart}
}

// read は CPU のアドレス addr を読み、読んだ値をデータバスに残す。読む前に 1 サイクルぶん時間を進める。
func (b *bus) read(addr uint16) byte {
	b.tick()
	return b.readDMA(addr)
}

// readDMA は時間を進めずに addr を読む（read の中身）。DMA のサイクルは CPU を止めるサイクルとして別に数えるので、DMC の読み出しはこれを使う。
func (b *bus) readDMA(addr uint16) byte {
	var data byte
	switch {
	case addr >= 0x2000 && addr <= 0x3FFF:
		data = b.ppu.readRegister(addr)
	case addr == 0x4015:
		// $4015 は CPU の中のレジスタで、読むあいだ外のデータバスは切り離される。データバスの値は変わらず、bit 5 はその値
		return b.apu.readStatus() | b.openBus&apuStatusOpenBusMask
	case addr == 0x4016:
		data = b.pads[0].read(b.padStrobe, true) | b.openBus&padOpenBusMask
	case addr == 0x4017:
		data = b.pads[1].read(b.padStrobe, true) | b.openBus&padOpenBusMask
	default:
		data = b.readMemory(addr)
	}
	b.openBus = data
	return data
}

// apuStatusOpenBusMask は $4015 の読み出しでオープンバスになるビット（bit 5）。
const apuStatusOpenBusMask byte = 0x20

// padOpenBusMask は $4016・$4017 の読み出しでオープンバスになるビット（bit 7〜5）。
const padOpenBusMask byte = 0xE0

// peek は CPU のアドレス addr を、状態を変えずに読む（実行ログ用）。
// PPU のレジスタは 0、$4015 はフラグを下ろさない値、コントローラは次に返す値を返す。
func (b *bus) peek(addr uint16) byte {
	switch {
	case addr >= 0x2000 && addr <= 0x3FFF:
		return 0
	case addr == 0x4015:
		return b.apu.peekStatus() | b.openBus&apuStatusOpenBusMask
	case addr == 0x4016:
		return b.pads[0].read(b.padStrobe, false) | b.openBus&padOpenBusMask
	case addr == 0x4017:
		return b.pads[1].read(b.padStrobe, false) | b.openBus&padOpenBusMask
	}
	return b.readMemory(addr)
}

// readMemory は、読んでも状態が変わらない領域を読む。
func (b *bus) readMemory(addr uint16) byte {
	switch {
	case addr <= 0x1FFF:
		return b.ram[addr&0x07FF]
	case addr >= 0x6000:
		return b.cart.readPRG(addr)
	}
	// $4000〜$4014・$4018〜$5FFF の読み出しは何もつながっていないので、オープンバス（データバスに最後に載った値）
	return b.openBus
}

// write は CPU のアドレス addr に書く。書いた値はデータバスに残る。
func (b *bus) write(addr uint16, data byte) {
	b.tick()
	b.writeNoTick(addr, data)
}

// writeNoTick は時間を進めずに addr に書く（write と dummyWrite の中身）。
func (b *bus) writeNoTick(addr uint16, data byte) {
	b.openBus = data
	switch {
	case addr <= 0x1FFF:
		b.ram[addr&0x07FF] = data
	case addr <= 0x3FFF:
		b.ppu.writeRegister(addr, data)
	case addr == 0x4014:
		// 転送のあいだ CPU は止まる
		b.ppu.writeRegister(addr, data)
		b.stallCycles += b.oamDMACycles()
	case addr == 0x4016:
		// ストローブは両方のコントローラに効く
		b.padStrobe = data&0x01 != 0
		if b.padStrobe {
			b.pads[0].readCount = 0
			b.pads[1].readCount = 0
		}
		b.io[addr-0x4000] = data
	case addr <= 0x401F:
		b.io[addr-0x4000] = data
		// $4018〜$401F は APU のテスト用で、ふだんは使われない
		if addr <= 0x4013 || addr == 0x4015 || addr == 0x4017 {
			b.apu.writeRegister(addr, data)
		}
	case addr >= 0x6000:
		b.cart.writePRG(addr, data)
	}
	// $4020〜$5FFF は拡張 ROM。マッパー0 には何もつながっていないので無視する
}

// dummyWrite は読み書きする命令のダミーの書き込み（元の値の書き戻し）。$4014 では OAMDMA を始めない。
// DMA は書き込みのサイクルでは始まらず、すぐあとの本当の書き込みのあとに、その値のページで1回だけ行われるため。
func (b *bus) dummyWrite(addr uint16, data byte) {
	b.tick()
	if addr == 0x4014 {
		b.openBus = data
		return
	}
	b.writeNoTick(addr, data)
}

// idle は読み書きせずに CPU の 1 サイクルぶん時間を進める。
func (b *bus) idle() {
	b.tick()
}

// tick は CPU の 1 サイクルぶん PPU・APU を進める。
func (b *bus) tick() {
	if b.clock != nil {
		b.clock()
	}
}

// oamDMACycles は OAMDMA で CPU が止まるサイクル数。止まるのは書き込みの次のサイクルで、そこが get サイクルなら
// 読み出しを get サイクルにそろえる 1 サイクルが入って 514、put サイクルなら 513。
// 書き込みのサイクルはもう APU に数えてあるので、APU のサイクル数が次のサイクルの番号になる。
func (b *bus) oamDMACycles() int {
	if isGetCycle(b.apu.cpuCycles()) {
		return oamDMABaseCycles + 1
	}
	return oamDMABaseCycles
}

// isGetCycle は CPU サイクル c が get サイクル（偶数）かを返す。
func isGetCycle(c uint64) bool {
	return c%2 == 0
}

// takeStallCycles は OAMDMA などで CPU が止まるサイクル数を返し、0 に戻す。
func (b *bus) takeStallCycles() int {
	c := b.stallCycles
	b.stallCycles = 0
	return c
}

// addStallCycles は CPU を止めるサイクル数を足す（DMC がサンプルを読むときの DMA）。
func (b *bus) addStallCycles(cycles int) {
	b.stallCycles += cycles
}

// readPPU は PPU のアドレス空間（14 ビット）を読む。
func (b *bus) readPPU(addr uint16) byte {
	addr &= 0x3FFF
	switch {
	case addr <= 0x1FFF:
		return b.cart.readCHR(addr)
	case addr <= 0x3EFF:
		// $3000〜$3EFF は $2000〜$2EFF のミラー
		t, off := b.cart.nametable(addr)
		return b.nametables[t][off]
	}
	return b.palette[paletteIndex(addr)]
}

// writePPU は PPU のアドレス空間（14 ビット）に書く。
func (b *bus) writePPU(addr uint16, data byte) {
	addr &= 0x3FFF
	switch {
	case addr <= 0x1FFF:
		b.cart.writeCHR(addr, data)
	case addr <= 0x3EFF:
		t, off := b.cart.nametable(addr)
		b.nametables[t][off] = data
	default:
		b.palette[paletteIndex(addr)] = data & 0x3F
	}
}

// paletteIndex はパレットのアドレス（$3F00〜$3FFF）から palette の添字を返す。
// $3F20〜 は $3F00〜$3F1F のミラー。$3F10・$3F14・$3F18・$3F1C は $3F00・$3F04・$3F08・$3F0C のミラー。
func paletteIndex(addr uint16) int {
	off := addr & 0x001F
	if off&0x13 == 0x10 {
		off &= 0x000F
	}
	return int(off)
}

// sendNMI は PPU が出す NMI の線の状態を CPU へ伝える。
func (b *bus) sendNMI(active bool) {
	b.cpu.receiveNMI(active)
}

// sendIRQ は APU が出す IRQ の線の状態を CPU へ伝える。
func (b *bus) sendIRQ(active bool) {
	b.cpu.receiveIRQ(active)
}
