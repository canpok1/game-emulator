package gb

import "testing"

// TestDMA は、OAM DMA が 160 M サイクルで OAM へ写すことと、転送中に CPU が使えるアドレスを確かめる。
func TestDMA(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// ticks は $FF46 に $C0 を書いたあとに進める M サイクル数
		ticks int
		// readAddr を CPU が読んだ値が wantRead
		readAddr   uint16
		wantRead   byte
		wantActive bool
		// wantCopied は OAM の先頭から写し終えたバイト数
		wantCopied int
	}{
		{name: "when 1 M cycle passes after write, transfer starts and WRAM reads open bus", ticks: 1, readAddr: 0xC000, wantRead: openBus, wantActive: true, wantCopied: 0},
		{name: "when transfer is running, HRAM can be read", ticks: 10, readAddr: 0xFF80, wantRead: 0x77, wantActive: true, wantCopied: 9},
		{name: "when transfer is running, I/O registers can be read", ticks: 10, readAddr: dmaAddr, wantRead: 0xC0, wantActive: true, wantCopied: 9},
		{name: "when transfer is running, OAM reads open bus", ticks: 10, readAddr: 0xFE00, wantRead: openBus, wantActive: true, wantCopied: 9},
		{name: "when 160 bytes are copied, transfer ends and WRAM can be read", ticks: 161, readAddr: 0xC000, wantRead: 0x01, wantActive: false, wantCopied: dmaLength},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newGB(&fakeCartridge{}, 0, 0)
			for i := range dmaLength {
				g.bus.wram[i] = byte(i + 1)
			}
			g.bus.hram[0] = 0x77
			g.bus.write(dmaAddr, 0xC0)
			for range tt.ticks {
				g.tick()
			}
			if g.bus.dma.active != tt.wantActive {
				t.Errorf("wrong transfer state\nwant:%v\ngot :%v", tt.wantActive, g.bus.dma.active)
			}
			for i := range dmaLength {
				want := byte(0)
				if i < tt.wantCopied {
					want = byte(i + 1)
				}
				if g.bus.oam[i] != want {
					t.Fatalf("wrong OAM; index: %d\nwant:%#02x\ngot :%#02x", i, want, g.bus.oam[i])
				}
			}
			// CPU の読み出しは 1 M サイクル進めてから読むので、その前の状態を見るために g.dmaBlocks と g.bus.read で確かめる
			got := byte(openBus)
			if !g.dmaBlocks(tt.readAddr) {
				got = g.bus.read(tt.readAddr)
			}
			if got != tt.wantRead {
				t.Errorf("wrong CPU read; addr: %#04x\nwant:%#02x\ngot :%#02x", tt.readAddr, tt.wantRead, got)
			}
		})
	}
}
