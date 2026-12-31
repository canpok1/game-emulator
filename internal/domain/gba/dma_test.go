package gba

import "testing"

const (
	testDMASource = 0x02000100
	testDMADest   = 0x03000100
	testDMA0      = 0x040000B0 // DMA0 のレジスタの先頭
)

// setDMA は DMA i のレジスタに書く。
func (b *bus) setDMA(i, source, dest, length, control uint32) {
	base := testDMA0 + i*dmaRegisters
	b.write32(base, source)
	b.write32(base+4, dest)
	b.write32(base+8, control<<16|length)
}

// TestDMAAddress は、写し元・写し先の動かし方と幅を確かめる。写し元には 16 ビットずつ 1, 2, 3, … と置く。
func TestDMAAddress(t *testing.T) {
	t.Parallel()

	const middle = 4 // 写し先は、4 番目から
	tests := []struct {
		name    string
		control uint32
		length  uint32
		want    [8]uint32 // 写し先の、16 ビットずつの値
	}{
		{"when both increment, copy", 0, 3, [8]uint32{4: 5, 5: 6, 6: 7}},
		{"when dest decrements, reverse", dmaDecrement << 5, 3, [8]uint32{4: 5, 3: 6, 2: 7}},
		{"when dest is fixed, keep the last", dmaFixed << 5, 3, [8]uint32{4: 7}},
		{"when source decrements, reverse", dmaDecrement << 7, 3, [8]uint32{4: 5, 5: 4, 6: 3}},
		{"when source is fixed, fill", dmaFixed << 7, 3, [8]uint32{4: 5, 5: 5, 6: 5}},
		{"when word, copy 32bit each", dmaWord, 2, [8]uint32{4: 5, 5: 6, 6: 7, 7: 8}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			for i := range uint32(8) {
				b.write16(testDMASource+i*2, i+1)
			}
			b.setDMA(3, testDMASource+middle*2, testDMADest+middle*2, tt.length, dmaEnable|tt.control)
			b.advance(100)

			var got [8]uint32
			for i := range got {
				got[i] = b.read16(testDMADest + uint32(i)*2)
			}
			if got != tt.want {
				t.Errorf("wrong data\nwant:%v\ngot :%v", tt.want, got)
			}
			if got := b.read16(testDMA0 + 3*dmaRegisters + 10); got&dmaEnable != 0 {
				t.Errorf("wrong enable bit after finish\nwant:%d\ngot :%#x", 0, got)
			}
		})
	}
}

// TestDMACycles は、写すのにかかるサイクル数を確かめる。
func TestDMACycles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		source  uint32
		dest    uint32
		control uint32
		want    int64
	}{
		{"when EWRAM to IWRAM 16bit, 3 + 1 each and 2I", testDMASource, testDMADest, 0, 4*(3+1) + 2},
		{"when EWRAM to IWRAM 32bit, 6 + 1 each and 2I", testDMASource, testDMADest, dmaWord, 4*(6+1) + 2},
		{"when ROM to IWRAM 16bit, 1N + 3S and 2I", testROM, testDMADest, 0, (5 + 3*3) + 4 + 2},
		{"when ROM to ROM, 4I", testROM, testROM + 0x100, 0, 2*(5+3*3) + 4},
		{"when source crosses 128KB of ROM, N again", testROM + 0x1FFFC, testDMADest, 0, (5 + 3 + 5 + 3) + 4 + 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			b.setDMA(3, tt.source, tt.dest, 4, dmaEnable|tt.control)
			b.processEvents()
			start := b.clk.now
			b.runDMA()
			if got := b.clk.now - start; got != tt.want {
				t.Errorf("wrong cycles\nwant:%d\ngot :%d", tt.want, got)
			}
		})
	}
}

// TestDMATiming は、始まる時期と繰り返しを確かめる。写し元は増えるので、写し先（そのまま）の値で何回写したかが分かる。
func TestDMATiming(t *testing.T) {
	t.Parallel()

	const (
		fixed    = dmaFixed << 5
		vblank   = dmaAtVBlank << 12
		hblank   = dmaAtHBlank << 12
		toVBlank = cyclesPerLine * screenHeight
	)
	tests := []struct {
		name    string
		control uint32
		cycles  int64
		want    uint32 // 写した回数
		wantOn  bool
	}{
		{"when VBlank and before it, wait", fixed | vblank, toVBlank - 100, 0, true},
		{"when VBlank, copy once and stop", fixed | vblank, 2*cyclesPerFrame + toVBlank, 1, false},
		{"when VBlank with repeat, copy every frame", fixed | vblank | dmaRepeat, 2*cyclesPerFrame + toVBlank + 100, 3, true},
		{"when HBlank, copy once and stop", fixed | hblank, cyclesPerFrame, 1, false},
		{"when HBlank with repeat, copy every visible line", fixed | hblank | dmaRepeat, cyclesPerFrame, screenHeight, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			for i := range uint32(screenHeight * 2) {
				b.write16(testDMASource+i*2, i+1)
			}
			b.setDMA(1, testDMASource, testDMADest, 1, dmaEnable|tt.control)
			b.advance(tt.cycles)

			if got := b.read16(testDMADest); got != tt.want {
				t.Errorf("wrong number of transfers\nwant:%d\ngot :%d", tt.want, got)
			}
			if got := b.read16(testDMA0+dmaRegisters+10)&dmaEnable != 0; got != tt.wantOn {
				t.Errorf("wrong enable bit\nwant:%v\ngot :%v", tt.wantOn, got)
			}
		})
	}
}

// TestDMARepeatReload は、写し先を戻す設定（3）の繰り返しで、1 回目と 2 回目のあいだに書いたレジスタが、2 回目にどう効くかを確かめる。
func TestDMARepeatReload(t *testing.T) {
	t.Parallel()

	const (
		control = dmaEnable | dmaRepeat | dmaAtHBlank<<12 | dmaReload<<5
		dma1    = testDMA0 + dmaRegisters
	)
	tests := []struct {
		name  string
		write func(*bus)
		want  [4]uint32
	}{
		{"when nothing is written, copy to the same place", func(*bus) {}, [4]uint32{3, 4}},
		{"when count is written, use it", func(b *bus) { b.write16(dma1+8, 1) }, [4]uint32{3, 2}},
		{"when dest is written, use it", func(b *bus) { b.write32(dma1+4, testDMADest+4) }, [4]uint32{1, 2, 3, 4}},
		{"when source is written, keep going", func(b *bus) { b.write32(dma1, testDMASource) }, [4]uint32{3, 4}},
		{"when control is written with enable on, keep going", func(b *bus) {
			b.write32(dma1, testDMASource)
			b.write16(dma1+10, control|dmaIRQ)
		}, [4]uint32{3, 4}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			for i := range uint32(8) {
				b.write16(testDMASource+i*2, i+1)
			}
			b.setDMA(1, testDMASource, testDMADest, 2, control)
			b.advance(cyclesPerLine)
			tt.write(b)
			b.advance(cyclesPerLine)
			var got [4]uint32
			for i := range got {
				got[i] = b.read16(testDMADest + uint32(i)*2)
			}
			if got != tt.want {
				t.Errorf("wrong data\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestDMAPreempt は、長い DMA の途中で HBlank になると、番号の小さい DMA が先に写し、そのあと残りを写すことを確かめる。
// DMA3 は 1, 2, 3, … を同じ場所に写し、DMA0 は HBlank でその場所を写すので、DMA0 の写し先に、そのときまでの回数が残る。
func TestDMAPreempt(t *testing.T) {
	t.Parallel()

	const length = 1000 // 1 回 4 サイクルなので、3 ラインを越える
	b := newTestBus()
	for i := range uint32(length) {
		b.write16(testDMASource+i*2, i+1)
	}
	b.write16(0x04000004, statHBlankIRQ)
	b.setDMA(0, testDMADest, testDMADest+4, 1, dmaEnable|dmaAtHBlank<<12)
	b.setDMA(3, testDMASource, testDMADest, length, dmaEnable|dmaFixed<<5)
	b.advance(hblankStart + 100)
	if got := b.read16(testDMADest + 4); got == 0 || got > hblankStart/4+1 {
		t.Errorf("wrong transfers before HBlank\nwant:1 to %d\ngot :%d", hblankStart/4+1, got)
	}
	if got, want := b.read16(0x04000202), uint32(intHBlank); got != want {
		t.Errorf("wrong IF while copying\nwant:%#x\ngot :%#x", want, got)
	}
	b.advance(length * 5)
	if got, want := b.read16(testDMADest), uint32(length); got != want {
		t.Errorf("wrong transfers after finish\nwant:%d\ngot :%d", want, got)
	}
	if !b.cpu.fetchN {
		t.Errorf("wrong next fetch\nwant:%s\ngot :%s", "N", "S")
	}
}

// TestDMALongRepeat は、写している途中に次の HBlank が来ても、回数を入れ直さないことを確かめる。
func TestDMALongRepeat(t *testing.T) {
	t.Parallel()

	const length = 500 // 1 回 4 サイクルなので、2 ラインにまたがる
	b := newTestBus()
	b.setDMA(1, testDMASource, testDMADest, length, dmaEnable|dmaRepeat|dmaIRQ|dmaAtHBlank<<12|dmaFixed<<5)
	b.advance(hblankStart + length*4 + 100)
	if got, want := b.read16(0x04000202), uint32(intDMA0<<1); got != want {
		t.Errorf("wrong IF\nwant:%#x\ngot :%#x", want, got)
	}
}

// TestDMAChannelMask は、番号ごとに使うアドレスと CNT_H のビットを確かめる。すべてのビットに 1 を書く。
func TestDMAChannelMask(t *testing.T) {
	t.Parallel()

	type result struct{ source, dest, control uint32 }
	tests := []struct {
		name    string
		channel uint32
		want    result
	}{
		{"when DMA0, 27 bits both", 0, result{0x07FFFFFF, 0x07FFFFFF, 0xF7E0}},
		{"when DMA1, 28 bits source", 1, result{0x0FFFFFFF, 0x07FFFFFF, 0xF7E0}},
		{"when DMA2, 28 bits source", 2, result{0x0FFFFFFF, 0x07FFFFFF, 0xF7E0}},
		{"when DMA3, 28 bits both and bit 11", 3, result{0x0FFFFFFF, 0x0FFFFFFF, 0xFFE0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			b.setDMA(tt.channel, 0xFFFFFFFF, 0xFFFFFFFF, 0xFFFF, 0xFFFF)
			c := b.dma.ch[tt.channel]
			got := result{c.src, c.dst, b.read16(testDMA0 + tt.channel*dmaRegisters + 10)}
			if got != tt.want {
				t.Errorf("wrong bits\nwant:%#x\ngot :%#x", tt.want, got)
			}
		})
	}
}

// TestDMAPriority は、番号の小さい DMA が先に写し、終わると割り込みを要求することを確かめる。
func TestDMAPriority(t *testing.T) {
	t.Parallel()

	b := newTestBus()
	b.write16(testDMASource, 1)
	b.write16(testDMASource+2, 2)
	b.setDMA(2, testDMASource, testDMADest, 1, dmaEnable|dmaIRQ)
	b.setDMA(0, testDMASource+2, testDMADest, 1, dmaEnable)
	b.advance(100)
	if got, want := b.read16(testDMADest), uint32(1); got != want {
		t.Errorf("wrong last writer\nwant:%d\ngot :%d", want, got)
	}
	if got, want := b.read16(0x04000202), uint32(1<<10); got != want {
		t.Errorf("wrong IF\nwant:%#x\ngot :%#x", want, got)
	}
}

// TestDMACount は、回数 0 が最大の回数になることを確かめる。
func TestDMACount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		channel int
		length  uint16
		want    uint32
	}{
		{"when DMA0 count is 0, $4000", 0, 0, 0x4000},
		{"when DMA3 count is 0, $10000", 3, 0, 0x10000},
		{"when DMA0 count is over 14 bits, use lower bits", 0, 0x4001, 1},
		{"when DMA3 count is 16 bits, use all", 3, 0x4001, 0x4001},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := dmaChannel{length: tt.length}
			if got := c.count(tt.channel); got != tt.want {
				t.Errorf("wrong count\nwant:%#x\ngot :%#x", tt.want, got)
			}
		})
	}
}
