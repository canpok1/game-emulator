package gb

import "testing"

// fakeCartridge は読み書きを覚えるカートリッジ。バスがカートリッジへ振り分けるかを確かめる。
type fakeCartridge struct {
	mem [0x10000]byte // 書かれた値。読むとそのまま返す
}

func (c *fakeCartridge) read(addr uint16) byte { return c.mem[addr] }

func (c *fakeCartridge) write(addr uint16, data byte) { c.mem[addr] = data }

func TestBus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		writeAddr uint16
		readAddr  uint16
		want      byte // writeAddr に $5A を書いたあと readAddr を読んだ値
		wantCart  bool // 書き込みがカートリッジに届く
	}{
		{name: "when writing start of ROM area, pass it to cartridge", writeAddr: 0x0000, readAddr: 0x0000, want: 0x5A, wantCart: true},
		{name: "when writing end of ROM area, pass it to cartridge", writeAddr: 0x7FFF, readAddr: 0x7FFF, want: 0x5A, wantCart: true},
		{name: "when writing start of VRAM, read it back", writeAddr: 0x8000, readAddr: 0x8000, want: 0x5A},
		{name: "when writing end of VRAM, read it back", writeAddr: 0x9FFF, readAddr: 0x9FFF, want: 0x5A},
		{name: "when writing start of external RAM, pass it to cartridge", writeAddr: 0xA000, readAddr: 0xA000, want: 0x5A, wantCart: true},
		{name: "when writing end of external RAM, pass it to cartridge", writeAddr: 0xBFFF, readAddr: 0xBFFF, want: 0x5A, wantCart: true},
		{name: "when writing start of WRAM, read it back", writeAddr: 0xC000, readAddr: 0xC000, want: 0x5A},
		{name: "when writing end of WRAM, read it back", writeAddr: 0xDFFF, readAddr: 0xDFFF, want: 0x5A},
		{name: "when writing start of WRAM, read it from start of echo RAM", writeAddr: 0xC000, readAddr: 0xE000, want: 0x5A},
		{name: "when writing end of echo RAM, read it from WRAM", writeAddr: 0xFDFF, readAddr: 0xDDFF, want: 0x5A},
		{name: "when writing $DFFF beyond echo RAM range, $FDFF does not show it", writeAddr: 0xDFFF, readAddr: 0xFDFF, want: 0x00},
		{name: "when writing start of OAM, read it back", writeAddr: 0xFE00, readAddr: 0xFE00, want: 0x5A},
		{name: "when writing end of OAM, read it back", writeAddr: 0xFE9F, readAddr: 0xFE9F, want: 0x5A},
		{name: "when writing start of unusable area, ignore it and read $00", writeAddr: 0xFEA0, readAddr: 0xFEA0, want: 0x00},
		{name: "when writing end of unusable area, ignore it and read $00", writeAddr: 0xFEFF, readAddr: 0xFEFF, want: 0x00},
		{name: "when writing start of I/O not made yet, ignore it and read open bus", writeAddr: 0xFF00, readAddr: 0xFF00, want: openBus},
		{name: "when writing I/O between timer and IF not made yet, ignore it and read open bus", writeAddr: 0xFF08, readAddr: 0xFF08, want: openBus},
		{name: "when writing end of I/O not made yet, ignore it and read open bus", writeAddr: 0xFF7F, readAddr: 0xFF7F, want: openBus},
		{name: "when writing DIV, system counter becomes 0", writeAddr: 0xFF04, readAddr: 0xFF04, want: 0x00},
		{name: "when writing TIMA, read it back", writeAddr: 0xFF05, readAddr: 0xFF05, want: 0x5A},
		{name: "when writing TMA, read it back", writeAddr: 0xFF06, readAddr: 0xFF06, want: 0x5A},
		{name: "when writing TAC, read it back with unused bits 1", writeAddr: 0xFF07, readAddr: 0xFF07, want: 0xFA},
		{name: "when writing IF, read it back with unused bits 1", writeAddr: 0xFF0F, readAddr: 0xFF0F, want: 0xFA},
		{name: "when writing DMA register, read it back", writeAddr: 0xFF46, readAddr: 0xFF46, want: 0x5A},
		{name: "when writing start of HRAM, read it back", writeAddr: 0xFF80, readAddr: 0xFF80, want: 0x5A},
		{name: "when writing end of HRAM, read it back", writeAddr: 0xFFFE, readAddr: 0xFFFE, want: 0x5A},
		{name: "when writing IE, read it back", writeAddr: 0xFFFF, readAddr: 0xFFFF, want: 0x5A},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cart := &fakeCartridge{}
			b := newBus(cart)
			b.write(tt.writeAddr, 0x5A)
			if got := b.read(tt.readAddr); got != tt.want {
				t.Errorf("wrong value; write: %#04x, read: %#04x\nwant:%#02x\ngot :%#02x", tt.writeAddr, tt.readAddr, tt.want, got)
			}
			if got := cart.mem[tt.writeAddr] == 0x5A; got != tt.wantCart {
				t.Errorf("wrong cartridge write; addr: %#04x\nwant:%v\ngot :%v", tt.writeAddr, tt.wantCart, got)
			}
		})
	}
}

// TestBusPowerOnIO は、電源投入時の I/O レジスタのうち作ってあるものの値を確かめる。
func TestBusPowerOnIO(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		addr uint16
		want byte
	}{
		{name: "when power is on, DIV is $AB", addr: divAddr, want: 0xAB},
		{name: "when power is on, TIMA is $00", addr: timaAddr, want: 0x00},
		{name: "when power is on, TMA is $00", addr: tmaAddr, want: 0x00},
		{name: "when power is on, TAC is $F8", addr: tacAddr, want: 0xF8},
		{name: "when power is on, IF is $E1", addr: ifAddr, want: 0xE1},
		{name: "when power is on, DMA is $FF", addr: dmaAddr, want: 0xFF},
		{name: "when power is on, IE is $00", addr: ieAddr, want: 0x00},
	}
	b := newBus(&fakeCartridge{})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := b.read(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
		})
	}
}
