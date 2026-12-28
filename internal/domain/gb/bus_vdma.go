package gb

// 仕様: docs/spec/gb/cgb.md の「VRAM への DMA」

// VRAM への DMA のレジスタのアドレス（GBC だけ）。
const (
	vdmaSrcHighAddr = 0xFF51 // 写し元の上位（書くだけ）
	vdmaSrcLowAddr  = 0xFF52 // 写し元の下位（書くだけ）
	vdmaDstHighAddr = 0xFF53 // 写し先の上位（書くだけ）
	vdmaDstLowAddr  = 0xFF54 // 写し先の下位（書くだけ）
	vdmaLenAddr     = 0xFF55 // 長さ・始める
)

const (
	// vdmaBlockBytes は 1 回（HDMA では HBlank 1 回）に写すバイト数。
	vdmaBlockBytes = 16
	// vdmaBytesPerMCycle は 1 M サイクルに写すバイト数（16 バイトを 8 M サイクル。倍速モードでは 16 M サイクルなので半分）。
	vdmaBytesPerMCycle = 2
	// vdmaLowMask は写し元・写し先の下位バイトの使うビット（下位 4 ビットは 0 として扱う）。
	vdmaLowMask = 0xF0
	// vdmaHighMask は写し元・写し先の上位バイト。
	vdmaHighMask = 0xFF00
	// vdmaLenFlag は VDMA_LEN の bit 7。書くときは 1 で HDMA（0 で GDMA）、読むときは 1 で進んでいない（書くときと向きが逆）。
	vdmaLenFlag = 0x80
	// vdmaLenMask は VDMA_LEN の長さのビット（16 バイトの数 − 1）。
	vdmaLenMask = 0x7F
	// vdmaEchoStart は、写し元をエコー RAM の位置（$E000〜）にしたときの扱いの境目。
	// $E000 以上は $F000 以上とみなし、どこからも読まない。SameBoy（MIT）の Core/memory.c に合わせた（Pan Docs は写し元を $DFF0 までとだけ書く）。
	vdmaEchoStart = 0xE000
	vdmaEchoFill  = 0xF000
)

// vdma は VRAM への DMA（GDMA と HDMA）。
type vdma struct {
	src uint16 // 次に読む写し元。転送が終わってもそのまま残る
	// dst は次に書く写し先。VRAM の中の位置は下位 13 ビット（copyVDMAByte）で、上位のビットも 16 ビット全体で数え続け、
	// 0 に戻ると転送を止める（finishBlock）
	dst uint16
	// blocks は残りの 16 バイトの数。VDMA_LEN を読むと blocks − 1 が見える（0 なら $7F）。HDMA を止める書き込みでは書いた長さになる
	blocks int
	// hblank は HDMA が進んでいる（画面の HBlank ごとに 1 回写すのを待っている）。画面のモードではない
	hblank bool
	// running は、いま写している（CPU を止めて写す）。GDMA は全部、HDMA は 16 バイト写すと下ろす
	running bool
	// hblankEdge は、画面が HBlank に入った（ライン 0〜143）。次に CPU がバスを使う前に見て、HDMA なら 16 バイト写す
	hblankEdge bool
	// missed は、HDMA の HBlank に CPU が HALT で止まっていて写せなかった。CPU が動き出したときに HBlank のままなら写す
	missed bool
}

// read は VDMA_LEN を読む。写し元・写し先のレジスタは書くだけ（openBus）。
// HDMA が進んでいるあいだは bit 7 が 0 で残りの長さ、終わったか止めたあとは bit 7 が 1（終わると $FF）。
func (v *vdma) read(addr uint16) byte {
	if addr != vdmaLenAddr {
		return openBus
	}
	r := byte(v.blocks-1) & vdmaLenMask
	if !v.hblank && !v.running {
		r |= vdmaLenFlag
	}
	return r
}

// write は VRAM への DMA のレジスタ addr に書く。hblankNow は、いま画面が HBlank か（LCD が切れているときも真）。
// VDMA_LEN に書くと転送を始める。bit 7 が 0 なら GDMA で、HDMA が進んでいるあいだに書くと HDMA を止める。
func (v *vdma) write(addr uint16, data byte, hblankNow bool) {
	switch addr {
	case vdmaSrcHighAddr:
		v.src = uint16(data)<<8 | (v.src & vdmaLowMask)
		if v.src >= vdmaEchoStart {
			v.src |= vdmaEchoFill
		}
	case vdmaSrcLowAddr:
		v.src = (v.src & vdmaHighMask) | uint16(data&vdmaLowMask)
	case vdmaDstHighAddr:
		v.dst = uint16(data)<<8 | (v.dst & vdmaLowMask)
	case vdmaDstLowAddr:
		v.dst = (v.dst & vdmaHighMask) | uint16(data&vdmaLowMask)
	case vdmaLenAddr:
		// 止めるときも長さは書いた値になる（Pan Docs は残りの長さが読めると書くが、実機で確かめた SameSuite の hdma_lcd_off は書いた値を期待する）
		v.blocks = int(data&vdmaLenMask) + 1
		if data&vdmaLenFlag == 0 && v.hblank {
			v.hblank = false
			return
		}
		v.hblank = data&vdmaLenFlag != 0
		// GDMA はすぐ全部写す。HDMA は HBlank のあいだに始めると、すぐ最初の 16 バイトを写す
		v.running = !v.hblank || hblankNow
	}
}

// canRead は、写し元 addr から読めるか（ROM・外部 RAM・WRAM）。それ以外は $FF を写す。
func (v *vdma) canRead(addr uint16) bool {
	return addr < vramStart || (addr >= extRAMStart && addr < echoStart)
}

// copyVDMAByte は VRAM への DMA で 1 バイトを写し、写し元・写し先を進める。写し先は CPU から見えているバンク（VBK）。
// モード 3 に写したときにどうなるかは出典に無いので、SameBoy と同じく画面が VRAM を使っているかに関係なく書く。
// 読めない写し元（VRAM・$E000 以上）は、SameBoy は直前のバスの値を写すが、このエミュレータはバスの値を持たないので $FF を写す。
func (b *bus) copyVDMAByte() {
	v := &b.vdma
	data := byte(openBus)
	if v.canRead(v.src) {
		data = b.read(v.src)
	}
	b.ppu.vram[int(b.ppu.vbk)*vramBankSize+int(v.dst&(vramBankSize-1))] = data
	v.src++
	v.dst++
}

// finishBlock は 16 バイト写し終えたときに呼ぶ。全部写したか写し先が 0 に戻ったら転送を終え、
// HDMA なら次の HBlank まで待つ。
func (v *vdma) finishBlock() {
	v.blocks--
	switch {
	case v.blocks == 0 || v.dst == 0:
		v.running, v.hblank = false, false
	case v.hblank:
		v.running = false
	}
}

// runVDMA は、CPU がバスを使う前（read・write・idle の初め）に呼び、VRAM への DMA で写すものがあれば、CPU を止めて写す
// （そのあいだもハードは進む）。状態は次のように移る。
//   - GDMA・HBlank のあいだに始めた HDMA は、書いたときに running になっている
//   - HDMA が進んでいて、画面が HBlank に入った（hblankEdge）ら running にする。CPU が HALT で止まっていたら missed にして写さない
//   - missed のまま CPU が動き出したら、まだ HBlank なら running にする
//   - running のあいだ 16 バイトずつ写す（finishBlock が、HDMA なら 16 バイトで、GDMA なら全部で下ろす）
func (g *gb) runVDMA() {
	v := &g.bus.vdma
	if v.hblankEdge {
		v.hblankEdge = false
		if v.hblank {
			// STOP で止まっているあいだ（速さの切り替えで止まっているあいだも）も写さない（SameBoy と同じ）
			asleep := g.cpu.halted || g.cpu.stopped
			v.missed = asleep
			v.running = !asleep
		}
	}
	if v.missed && !g.cpu.halted && !g.cpu.stopped {
		v.missed = false
		v.running = v.hblank && g.bus.ppu.mode == modeHBlank
	}
	// 写す速さは CPU の速さによらない（16 バイトを 8 µs）ので、倍速モードでは 1 M サイクルに 1 バイト
	perCycle := vdmaBytesPerMCycle
	if g.bus.cgb.doubleSpeed {
		perCycle /= 2
	}
	for v.running {
		for range vdmaBlockBytes / perCycle {
			for range perCycle {
				g.bus.copyVDMAByte()
			}
			g.bus.tick()
		}
		v.finishBlock()
	}
}
