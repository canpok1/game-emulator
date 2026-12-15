package nes

// 仕様: docs/spec/nes/memory-map.md（OAMDMA）・docs/spec/nes/apu.md（DMC の DMA）
// https://www.nesdev.org/wiki/DMA

// dmcDMAWaitCycles は DMC の DMA が読み出しの前に要るサイクル数（止まるサイクルとダミーのサイクル）。
const dmcDMAWaitCycles = 2

// oamDMABytes は OAMDMA で写すバイト数。
const oamDMABytes = 256

// serviceDMA は、DMA（OAMDMA・DMC のサンプルの読み出し）が待っていれば、CPU が読み出しのサイクルを始める前に CPU を止めて行う。
// DMA は CPU の読み出しのサイクルでだけ CPU を止められる（書き込みのサイクルでは止められず、次の読み出しまで待つ）。
// 止まっているあいだ、DMA がバスを使わないサイクルでは CPU が同じアドレス haltAddr を読み直す（hasHaltAddr が false なら読まない）。
//
// DMA は get サイクルで読み、put サイクルで書く。OAMDMA は止まる 1 サイクルのあと、get にそろえる 1 サイクル（要るときだけ）と
// 256 回の読み書きで 513/514 サイクル。DMC は止まる 1・ダミー 1・get にそろえる 0〜1・読み出し 1 の 3/4 サイクル。
// 両方が重なったときは DMC が get サイクルを先に使う。
// DMC の要求は毎サイクル見直すので、途中で要求が下りると（$4015 で無効にした・1 サイクルだけの DMA）そこで止まる。
//
// 最後のサイクルが haltAddr の読み直しなら true を返す（続けて読むと、コントローラは CPU の読み出しで進まない。cpuRead）。
func (b *bus) serviceDMA(haltAddr uint16, hasHaltAddr bool) (rereading bool) {
	if !b.oamDMAPending && !b.dmcDMAWanted() {
		return false
	}

	oamActive := b.oamDMAPending
	b.oamDMAPending = false
	oamSrc := uint16(b.oamDMAPage) << 8
	oamCount := 0
	var oamLatch byte
	oamLatched := false
	dmcWaited := 0

	// 1 サイクル目は CPU を止めるサイクル。CPU はそのまま読み出しをする
	halt := true
	for halt || (oamActive && oamCount < oamDMABytes) || b.dmcDMAWanted() {
		get := isGetCycle(b.apu.cpuCycles())
		dmcWanted := b.dmcDMAWanted()
		b.tick()
		b.dmaCycles++
		switch {
		case halt:
			halt = false
			rereading = b.repeatHaltedRead(haltAddr, hasHaltAddr, rereading)
		case get && dmcWanted && dmcWaited >= dmcDMAWaitCycles:
			addr, ok := b.apu.dmcRequest()
			if ok {
				var data byte
				data, rereading = b.dmaRead(addr, haltedCPU{haltAddr, hasHaltAddr, rereading}, oamActive)
				b.apu.dmcFill(data)
			} else {
				rereading = false
			}
			dmcWanted = false // 読んだので、待ったサイクルを 0 からにする
			dmcWaited = 0
		case get && oamActive && !oamLatched && oamCount < oamDMABytes:
			oamLatch, rereading = b.dmaRead(oamSrc|uint16(oamCount), haltedCPU{haltAddr, hasHaltAddr, rereading}, oamActive)
			oamLatched = true
		case !get && oamLatched:
			// 書き込みの値はデータバスに載る（次の DMA の読み出しがオープンバスなら、この値が見える）
			b.openBus = oamLatch
			b.ppu.writeRegister(0x2004, oamLatch)
			oamLatched = false
			oamCount++
			rereading = false
		default:
			// DMA がバスを使わないサイクル（ダミー・get / put にそろえるサイクル）では、CPU が止まった読み出しを繰り返す
			rereading = b.repeatHaltedRead(haltAddr, hasHaltAddr, rereading)
		}
		b.tickEnd()
		if b.haltedCycleEnd != nil {
			b.haltedCycleEnd()
		}
		if dmcWanted {
			dmcWaited++
		}
	}
	return rereading
}

// dmcDMAWanted は DMC がサンプルの読み出し（DMA）を待っているか。
func (b *bus) dmcDMAWanted() bool {
	_, ok := b.apu.dmcRequest()
	return ok
}

// repeatHaltedRead は、DMA で止まっている CPU が読み出しを繰り返すサイクル。読み出しの副作用（$2007 の v、$4015 のフラグ）も起きる。
// rereading は前のサイクルも addr を読み直していたか。addr を読んだら true を返す（hasAddr が false なら読まずに false）。
func (b *bus) repeatHaltedRead(addr uint16, hasAddr, rereading bool) bool {
	if !hasAddr {
		return false
	}
	b.recordAccess(accessHaltedRead, addr, b.cpuRead(addr, rereading))
	return true
}

// haltedCPU は、DMA で止まっている CPU の読み出し。
type haltedCPU struct {
	addr      uint16 // 読もうとしているアドレス
	hasAddr   bool   // false なら何も読もうとしていない（addr は使わない）
	rereading bool   // 前のサイクルも addr を読んでいたか（cpuRead）
}

// dmaRead は DMA（OAMDMA・DMC）の読み出し 1 回を、時間を進めずに行う。CPU の中のデータバスは変えない。
// oamActive は OAMDMA の最中か（DMC の読み出しでも、OAMDMA の最中なら true）。
// 戻り値の rereading は、このサイクルが止まった CPU のアドレス（コントローラのポート）を読んだことになるか。
//
// $4000〜$401F の APU・コントローラのレジスタは、止まった CPU のアドレスバスが $4000〜$401F のときだけつながる。
// つながっていないと、DMA が $4015〜$4017 を読んでもオープンバスになり、副作用も起きない。
// つながっているときは、DMA が読むアドレスの下位 5 ビットでレジスタが選ばれ（アドレス空間の $20 ごとにミラー）、
// メモリの読み出しとぶつかる（バスの衝突）。
//   - $xx15: APU の状態（bit 5 はメモリから読んだ値の bit 5）を返し、フレーム割り込みフラグを下ろす。
//     外のデータバスには、メモリから読んだ値が残る（状態の値は載らない）
//   - $xx16・$xx17: bit 0 はコントローラ、bit 7〜5 はメモリから読んだ値。この値が外のデータバスに載る。
//     コントローラは、止まった CPU が同じポートを続けて読んでいるあいだは進まない（続けて読んだことになる）。
//     OAMDMA の最中にメモリ（RAM・ROM・PPU のレジスタ）が値を出したときは、コントローラは進むが値は見えず、メモリの値になる
//
// 出典: AccuracyCoin の APU Register Activation・DMC DMA Bus Conflicts・Controller Clocking のコメント、TriCNES の Fetch。
func (b *bus) dmaRead(addr uint16, cpu haltedCPU, oamActive bool) (data byte, rereading bool) {
	data, driven := b.dmaReadMemory(addr)
	b.openBus = data
	if !cpu.hasAddr || cpu.addr < ioRegistersFirst || cpu.addr > ioRegistersLast {
		return data, false
	}
	switch reg := ioRegistersFirst | addr&ioRegisterSelectMask; reg {
	case 0x4015:
		return b.apu.readStatus() | data&apuStatusInternalBusMask, false
	case 0x4016, 0x4017:
		samePort := cpu.addr == reg
		advance := !samePort || !cpu.rereading // 同じポートの読み直しなら続けて読んだことになり進まない
		pad := b.pads[reg-0x4016].read(b.padStrobe, advance) | data&padOpenBusMask
		if oamActive && driven {
			return data, samePort
		}
		b.openBus = pad
		return pad, samePort
	}
	return data, false
}

// ioRegistersFirst〜ioRegistersLast は APU・コントローラのレジスタの範囲。CPU のアドレスバスがこの範囲にあるときだけ、
// DMA の読み出しがこれらのレジスタにつながる。そのときは DMA のアドレスと ioRegisterSelectMask の AND でレジスタが選ばれる。
const (
	ioRegistersFirst     uint16 = 0x4000
	ioRegistersLast      uint16 = 0x401F
	ioRegisterSelectMask uint16 = 0x001F
)

// dmaReadMemory は DMA が addr を読んだ値と、何かがデータバスに値を出したか（driven）を返す。
// APU・コントローラのレジスタ（$4000〜$401F）は読まない（dmaRead が CPU のアドレスバスを見て決める）。
// readMemory と違い PPU のレジスタも読み、何かが値を出したかも返す（OAMDMA とコントローラの衝突で要る）。
// 何もつながっていなければ外のデータバスの値（オープンバス）で、driven は false。
func (b *bus) dmaReadMemory(addr uint16) (data byte, driven bool) {
	switch {
	case addr <= 0x1FFF:
		return b.ram[addr&0x07FF], true
	case addr <= 0x3FFF:
		return b.ppu.readRegister(addr), true
	case addr >= 0x6000:
		if data, ok := b.cart.readPRG(addr); ok {
			return data, true
		}
	}
	return b.openBus, false
}

// cpuRead は CPU の読み出し 1 サイクルぶんを、時間を進めずに行う。
// コントローラは、同じポートを続けて読むあいだ（rereading。DMA で止まって読み直すあいだ）は 1 回しか進まない。
// 読んだ値は CPU の中のデータバスに載る（DMA の読み出しは dmaRead で、外のバスにだけ載る）。
func (b *bus) cpuRead(addr uint16, rereading bool) byte {
	if (addr == 0x4016 || addr == 0x4017) && rereading {
		data := b.pads[addr-0x4016].read(b.padStrobe, false) | b.openBus&padOpenBusMask
		b.putOnBuses(data)
		return data
	}
	data := b.readNoTick(addr)
	b.internalBus = data // 外のバスは readNoTick が残す（$4015 は残さない）
	return data
}
