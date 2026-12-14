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
	// vdmaBytesPerMCycle は 1 M サイクルに写すバイト数（16 バイトを 8 M サイクル）。
	vdmaBytesPerMCycle = 2
	// vdmaLowMask は写し元・写し先の下位の使うビット（下位 4 ビットは 0 として扱う）。
	vdmaLowMask = 0xF0
	// vdmaLenHBlank は VDMA_LEN の bit 7（書くと 1 で HDMA、読むと 1 で進んでいない）。
	vdmaLenHBlank = 0x80
	// vdmaLenMask は VDMA_LEN の長さのビット（16 バイトの数 − 1）。
	vdmaLenMask = 0x7F
	// vdmaEchoStart は、写し元をエコー RAM の位置（$E000〜）にしたときの扱いの境目。
	// $E000 以上は $F000 以上とみなし、どこからも読めない（$FF）。SameBoy（MIT）の Core/memory.c に合わせた（Pan Docs は写し元を $DFF0 までとだけ書く）。
	vdmaEchoStart = 0xE000
	vdmaEchoFill  = 0xF000
)

// vdma は VRAM への DMA（GDMA と HDMA）。
type vdma struct {
	src uint16 // 次に読む写し元。転送が終わってもそのまま残る
	// dst は次に書く写し先。VRAM の中の位置は下位 13 ビットで、上位のビットは数え続け、0 に戻ると転送を止める
	dst uint16
	// blocks は残りの 16 バイトの数。VDMA_LEN を読むと blocks − 1 が見える（0 なら $7F）
	blocks int
	// hblank は HDMA が進んでいる（HBlank ごとに 1 回写すのを待っている）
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
		r |= vdmaLenHBlank
	}
	return r
}

// write は VRAM への DMA のレジスタ addr に書く。hblankNow は、いま画面が HBlank か（LCD が切れているときも真）。
// VDMA_LEN に書くと転送を始める。bit 7 が 0 なら GDMA で、HDMA が進んでいるあいだに書くと HDMA を止める。
func (v *vdma) write(addr uint16, data byte, hblankNow bool) {
	switch addr {
	case vdmaSrcHighAddr:
		v.src = uint16(data)<<8 | v.src&vdmaLowMask
		if v.src >= vdmaEchoStart {
			v.src |= vdmaEchoFill
		}
	case vdmaSrcLowAddr:
		v.src = v.src&0xFF00 | uint16(data&vdmaLowMask)
	case vdmaDstHighAddr:
		v.dst = uint16(data)<<8 | v.dst&vdmaLowMask
	case vdmaDstLowAddr:
		v.dst = v.dst&0xFF00 | uint16(data&vdmaLowMask)
	case vdmaLenAddr:
		// 止めるときも長さは書いた値になる（Pan Docs は残りの長さが読めると書くが、実機で確かめた SameSuite の hdma_lcd_off は書いた値を期待する）
		v.blocks = int(data&vdmaLenMask) + 1
		if data&vdmaLenHBlank == 0 && v.hblank {
			v.hblank = false
			return
		}
		v.hblank = data&vdmaLenHBlank != 0
		// GDMA はすぐ全部写す。HDMA は HBlank のあいだに始めると、すぐ最初の 16 バイトを写す
		v.running = !v.hblank || hblankNow
	}
}

// canRead は、写し元 addr から読めるか（ROM・外部 RAM・WRAM）。それ以外は $FF を写す。
func (v *vdma) canRead(addr uint16) bool {
	return addr < vramStart || (addr >= extRAMStart && addr < echoStart)
}

// copyVDMAByte は VRAM への DMA で 1 バイトを写し、写し元・写し先を進める。写し先は CPU から見えているバンク（VBK）で、
// 画面が VRAM を使っているかに関係なく書く。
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

// runVDMA は、CPU がバスを使う前に呼び、VRAM への DMA で写すものがあれば、CPU を止めて写す（そのあいだもハードは進む）。
// HDMA は HBlank に入ったときに 16 バイト写す。CPU が HALT で止まっているあいだは写さず、動き出してからまだ HBlank なら写す。
func (g *gb) runVDMA() {
	v := &g.bus.vdma
	if v.hblankEdge {
		v.hblankEdge = false
		if v.hblank {
			v.missed = g.cpu.halted
			v.running = !g.cpu.halted
		}
	}
	if v.missed && !g.cpu.halted {
		v.missed = false
		v.running = v.hblank && g.bus.ppu.mode == modeHBlank
	}
	for v.running {
		for range vdmaBlockBytes / vdmaBytesPerMCycle {
			for range vdmaBytesPerMCycle {
				g.bus.copyVDMAByte()
			}
			g.tick()
		}
		v.finishBlock()
	}
}
