package gba

// 仕様: docs/spec/gba/apu.md の「DMA の音」

const (
	fifoSize = 32
	// fifoRequest は、残りがこれ以下になったら DMA に続きを頼む数
	fifoRequest = 16
	// fifoTransfers は、1 回の DMA で写す回数（32 ビットずつ）
	fifoTransfers = 4
)

// SOUNDCNT_H のうち A のビット。B は 4 つ上。
const (
	fifoRight  = 1 << 8
	fifoLeft   = 1 << 9
	fifoTimer1 = 1 << 10
	fifoReset  = 1 << 11
)

// soundFIFO は、DMA の音の 1 つのチャンネル。
type soundFIFO struct {
	data [fifoSize]int8
	// first は次に出す場所、count は残りの数
	first, count int
	// sample は出している値
	sample int8
}

func (f *soundFIFO) reset() {
	*f = soundFIFO{}
}

// write は、mask のバイトの値を下位から順に足す。いっぱいなら捨てる。
func (f *soundFIFO) write(v, mask uint16) {
	for ; mask != 0; v, mask = v>>8, mask>>8 {
		if mask&0xFF == 0 || f.count == fifoSize {
			continue
		}
		f.data[(f.first+f.count)%fifoSize] = int8(v)
		f.count++
	}
}

// next は、次の値を出す。空なら、出している値のまま。
func (f *soundFIFO) next() {
	if f.count == 0 {
		return
	}
	f.sample = f.data[f.first]
	f.first = (f.first + 1) % fifoSize
	f.count--
}

// clockFIFO は、時刻 at にタイマー i（0 か 1）があふれたときの処理。そのタイマーを使うチャンネルの値を進め、足りなければ DMA を始める。
func (b *bus) clockFIFO(i int, at int64) {
	a := &b.apu
	if !a.enabled() {
		return
	}
	control := *a.reg(regSOUNDCNTH)
	for n := range a.fifo {
		uses := 0
		if control>>(4*n)&fifoTimer1 != 0 {
			uses = 1
		}
		if uses != i {
			continue
		}
		a.catchUp(at)
		f := &a.fifo[n]
		f.next()
		if f.count <= fifoRequest && b.dma.triggerFIFO(regFIFOA+uint32(n)*4) {
			b.clk.yield()
		}
	}
}
