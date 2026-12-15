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
				b.apu.dmcFill(b.dmaRead(addr, haltAddr, hasHaltAddr, false))
			}
			dmcWanted = false // 読んだので、待ったサイクルを 0 からにする
			dmcWaited = 0
			rereading = false
		case get && oamActive && !oamLatched && oamCount < oamDMABytes:
			oamLatch = b.dmaRead(oamSrc|uint16(oamCount), haltAddr, hasHaltAddr, true)
			oamLatched = true
			rereading = false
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

// dmaRead は DMA（OAMDMA・DMC）の読み出し 1 回を、時間を進めずに行う。読んだ値は外のデータバスにだけ残す。
//
// $4000〜$401F の APU・コントローラのレジスタは、CPU のアドレスバス（止まった CPU が読もうとしているアドレス cpuAddr）が
// $4000〜$401F のときだけつながる。つながっていないと、DMA が $4015〜$4017 を読んでもオープンバスになる。
// つながっているときは、DMA が読むアドレスの下位 5 ビットでレジスタが選ばれ（アドレス空間の $20 ごとにミラー）、
// メモリの読み出しとぶつかる（バスの衝突）。$4015 なら APU の状態（bit 5 はメモリから読んだ値）を返し
// （外のデータバスは変えない。フレーム割り込みフラグも下ろす）、
// $4016・$4017 なら bit 0 をコントローラから取り、bit 7〜5 はメモリから読んだ値のまま。
// ただし OAMDMA がメモリ（RAM・ROM・PPU のレジスタ）を読んだときは、コントローラの値は見えない
// （AccuracyCoin の APU Register Activation・DMC DMA Bus Conflicts のコメント、TriCNES の Fetch）。
func (b *bus) dmaRead(addr, cpuAddr uint16, hasCPUAddr, oam bool) byte {
	data, driven := b.dmaReadMemory(addr)
	b.openBus = data
	if !hasCPUAddr || cpuAddr < apuRegistersFirst || cpuAddr > apuRegistersLast {
		return data
	}
	switch reg := apuRegistersFirst | addr&apuRegistersMask; reg {
	case 0x4015:
		// bit 5 は、DMA がメモリから読んだ値（オープンバスならその値）の bit 5
		return b.apu.readStatus() | data&apuStatusInternalBusMask
	case 0x4016, 0x4017:
		pad := b.pads[reg-0x4016].read(b.padStrobe, true) | data&padOpenBusMask
		if oam && driven {
			return data
		}
		b.openBus = pad
		return pad
	}
	return data
}

// apuRegistersFirst・apuRegistersLast は、CPU のアドレスバスがこの範囲にあるとき APU・コントローラのレジスタがつながる範囲。
const (
	apuRegistersFirst uint16 = 0x4000
	apuRegistersLast  uint16 = 0x401F
	apuRegistersMask  uint16 = 0x001F
)

// dmaReadMemory は DMA が addr を読んだ値と、何かがデータバスに値を出したか（driven）を返す。
// APU・コントローラのレジスタ（$4000〜$401F）は読まない（dmaRead が CPU のアドレスバスを見て決める）。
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
