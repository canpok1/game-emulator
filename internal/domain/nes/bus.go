package nes

// 仕様: docs/spec/nes/memory-map.md

// busPPU はバスから見た PPU。
type busPPU interface {
	// readRegister は $2000〜$3FFF（8バイトごとのミラー）を読む。
	readRegister(addr uint16) byte
	// writeRegister は $2000〜$3FFF に書く（OAMDMA は $2004 に書く）。
	writeRegister(addr uint16, data byte)
	// latchSpriteFlags は、読み出しサイクルの終わりに PPUSTATUS の読み出し値のスプライトのフラグをいまの値に置き換える。
	latchSpriteFlags(data byte) byte
	// latchOAMData は、読み出しサイクルの終わりに OAMDATA の読み出し値を、描画中ならいまスプライトの回路が使っている値に置き換える。
	latchOAMData(data byte) byte
	// catchUp は、先送りしている計算をして PPU を今の時刻に合わせる。PPU から見えるもの（カートリッジのバンク）を、
	// レジスタを通さずに変える前に呼ぶ。
	catchUp()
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
	// dmcRequest は DMC がサンプルの読み出し（DMA）を待っていれば、読むアドレスと true を返す。
	// 1 サイクルで下りる要求（読み出しまで進まない DMA）もある
	dmcRequest() (uint16, bool)
	// dmcFill は DMA で読んだサンプルを DMC に渡す。
	dmcFill(data byte)
}

// busCPU はバスから見た CPU（割り込みの線）。
type busCPU interface {
	// receiveNMI は NMI の線の状態を受け取る。
	receiveNMI(active bool)
	// receiveIRQ は IRQ の線の状態を受け取る。
	receiveIRQ(active bool)
}

// bus は CPU と PPU のアドレス空間をつなぐ。
type bus struct {
	ram  [0x0800]byte // $0000〜$07FF（$1FFF までミラー）
	cart *cartridge

	nametables [4][0x0400]byte // ネームテーブルと属性テーブル。2面を使うか4面を使うかはカートリッジのミラーリングで決まる
	palette    [0x20]byte      // $3F00〜$3F1F

	cpu  busCPU
	ppu  busPPU
	apu  busAPU
	pads [2]controller

	padOutput byte // $4016 に最後に書いた値。bit 0 を次の put サイクルの頭でストローブ（padStrobe）に移す
	padStrobe bool // コントローラへ出しているストローブ（$4016 の bit 0 を put サイクルで移したもの）。1 のあいだは A ボタンの状態を返し続ける
	openBus   byte // CPU の外のデータバスに最後に載った値。何もつながっていないアドレスを読むとこれが返る
	// internalBus は CPU の中のデータバスに最後に載った値。CPU の読み書きで変わり、DMA の読み出しでは変わらない。
	// $4015 の読み出しは中のバスにだけ載る（外のバスは変わらない）。$4015 の bit 5 はこの値
	internalBus byte
	// accessTrace は CPU の読み書きのうち、範囲に入るものをためる実行ログ（trace.go）。nil なら取らない
	accessTrace *accessTrace

	oamDMAPending bool // $4014 に書かれ、次の CPU の読み出しのサイクルで OAMDMA を始める
	oamDMAPage    byte // OAMDMA で写すページ
	dmaCycles     int  // DMA で CPU を止めたサイクル数（CPU が命令のサイクル数に足す）

	// clock は CPU の 1 サイクルのうち、読み書きの前のぶん PPU・APU を進める。CPU の読み書きのたびに、読み書きの前に呼ぶ。nil なら何もしない（バスだけのテスト）
	clock func()
	// clockEnd は CPU の 1 サイクルのうち、読み書きのあとのぶん PPU を進める。読み書きのあとに呼ぶ。nil なら何もしない
	clockEnd func()
	// quietCycles は、PPU・APU が CPU に何も知らせないと分かっている残りのサイクル数。CPU がメモリだけを読み書きするサイクルでは、
	// clock・clockEnd を呼ばずにこれを 1 減らし、skippedCycles を 1 増やす（skipCycle）。0 なら数えるだけのサイクルは使わない
	quietCycles   int
	skippedCycles int
	// timeApplied は applySkippedCycles を呼んだ回数、memoryWrites は数えるだけのサイクルで書いた回数（ダミーの書き込みも 1 回）。
	// 待ちループの検出（idle_loop.go）が、2 つの時点のあいだに、数えるだけにできないサイクルや書き込みがあったかを見るのに使う
	timeApplied  uint64
	memoryWrites uint64
	// clockSkipped は、skippedCycles ぶん PPU・APU の時間を進める。quietCycles を 0 より大きくするのは、これを入れたときだけ
	clockSkipped func(cycles int)
	// haltedCycleEnd は DMA で CPU が止まっているサイクルの終わりに呼ぶ（CPU が NMI 線を見る）。nil なら何もしない
	haltedCycleEnd func()
}

// newBus は電源を入れた直後のバスを作る。cpu・ppu・apu はあとからつなぐ（つなぐ前に読み書きしない）。
func newBus(cart *cartridge) *bus {
	return &bus{cart: cart}
}

// read は CPU のアドレス addr を読み、読んだ値を CPU の中と外のデータバスに残す（$4015 は中のバスだけ）。CPU の 1 サイクルぶん時間を進め、そのあいだに読む。
func (b *bus) read(addr uint16) byte {
	// 数えるだけにしてよい状態か（DMA を待っていない・実行ログを取っていないなど）は、quietCycles を決めるときに確かめてある（nes.tickEnd と canSkipCycles）
	if b.quietCycles > 0 && isMemory(addr) {
		b.skipCycle()
		data := b.readMemory(addr)
		b.putOnBuses(data)
		return data
	}
	b.applySkippedCycles()
	rereading := b.serviceDMA(addr, true)
	b.tick()
	data := b.cpuRead(addr, rereading)
	recorded := b.recordAccess(accessRead, addr, data)
	b.tickEnd()
	switch {
	case isPPURegister(addr, 2):
		// PPUSTATUS のスプライトのフラグは、読み出しの終わり（VBlank フラグより 2 ドットほどあと）の値が返る
		data = b.ppu.latchSpriteFlags(data)
		b.putOnBuses(data)
	case isPPURegister(addr, 4):
		// OAMDATA は、描画中は読み出しの終わりのドットでスプライトの回路が使っている値が返る
		data = b.ppu.latchOAMData(data)
		b.putOnBuses(data)
	}
	if recorded {
		// 位置は読み出したとき、値は読み出しの終わりのもの
		b.accessTrace.setLastData(data)
	}
	return data
}

// putOnBuses は CPU の読み書きの値を、CPU の中と外の両方のデータバスに残す。
func (b *bus) putOnBuses(data byte) {
	b.openBus = data
	b.internalBus = data
}

// isPPURegister は addr が PPU のレジスタ $2000 + reg（reg は $2000 からのオフセット 0〜7。$2008 ごとのミラーも含む）かを返す。
func isPPURegister(addr uint16, reg uint16) bool {
	return addr >= 0x2000 && addr <= 0x3FFF && addr%8 == reg
}

// readNoTick は時間を進めずに addr を読む。CPU の読み出し（cpuRead）が使う（DMA の読み出しは dmaRead）。
// 読んだ値は外のデータバス（openBus）にだけ残す。CPU の読み出しは cpuRead を通して、中のデータバスにも残す。
func (b *bus) readNoTick(addr uint16) byte {
	var data byte
	switch {
	case addr >= 0x2000 && addr <= 0x3FFF:
		data = b.ppu.readRegister(addr)
	case addr == 0x4015:
		// $4015 は CPU の中のレジスタで、読むあいだ外のデータバスは切り離される。外のバスの値は変わらず、
		// bit 5 は中のバスの値（DMA の読み出しは中のバスに載らない）
		return b.apu.readStatus() | b.internalBus&apuStatusInternalBusMask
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

// apuStatusInternalBusMask は $4015 の読み出しで、CPU の中のデータバスの値が出るビット（bit 5）。
const apuStatusInternalBusMask byte = 0x20

// padOpenBusMask は $4016・$4017 の読み出しでオープンバスになるビット（bit 7〜5）。
const padOpenBusMask byte = 0xE0

// peek は CPU のアドレス addr を、状態を変えずに読む（実行ログ用）。
// PPU のレジスタは 0、$4015 はフラグを下ろさない値、コントローラは次に返す値を返す。
func (b *bus) peek(addr uint16) byte {
	switch {
	case addr >= 0x2000 && addr <= 0x3FFF:
		return 0
	case addr == 0x4015:
		return b.apu.peekStatus() | b.internalBus&apuStatusInternalBusMask
	case addr == 0x4016:
		return b.pads[0].read(b.padStrobe, false) | b.openBus&padOpenBusMask
	case addr == 0x4017:
		return b.pads[1].read(b.padStrobe, false) | b.openBus&padOpenBusMask
	case addr >= 0x6000 && addr <= 0x7FFF:
		// デバッグ用に、切り離している PRG-RAM も中身を見せる
		return b.cart.prgRAM[addr&(prgRAMSize-1)]
	}
	return b.readMemory(addr)
}

// readMemory は、読んでも状態が変わらない領域を読む。
func (b *bus) readMemory(addr uint16) byte {
	switch {
	case addr <= 0x1FFF:
		return b.ram[addr&0x07FF]
	case addr >= 0x6000:
		if data, ok := b.cart.readPRG(addr); ok {
			return data
		}
	}
	// $4000〜$4014・$4018〜$5FFF と、切り離した PRG-RAM の読み出しは何もつながっていないので、オープンバス（データバスに最後に載った値）
	return b.openBus
}

// write は CPU のアドレス addr に書く。書いた値はデータバスに残る。
func (b *bus) write(addr uint16, data byte) {
	if b.quietCycles > 0 && isWritableMemory(addr) {
		b.skipCycle()
		b.memoryWrites++
		b.writeNoTick(addr, data)
		return
	}
	b.applySkippedCycles()
	b.tick()
	b.writeNoTick(addr, data)
	b.recordAccess(accessWrite, addr, data)
	b.tickEnd()
}

// recordAccess は実行ログを取っていて addr が範囲に入るなら、今の PPU の位置で読み書きを残し、true を返す。
func (b *bus) recordAccess(kind accessKind, addr uint16, data byte) bool {
	if b.accessTrace == nil {
		return false
	}
	return b.accessTrace.record(kind, addr, data)
}

// writeNoTick は時間を進めずに addr に書く（write と dummyWrite の中身）。
func (b *bus) writeNoTick(addr uint16, data byte) {
	b.putOnBuses(data)
	switch {
	case addr <= 0x1FFF:
		b.ram[addr&0x07FF] = data
	case addr <= 0x3FFF:
		b.ppu.writeRegister(addr, data)
	case addr == 0x4014:
		// 次の CPU の読み出しのサイクルで CPU を止めて写す
		b.oamDMAPending = true
		b.oamDMAPage = data
	case addr == 0x4016:
		// コントローラへの出力（ストローブ）は、次の put サイクルの頭で移す（latchPadStrobe）
		b.padOutput = data
	case addr <= 0x401F:
		// $4018〜$401F は APU のテスト用で、ふだんは使われない
		if addr <= 0x4013 || addr == 0x4015 || addr == 0x4017 {
			b.apu.writeRegister(addr, data)
		}
	case addr >= 0x6000:
		if addr >= 0x8000 {
			// マッパーのレジスタに書くと、PPU が読む CHR のバンクとミラーリングが変わりうる（PRG-RAM の $6000〜$7FFF は PPU から見えない）
			b.ppu.catchUp()
		}
		b.cart.writePRG(addr, data, b.apu.cpuCycles())
	}
	// $4020〜$5FFF は拡張 ROM。対応しているマッパー（0・1）には何もつながっていないので無視する
}

// dummyWrite は読み書きする命令のダミーの書き込み（元の値の書き戻し）。$4014 では OAMDMA を始めない。
// DMA は書き込みのサイクルでは始まらず、すぐあとの本当の書き込みのあとに、その値のページで1回だけ行われるため。
func (b *bus) dummyWrite(addr uint16, data byte) {
	if b.quietCycles > 0 && isWritableMemory(addr) {
		b.write(addr, data)
		return
	}
	b.applySkippedCycles()
	b.tick()
	if addr == 0x4014 {
		b.putOnBuses(data)
	} else {
		b.writeNoTick(addr, data)
	}
	b.recordAccess(accessDummyWrite, addr, data)
	b.tickEnd()
}

// idle は読み書きせずに CPU の 1 サイクルぶん時間を進める。
func (b *bus) idle() {
	b.applySkippedCycles()
	b.serviceDMA(0, false)
	b.tick()
	b.tickEnd()
}

// isMemory は、読んでも値が返るだけで、PPU・APU・コントローラに触らないアドレス（RAM・PRG-RAM・PRG-ROM）か。
func isMemory(addr uint16) bool {
	return addr <= 0x1FFF || addr >= 0x6000
}

// isWritableMemory は、書いてもメモリの中身が変わるだけのアドレス（RAM・PRG-RAM）か。$8000〜 はマッパーのレジスタなので含まない。
func isWritableMemory(addr uint16) bool {
	return addr <= 0x1FFF || (addr >= 0x6000 && addr <= 0x7FFF)
}

// skipCycle は CPU の 1 サイクルを、PPU・APU を進めずに数えるだけにする。quietCycles が残っているときだけ呼ぶ。
func (b *bus) skipCycle() {
	b.quietCycles--
	b.skippedCycles++
}

// applySkippedCycles は、数えるだけにしたサイクルのぶん PPU・APU の時間を進めて、数えるだけにするのをやめる（quietCycles を決め直すまで）。
// 数えるだけにできないサイクルを始める前と、フレームの終わり・PPU の位置を実行ログに残す前に呼ぶ。
func (b *bus) applySkippedCycles() {
	b.timeApplied++
	b.quietCycles = 0
	if b.skippedCycles == 0 {
		return
	}
	cycles := b.skippedCycles
	b.skippedCycles = 0
	b.clockSkipped(cycles)
}

// tick は CPU の 1 サイクルのうち、読み書きの前のぶん PPU・APU を進める。put サイクルなら、その前にコントローラのストローブを移す。
func (b *bus) tick() {
	if !isGetCycle(b.apu.cpuCycles()) {
		b.latchPadStrobe()
	}
	if b.clock != nil {
		b.clock()
	}
}

// latchPadStrobe は $4016 に書いた bit 0 をコントローラへのストローブに移す。CPU が get サイクルから put サイクルへ移るときにだけ移る。
// ストローブは両方のコントローラに効き、1 のあいだは読み出し位置を A に戻す。
func (b *bus) latchPadStrobe() {
	b.padStrobe = b.padOutput&0x01 != 0
	if b.padStrobe {
		b.pads[0].readCount = 0
		b.pads[1].readCount = 0
	}
}

// tickEnd は CPU の 1 サイクルのうち、読み書きのあとのぶん PPU を進める。
func (b *bus) tickEnd() {
	if b.clockEnd != nil {
		b.clockEnd()
	}
}

// isGetCycle は CPU サイクル c が get サイクル（偶数）かを返す。
func isGetCycle(c uint64) bool {
	return c%2 == 0
}

// canSkipCycles は、数えるだけのサイクル（quietCycles）を使ってよい状態か。サイクルごとにすることが残っていると使えない：
// DMA が待っている・コントローラのストローブを移す・実行ログを取っている。
func (b *bus) canSkipCycles() bool {
	return !b.oamDMAPending && b.padOutput&0x01 == 0 && !b.padStrobe && b.accessTrace == nil && !b.dmcDMAWanted()
}

// takeDMACycles は DMA で CPU を止めたサイクル数を返し、0 に戻す。
func (b *bus) takeDMACycles() int {
	c := b.dmaCycles
	b.dmaCycles = 0
	return c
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

// paletteRAM はパレットの中身を返す。
func (b *bus) paletteRAM() *[0x20]byte {
	return &b.palette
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
