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
		{name: "when writing end of I/O not made yet, ignore it and read open bus", writeAddr: 0xFF7F, readAddr: 0xFF7F, want: openBus},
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
