package gb

import "testing"

func TestBus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		writeAddr uint16
		readAddr  uint16
		want      byte
	}{
		{name: "when writing VRAM, read it back", writeAddr: 0x8000, readAddr: 0x8000, want: 0x5A},
		{name: "when writing end of VRAM, read it back", writeAddr: 0x9FFF, readAddr: 0x9FFF, want: 0x5A},
		{name: "when writing WRAM, read it back", writeAddr: 0xC000, readAddr: 0xC000, want: 0x5A},
		{name: "when writing WRAM, read it from echo RAM", writeAddr: 0xC123, readAddr: 0xE123, want: 0x5A},
		{name: "when writing echo RAM, read it from WRAM", writeAddr: 0xFDFF, readAddr: 0xDDFF, want: 0x5A},
		{name: "when writing end of WRAM, echo RAM does not reach it", writeAddr: 0xDFFF, readAddr: 0xFDFF, want: 0x00},
		{name: "when writing OAM, read it back", writeAddr: 0xFE9F, readAddr: 0xFE9F, want: 0x5A},
		{name: "when writing unusable area, ignore it and read $00", writeAddr: 0xFEA0, readAddr: 0xFEA0, want: 0x00},
		{name: "when writing I/O not made yet, ignore it and read open bus", writeAddr: 0xFF40, readAddr: 0xFF40, want: openBus},
		{name: "when writing HRAM, read it back", writeAddr: 0xFF80, readAddr: 0xFF80, want: 0x5A},
		{name: "when writing end of HRAM, read it back", writeAddr: 0xFFFE, readAddr: 0xFFFE, want: 0x5A},
		{name: "when writing IE, read it back", writeAddr: 0xFFFF, readAddr: 0xFFFF, want: 0x5A},
		{name: "when writing ROM area, keep ROM", writeAddr: 0x0150, readAddr: 0x0150, want: 0x00},
		{name: "when writing external RAM without RAM, read open bus", writeAddr: 0xA000, readAddr: 0xA000, want: openBus},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(newROMOnly(buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x00)))
			b.write(tt.writeAddr, 0x5A)
			if got := b.read(tt.readAddr); got != tt.want {
				t.Errorf("wrong value; write: %#04x, read: %#04x\nwant:%#02x\ngot :%#02x", tt.writeAddr, tt.readAddr, tt.want, got)
			}
		})
	}
}
