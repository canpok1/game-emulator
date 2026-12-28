package gb

// 仕様: docs/spec/gb/cgb.md（WRAM・VRAM のバンク、増える I/O レジスタ）

// GBC（CGB モード）で増える I/O レジスタのアドレス。
const (
	spdAddr   = 0xFF4D // 倍速モード
	vbkAddr   = 0xFF4F // VRAM のバンク
	rpAddr    = 0xFF56 // 赤外線
	opriAddr  = 0xFF6C // スプライトの重なりの優先
	wbkAddr   = 0xFF70 // WRAM のバンク
	ff72Addr  = 0xFF72 // 用途の分からないレジスタ（全ビット読み書き）
	ff73Addr  = 0xFF73 // 用途の分からないレジスタ（全ビット読み書き）
	ff74Addr  = 0xFF74 // 用途の分からないレジスタ（全ビット読み書き）
	ff75Addr  = 0xFF75 // 用途の分からないレジスタ（bit 4〜6 だけ読み書き）
	pcm12Addr = 0xFF76 // CH1・CH2 の出力（読むだけ）
	pcm34Addr = 0xFF77 // CH3・CH4 の出力（読むだけ）
)

const (
	// wramBankSize は WRAM の 1 バンクの大きさ（4KB）。
	wramBankSize = 0x1000
	// wramSizeDMG・wramSizeCGB は WRAM の大きさ。白黒の GB は 2 バンク（8KB）、GBC は 8 バンク（32KB）。
	wramSizeDMG = 2 * wramBankSize
	wramSizeCGB = 8 * wramBankSize
	// wbkMask は WBK の読み書きできるビット（bit 0〜2）。
	wbkMask = 0x07
	// vramBankSize は VRAM の 1 バンクの大きさ（8KB）。
	vramBankSize = extRAMStart - vramStart
	// vramSizeDMG・vramSizeCGB は VRAM の大きさ。白黒の GB は 1 バンク（8KB）、GBC は 2 バンク（16KB）。
	vramSizeDMG = vramBankSize
	vramSizeCGB = 2 * vramBankSize
	// vbkMask は VBK の読み書きできるビット（bit 0）。
	vbkMask = 0x01
	// rpWritable は RP の書けるビット（bit 0 = LED、bit 6〜7 = 受け取りを有効にする）。
	// ほかのビットは 1 で読める。bit 1（受け取っている信号）は 0 なら受け取っているで、相手がいないのでいつも 1。
	rpWritable = 0xC1
	// opriMask は OPRI の読み書きできるビット（bit 0）。
	opriMask = 0x01
	// ff75Mask は $FF75 の読み書きできるビット（bit 4〜6）。
	ff75Mask = 0x70
	// pcmShift は PCM12・PCM34 の上位 4 ビット（CH2・CH4）の位置。
	pcmShift = 4
	// spdDouble・spdPrepare は SPD の今の速さ（bit 7、読むだけ）と切り替えの準備（bit 0）。ほかのビットは 1 で読める。
	spdDouble  = 0x80
	spdPrepare = 0x01
	// spdUnused は SPD の使わないビット（bit 1〜6）。読むと 1
	spdUnused = 0x7E
	// speedSwitchMCycles は、STOP で速さを切り替えたあと CPU が止まる M サイクル数（8200 T サイクル）。そのあいだ DIV は進まない。
	speedSwitchMCycles = 2050
)

// cgbRegs は GBC（CGB モード）で増える、ほかの部品に属さないレジスタ。
// 電源投入時はすべて 0（WBK・RP はそれぞれ $F8・$3E で読める。docs/spec/gb/cgb.md の「電源投入」）。
type cgbRegs struct {
	wbk byte // WRAM のバンク（bit 0〜2）
	rp  byte // 赤外線（書けるビットだけ）
	// opri はスプライトの重なりの優先（bit 0。0 = OAM の順で決める GBC の決め方、1 = X 座標で決める白黒の GB の決め方）。
	// 電源投入時は 0。この部品では値を持つだけで、描き方には使わない
	opri         byte
	undocumented [4]byte // $FF72〜$FF75（用途の分からないレジスタ）

	// 倍速モード（docs/spec/gb/cgb.md の「倍速モード」）
	doubleSpeed bool // 倍速で動いている（SPD の bit 7）
	prepare     bool // 切り替えの準備（SPD の bit 0）
	// switchWait は、速さを切り替えたあと CPU が止まっている残りの M サイクル数（切り替えたあとの速さの M サイクルで数える。
	// 出典には単位の記述が無く、SameBoy に合わせた）。0 でなければ CPU は STOP と同じく命令を実行しない
	switchWait int
	// oddCycle は、倍速モードで、音とカートリッジの時計を進めない側の M サイクルか（倍速では CPU の 2 M サイクルが
	// ふつうの速さの 1 M サイクルにあたり、そのうち 2 回目だけで進める）
	oddCycle bool
}

// spd は SPD を読んだ値。
func (c *cgbRegs) spd() byte {
	v := byte(spdUnused)
	if c.doubleSpeed {
		v |= spdDouble
	}
	if c.prepare {
		v |= spdPrepare
	}
	return v
}

// dotsPerCycle は CPU の 1 M サイクルの画面のドット数（ふつうは 4、倍速では 2）。
func (b *bus) dotsPerCycle() int {
	if b.cgb.doubleSpeed {
		return dotsPerMCycle / 2
	}
	return dotsPerMCycle
}

// wramOffset は WRAM（$C000〜$DFFF。エコー RAM は $C000 からの位置に直してから渡す）の位置 off を、b.wram の添字にする。
// $D000〜$DFFF は、GBC では WBK で選んだバンク（0 を書くとバンク 1）、白黒の GB ではバンク 1。
func (b *bus) wramOffset(off uint16) int {
	if off < wramBankSize {
		return int(off)
	}
	bank := 1
	if b.model == modelCGB && b.cgb.wbk != 0 {
		bank = int(b.cgb.wbk)
	}
	return bank*wramBankSize + int(off-wramBankSize)
}

// vramOffset は VRAM（$8000〜$9FFF）のアドレス addr を、CPU から見えるバンク（VBK）の ppu.vram の添字にする。
func (b *bus) vramOffset(addr uint16) int {
	return int(b.ppu.vbk)*vramBankSize + int(addr-vramStart)
}

// readCGBIO は GBC で増える I/O レジスタ addr を読む。ok が false なら、このハードには無いレジスタ（白黒の GB では $FF を読む）。
func (b *bus) readCGBIO(addr uint16) (v byte, ok bool) {
	if b.model != modelCGB {
		return 0, false
	}
	switch addr {
	case spdAddr:
		return b.cgb.spd(), true
	case vbkAddr:
		return b.ppu.vbk | ^byte(vbkMask), true
	case rpAddr:
		return b.cgb.rp | ^byte(rpWritable), true
	case bgpiAddr, bgpdAddr, obpiAddr, obpdAddr:
		return b.ppu.readPalette(addr)
	case vdmaSrcHighAddr, vdmaSrcLowAddr, vdmaDstHighAddr, vdmaDstLowAddr, vdmaLenAddr:
		return b.vdma.read(addr), true
	case opriAddr:
		return b.cgb.opri | ^byte(opriMask), true
	case wbkAddr:
		return b.cgb.wbk | ^byte(wbkMask), true
	case ff72Addr, ff73Addr, ff74Addr:
		return b.cgb.undocumented[addr-ff72Addr], true
	case ff75Addr:
		return b.cgb.undocumented[addr-ff72Addr] | ^byte(ff75Mask), true
	case pcm12Addr:
		b.apu.catchUp()
		return b.apu.ch1.output() | b.apu.ch2.output()<<pcmShift, true
	case pcm34Addr:
		b.apu.catchUp()
		return b.apu.ch3.output() | b.apu.ch4.output()<<pcmShift, true
	}
	return 0, false
}

// writeCGBIO は GBC で増える I/O レジスタ addr に書く。このハードに無いレジスタへの書き込みは無視する。
func (b *bus) writeCGBIO(addr uint16, v byte) {
	if b.model != modelCGB {
		return
	}
	switch addr {
	case spdAddr:
		b.cgb.prepare = v&spdPrepare != 0
	case vbkAddr:
		b.ppu.vbk = v & vbkMask
	case rpAddr:
		b.cgb.rp = v & rpWritable
	case bgpiAddr, bgpdAddr, obpiAddr, obpdAddr:
		b.ppu.writePalette(addr, v)
	case vdmaSrcHighAddr, vdmaSrcLowAddr, vdmaDstHighAddr, vdmaDstLowAddr, vdmaLenAddr:
		// LCD が切れているときは HBlank と同じく、HDMA をすぐ始める
		b.vdma.write(addr, v, b.ppu.lcdc&lcdcEnable == 0 || b.ppu.mode == modeHBlank)
	case opriAddr:
		b.cgb.opri = v & opriMask
	case wbkAddr:
		b.cgb.wbk = v & wbkMask
	case ff72Addr, ff73Addr, ff74Addr:
		b.cgb.undocumented[addr-ff72Addr] = v
	case ff75Addr:
		b.cgb.undocumented[addr-ff72Addr] = v & ff75Mask
	}
}
