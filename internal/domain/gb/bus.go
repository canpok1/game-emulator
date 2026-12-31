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
	// wram は WRAM。白黒の GB は先頭の 2 バンク（8KB）だけを使う。GBC は 8 バンク（32KB）で、$D000〜$DFFF のバンクを WBK で選ぶ
	wram [wramSizeCGB]byte
	hram [ieAddr - hramStart]byte

	intr   interrupts
	timer  timer
	joypad joypad
	serial serial
	dma    dma
	ppu    *ppu // VRAM・OAM も持つ
	apu    *apu
	cgb    cgbRegs // GBC で増えるレジスタ（白黒の GB では使わない）
	vdma   vdma    // GBC の VRAM への DMA（白黒の GB では使わない）

	// model は動かしているハードの種類（白黒の GB か GBC か）
	model model

	// stopped は STOP で止まっている（システムカウンタを進めない。白黒の GB は画面も進めない）。tick が、ジョイパッドのボタンが押されたのを見て抜ける
	stopped bool

	link *linkState // 差している通信ケーブル（serial_link.go）。nil なら差していない

	// 先送り（bus_run.go）
	quiet    int // これから CPU に見えることが何も起きない M サイクル数。このあいだは計算を先送りできる
	deferred int // 時間だけ進めて、部品の計算を先送りしている M サイクル数
	// frameDots は、いまのフレームで進めた時間を画面のドットで数えたもの（LCD を切っているときのフレームの区切りに使う）
	frameDots int
}

// 電源投入（起動 ROM のあと）の I/O レジスタの値（docs/spec/gb/memory-map.md の「電源投入時の I/O レジスタ」）。
const (
	// powerOnSystemCounter は電源投入時のシステムカウンタ。上位 8 ビット（DIV）は $AB。
	// 下位 6 ビット（DIV が次に進むまでの位置）は Pan Docs に無いので、mooneye-test-suite の boot_div-dmgABCmgb に合わせた。
	powerOnSystemCounter = 0x2AF2
	powerOnIF            = 0x01 // 読むと $E1
	powerOnDMA           = 0xFF
	// GBC（CGB モード）で白黒の GB と違う値（docs/spec/gb/cgb.md の「電源投入」）。
	// DIV・STAT・LY は起動 ROM の長さがヘッダで変わるので決まっておらず、白黒の GB と同じにする。
	powerOnDMACGB = 0x00
)

// newBus は cart を差したバスを作る。RAM の中身は 0 で始め、I/O レジスタは m（動かすハードの種類）の電源投入時の値にする。
func newBus(cart cartridge, sampleRate int, m model) *bus {
	b := &bus{cart: cart, apu: newAPU(sampleRate), model: m}
	b.intr.flag = powerOnIF
	sc, dmaReg := byte(powerOnSC), byte(powerOnDMA)
	if m == modelCGB {
		sc, dmaReg = powerOnSCCGB, powerOnDMACGB
	}
	b.serial = serial{sc: sc, clockHigh: powerOnSerialClock, cgb: m == modelCGB, intr: &b.intr} // timer より先に作る（timer に b.serial.edge を渡すため）
	b.timer = timer{
		counter: powerOnSystemCounter, intr: &b.intr, divAPU: b.apu.divEvent,
		serialEdge: b.serial.edge, serialFastEdge: b.serial.fastEdge,
	}
	b.dma.reg = dmaReg
	b.joypad = joypad{sel: powerOnJOYPSelect, intr: &b.intr}
	b.ppu = newPPU(&b.intr, m)
	return b
}

// tick は I/O の部品（タイマー（シリアルのクロックはタイマーが進める）・カートリッジの時計・音・画面・OAM DMA）を 1 M サイクル進める。
// 画面は 1 M サイクル = dotsPerMCycle ドット（GBC の倍速モードでは半分）。
// STOP で止まっているあいだは、システムカウンタ（DIV）を進めない。白黒の GB は画面も進めない（docs/spec/gb/cpu.md の STOP）。
// STOP の直前に TIMA があふれていれば、TMA を入れて割り込みを要求するところまでは済ませる。
func (b *bus) tick() {
	if b.deferred > 0 {
		b.catchUp()
		b.vdma.hblankEdge = false // 先送りしたあいだに HBlank に入っても、この M サイクルの前に見終わっている（gb.runVDMA）
	}
	b.frameDots += b.dotsPerCycle()
	if b.stopped && b.joypad.pressed() {
		b.stopped = false
		b.ppu.unfreezeAccess()
	}
	// GBC で速さを切り替えたあと CPU が止まっているあいだは、DIV も進めない（止めるのは DIV だけで、音・画面は進める）。
	// 割り込みが待つようになったら、HALT と同じく CPU を動かす
	if b.cgb.switchWait > 0 && b.intr.pending() != 0 {
		b.cgb.switchWait = 0
		b.ppu.unfreezeAccess()
	}
	frozen := b.cgb.switchWait > 0
	if frozen {
		b.cgb.switchWait--
		if b.cgb.switchWait == 0 {
			b.ppu.unfreezeAccess()
		}
	}
	if b.stopped || frozen {
		b.timer.reload()
	} else {
		b.timer.tick()
	}
	// 音とカートリッジの時計は CPU の速さによらないので、倍速モードでは 2 M サイクルに 1 回進める
	b.cgb.oddCycle = b.cgb.doubleSpeed && !b.cgb.oddCycle
	if !b.cgb.oddCycle {
		b.cart.advance(1) // カートリッジの時計（MBC3）。STOP のあいだも進む（別の水晶で動くため）
		b.apu.catchUp()
		b.apu.tick(!b.stopped)
	}
	b.ppu.dmaActive = b.dma.active // PPU を進める前に入れる（モード 2 で OAM を読めるかの判定に使う）
	if !b.ppuStopped() {
		for range b.dotsPerCycle() {
			b.ppu.tick()
		}
		if b.ppu.hblankStarted {
			b.ppu.hblankStarted = false
			b.vdma.hblankEdge = true
		}
	}
	b.dma.tick(b.peek, &b.ppu.oam)
	b.quiet = b.quietCycles()
}

// readIO は I/O レジスタ addr（$FF00〜$FF7F）を読む。まだ作っていない部品と表に無いアドレスは openBus。
func (b *bus) readIO(addr uint16) byte {
	b.catchUp()
	switch {
	case addr == joypAddr:
		return b.joypad.read()
	case addr == sbAddr || addr == scAddr:
		return b.serial.read(addr)
	case addr >= divAddr && addr <= tacAddr:
		return b.timer.read(addr)
	case addr == ifAddr:
		return b.intr.readFlag()
	case addr == dmaAddr:
		return b.dma.reg
	case addr >= lcdcAddr && addr <= wxAddr:
		return b.ppu.read(addr)
	case addr >= nr10Addr && addr < apuEnd:
		return b.apu.read(addr)
	}
	if v, ok := b.readCGBIO(addr); ok {
		return v
	}
	return openBus
}

// writeIO は I/O レジスタ addr（$FF00〜$FF7F）に書く。まだ作っていない部品と表に無いアドレスへの書き込みは無視する。
func (b *bus) writeIO(addr uint16, data byte) {
	b.catchUp()
	b.changed()
	switch {
	case addr == joypAddr:
		b.joypad.write(data)
	case addr == sbAddr || addr == scAddr:
		b.serial.write(addr, data)
		if b.link != nil && addr == scAddr {
			b.startLinkTransfer()
		}
	case addr >= divAddr && addr <= tacAddr:
		b.timer.write(addr, data)
	case addr == ifAddr:
		b.intr.writeFlag(data)
	case addr == dmaAddr:
		b.dma.write(data)
	case addr >= lcdcAddr && addr <= wxAddr:
		b.ppu.write(addr, data)
	case addr >= nr10Addr && addr < apuEnd:
		b.apu.write(addr, data)
	default:
		b.writeCGBIO(addr, data) // 白黒の GB や、どの部品にも無いレジスタへの書き込みは無視される
	}
}

// read は CPU が addr を読む。PPU が使っているあいだの VRAM（モード 3）・OAM（モード 2・3）は $FF を返す。
// 使えない領域（$FEA0〜$FEFF）は、PPU が OAM を使っていないときは $00、使っているときは $FF を返す。
func (b *bus) read(addr uint16) byte {
	switch {
	case addr >= vramStart && addr < extRAMStart:
		b.catchUp()
		if !b.ppu.cpuCanAccessVRAM() {
			return openBus
		}
	case addr >= oamStart && addr < ioStart:
		b.catchUp()
		if !b.ppu.cpuCanAccessOAM() {
			return openBus
		}
		if addr >= unusableStart {
			return 0x00
		}
	case addr >= waveRAMStart && addr < apuEnd:
		b.catchUp()
		return b.apu.read(addr) // CH3 が鳴っているあいだは読めないことがある
	}
	return b.peek(addr)
}

// peek は addr の中身を、PPU に塞がれずに読む（OAM DMA の転送元と、MemoryReader）。I/O レジスタは読んでも何も起きない。
func (b *bus) peek(addr uint16) byte {
	switch {
	case addr < vramStart:
		return b.cart.read(addr)
	case addr < extRAMStart:
		return b.ppu.vram[b.vramOffset(addr)]
	case addr < wramStart:
		return b.cart.read(addr)
	case addr < echoStart:
		return b.wram[b.wramOffset(addr-wramStart)]
	case addr < oamStart:
		return b.wram[b.wramOffset(addr-echoStart)]
	case addr < unusableStart:
		return b.ppu.oam[addr-oamStart]
	case addr < ioStart:
		return 0x00
	case addr >= waveRAMStart && addr < apuEnd:
		return b.apu.ch3.ram[addr-waveRAMStart] // CH3 が鳴っているあいだも中身を返す
	case addr < hramStart:
		return b.readIO(addr)
	case addr < ieAddr:
		return b.hram[addr-hramStart]
	default:
		return b.intr.enable
	}
}

// write は CPU が addr に書く。使えない領域への書き込みと、PPU が使っているあいだの VRAM・OAM への書き込みは無視する。
func (b *bus) write(addr uint16, data byte) {
	switch {
	case addr < vramStart:
		b.catchUp() // MBC3 は時計をラッチする
		b.cart.write(addr, data)
	case addr < extRAMStart:
		b.catchUp()
		if b.ppu.cpuCanAccessVRAM() {
			b.ppu.vram[b.vramOffset(addr)] = data
		}
	case addr < wramStart:
		b.catchUp() // MBC3 では時計のレジスタかもしれない
		b.cart.write(addr, data)
	case addr < echoStart:
		b.wram[b.wramOffset(addr-wramStart)] = data
	case addr < oamStart:
		b.wram[b.wramOffset(addr-echoStart)] = data
	case addr < unusableStart:
		b.catchUp()
		if b.ppu.cpuCanAccessOAM() {
			b.ppu.oam[addr-oamStart] = data
		}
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

// stop は STOP で止める（CPU が、選んでいるボタンが押されていないのを確かめてから呼ぶ）。システムカウンタ（DIV）を 0 にし、
// ジョイパッドのボタンが押されるまでシステムカウンタを止める。白黒の GB は画面も止め、GBC は画面を進めたまま VRAM・OAM を使えるかを固める（docs/spec/gb/cpu.md の STOP）。
//
// GBC で SPD の切り替えの準備をしていれば、止めずに速さを入れ替える。割り込みが待っていなければ（pending が false）、
// CPU を speedSwitchMCycles M サイクル止める。止めているあいだに割り込みが待つようになれば、そこで止めるのをやめる（tick）。
// 割り込みが待っていれば止めない（docs/spec/gb/cgb.md の「倍速モード」）。
func (b *bus) stop(pending bool) {
	b.catchUp()
	b.changed()
	b.timer.setCounter(0)
	if b.model == modelCGB && b.cgb.prepare {
		b.cgb.prepare = false
		b.cgb.doubleSpeed = !b.cgb.doubleSpeed
		b.cgb.oddCycle = false
		b.timer.doubleSpeed = b.cgb.doubleSpeed
		if !pending {
			b.cgb.switchWait = speedSwitchMCycles
			b.ppu.freezeAccess(true)
		}
		return
	}
	b.stopped = true
	if b.model == modelCGB {
		b.ppu.freezeAccess(false)
	}
}

// ppuStopped は、STOP で画面を止めているかを返す。白黒の GB は STOP のあいだ画面を止め、GBC は画面を進める
// （VRAM・OAM を使えるかは止まり始めたときのモードで固まる。ppu.freezeAccess）。
func (b *bus) ppuStopped() bool {
	return b.stopped && b.model == modelDMG
}
