package gba

import (
	"reflect"
	"testing"
)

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
		control uint32
		want    int64
	}{
		{"when EWRAM to IWRAM 16bit, 3 + 1 each and 2I", testDMASource, 0, 4*(3+1) + 2},
		{"when EWRAM to IWRAM 32bit, 6 + 1 each and 2I", testDMASource, dmaWord, 4*(6+1) + 2},
		{"when ROM to IWRAM 16bit, 1N + 3S and 2I", testROM, 0, (5 + 3*3) + 4 + 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			b.setDMA(3, tt.source, testDMADest, 4, dmaEnable|tt.control)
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

// TestDMAReloadDest は、写し先を戻す設定（3）で繰り返すと、毎回同じ場所に写すことを確かめる。
func TestDMAReloadDest(t *testing.T) {
	t.Parallel()

	b := newTestBus()
	for i := range uint32(8) {
		b.write16(testDMASource+i*2, i+1)
	}
	b.setDMA(1, testDMASource, testDMADest, 2, dmaEnable|dmaRepeat|dmaAtHBlank<<12|dmaReload<<5)
	b.advance(2 * cyclesPerLine)
	got := []uint32{b.read16(testDMADest), b.read16(testDMADest + 2), b.read16(testDMADest + 4)}
	if want := []uint32{3, 4, 0}; !reflect.DeepEqual(got, want) {
		t.Errorf("wrong data\nwant:%v\ngot :%v", want, got)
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
