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
func (b *bus) serviceDMA(haltAddr uint16, hasHaltAddr bool) {
	if !b.oamDMAPending && !b.dmcDMAWanted() {
		return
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
			b.repeatHaltedRead(haltAddr, hasHaltAddr)
		case get && dmcWanted && dmcWaited >= dmcDMAWaitCycles:
			addr, ok := b.apu.dmcRequest()
			if ok {
				b.apu.dmcFill(b.readDMA(addr))
			}
			b.lastCycleRead = false
			dmcWanted = false // 読んだので、待ったサイクルを 0 からにする
			dmcWaited = 0
		case get && oamActive && !oamLatched && oamCount < oamDMABytes:
			oamLatch = b.readDMA(oamSrc | uint16(oamCount))
			oamLatched = true
			b.lastCycleRead = false
		case !get && oamLatched:
			b.ppu.writeRegister(0x2004, oamLatch)
			oamLatched = false
			oamCount++
			b.lastCycleRead = false
		default:
			// DMA がバスを使わないサイクル（ダミー・get / put にそろえるサイクル）では、CPU が止まった読み出しを繰り返す
			b.repeatHaltedRead(haltAddr, hasHaltAddr)
		}
		b.tickEnd()
		if b.haltedCycleEnd != nil {
			b.haltedCycleEnd()
		}
		if dmcWanted {
			dmcWaited++
		}
	}
}

// dmcDMAWanted は DMC がサンプルの読み出し（DMA）を待っているか。
func (b *bus) dmcDMAWanted() bool {
	_, ok := b.apu.dmcRequest()
	return ok
}

// repeatHaltedRead は、DMA で止まっている CPU が読み出しを繰り返すサイクル。読み出しの副作用（$2007 の v、$4015 のフラグ）も起きる。
func (b *bus) repeatHaltedRead(addr uint16, hasAddr bool) {
	if !hasAddr {
		b.lastCycleRead = false
		return
	}
	b.recordAccess(accessHaltedRead, addr, b.cpuRead(addr))
}

// cpuRead は CPU の読み出し 1 サイクルぶんを、時間を進めずに行う。
// コントローラは、同じポートを続けて読むあいだ（読み出しのサイクルが途切れないあいだ）は 1 回しか進まない。
func (b *bus) cpuRead(addr uint16) byte {
	var data byte
	if (addr == 0x4016 || addr == 0x4017) && b.lastCycleRead && b.lastReadAddr == addr {
		data = b.pads[addr-0x4016].read(b.padStrobe, false) | b.openBus&padOpenBusMask
		b.openBus = data
	} else {
		data = b.readDMA(addr)
	}
	b.lastCycleRead = true
	b.lastReadAddr = addr
	return data
}
