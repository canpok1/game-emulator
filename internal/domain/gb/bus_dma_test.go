package gb

import "testing"

// TestDMA は、OAM DMA が OAM へ写すことと、転送中に CPU（gb.read・gb.write）が使えるアドレスを確かめる。
// M サイクルは $FF46 に書いた M サイクルを 0 として数える（docs/spec/gb/memory-map.md の「OAM DMA」）。
func TestDMA(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// cycle は、CPU が addr を読み書きする M サイクル
		cycle int
		addr  uint16
		// write が true なら addr に $99 を書き、そのあと転送を終わらせてから addr を読む。false なら cycle で addr を読む
		write bool
		want  byte
	}{
		{name: "when CPU reads WRAM at M cycle 1, it is not blocked yet", cycle: 1, addr: 0xC000, want: 0x01},
		{name: "when CPU reads WRAM at M cycle 2, it reads open bus", cycle: 2, addr: 0xC000, want: openBus},
		{name: "when CPU reads ROM during transfer, it reads open bus", cycle: 50, addr: 0x0000, want: openBus},
		{name: "when CPU reads OAM during transfer, it reads open bus", cycle: 50, addr: 0xFE00, want: openBus},
		{name: "when CPU reads WRAM at last M cycle 161, it reads open bus", cycle: 161, addr: 0xC000, want: openBus},
		{name: "when CPU reads WRAM at M cycle 162, transfer has ended", cycle: 162, addr: 0xC000, want: 0x01},
		{name: "when CPU reads HRAM during transfer, it reads value", cycle: 50, addr: 0xFF80, want: 0x77},
		{name: "when transfer is from WRAM, CPU can read VRAM on other bus", cycle: 50, addr: 0x8000, want: 0x00},
		{name: "when CPU reads DMA register during transfer, it reads written value", cycle: 50, addr: dmaAddr, want: 0xC0},
		{name: "when CPU writes WRAM during transfer, write is ignored", cycle: 50, addr: 0xC100, write: true, want: 0x01},
		{name: "when CPU writes HRAM during transfer, write takes effect", cycle: 50, addr: 0xFF81, write: true, want: 0x99},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newDMATestGB()
			g.write(dmaAddr, 0xC0)
			for range tt.cycle - 1 {
				g.idle()
			}
			if tt.write {
				g.write(tt.addr, 0x99)
				for range 200 {
					g.idle()
				}
			}
			if got := g.read(tt.addr); got != tt.want {
				t.Errorf("wrong value; addr: %#04x\nwant:%#02x\ngot :%#02x", tt.addr, tt.want, got)
			}
		})
	}
}

// TestDMACopy は、転送が終わると元の 160 バイトが OAM に入っていることを確かめる。
func TestDMACopy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		source byte // $FF46 に書く値（0 なら $C0）
		// restartAt が 1 以上なら、その M サイクルに $FF46 に $C1 を書き直す
		restartAt int
		wantSrc   uint16
	}{
		{name: "when transfer from $C000 ends, OAM has $C000-$C09F", wantSrc: 0xC000},
		{name: "when DMA register is rewritten during transfer, transfer restarts from new source", restartAt: 50, wantSrc: 0xC100},
		{name: "when source is $E0, transfer is from $C000 in WRAM", source: 0xE0, wantSrc: 0xC000},
		{name: "when source is $E1, transfer is from $C100 in WRAM", source: 0xE1, wantSrc: 0xC100},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newDMATestGB()
			source := tt.source
			if source == 0 {
				source = 0xC0
			}
			g.write(dmaAddr, source)
			for i := 1; i < 400; i++ {
				if i == tt.restartAt {
					g.write(dmaAddr, 0xC1)
					continue
				}
				g.idle()
			}
			for i := range dmaLength {
				want := g.bus.read(tt.wantSrc + uint16(i))
				if got := g.bus.ppu.oam[i]; got != want {
					t.Fatalf("wrong OAM; index: %d\nwant:%#02x\ngot :%#02x", i, want, got)
				}
			}
		})
	}
}

// newDMATestGB は、WRAM の $C000〜$C1FF に 1, 2, 3, … を、HRAM の先頭に $77 を入れた GB を作る。
func newDMATestGB() *gb {
	g := newGB(&fakeCartridge{}, 0, modelDMG, 0)
	// PPU に VRAM・OAM を塞がれないように LCD を切る（DMA で塞がれるかだけを見る）
	g.bus.ppu.writeLCDC(0)
	for i := range 0x200 {
		g.bus.wram[i] = byte(i + 1)
	}
	g.bus.hram[0] = 0x77
	return g
}
