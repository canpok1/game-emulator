package gb

// 仕様: docs/spec/gb/memory-map.md の「OAM DMA」

const (
	// dmaAddr は OAM DMA のレジスタ。
	dmaAddr = 0xFF46
	// dmaLength は OAM DMA で写すバイト数（OAM の大きさ）。
	dmaLength = 160
)

// dma は OAM DMA。$FF46 に $XX を書くと、$XX00〜$XX9F を 1 M サイクルに 1 バイトずつ OAM へ写す。
type dma struct {
	reg byte // 最後に $FF46 に書いた値

	// starting は、書き込みから転送を始めるまでの残りの M サイクル数（0 なら予定は無い）
	starting int
	// pendingSrc は、starting が 0 になったときに始める転送の元のアドレス。転送中に書き直したときは、
	// いまの転送（src）を starting のあいだ続けてから、こちらで始め直す
	pendingSrc uint16

	active bool   // 転送中（CPU は $FF00 より下を使えない）
	src    uint16 // 転送中の元のアドレスの先頭
	index  int    // 次に写すバイトの番号
}

// write は $FF46 への書き込み。書いた M サイクルの次の、さらに次の M サイクルから転送する（転送中に書くと、新しい転送で始め直す）。
// 元のアドレスの上位バイトが $E0 以上なら、$2000 引いた WRAM から写す（docs/spec/gb/memory-map.md の「OAM DMA」）。
func (d *dma) write(v byte) {
	d.reg = v
	d.pendingSrc = uint16(v) << 8
	if d.pendingSrc >= echoStart {
		d.pendingSrc -= echoStart - wramStart
	}
	d.starting = 1
}

// tick は 1 M サイクル進める。転送中なら read で元を 1 バイト読み、oam に書く。
// read は CPU の読み出し（gb.read）ではなくメモリマップそのもの（bus.read）を渡す。DMA 自身は塞がれないため。
func (d *dma) tick(read func(uint16) byte, oam *[dmaLength]byte) {
	if d.active {
		oam[d.index] = read(d.src + uint16(d.index))
		d.index++
		if d.index == dmaLength {
			d.active = false
		}
	}
	if d.starting > 0 {
		d.starting--
		if d.starting == 0 {
			d.active = true
			d.src = d.pendingSrc
			d.index = 0
		}
	}
}
