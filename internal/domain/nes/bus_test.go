package nes

import (
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// fakePPU は読み書きされたレジスタを残す PPU。
type fakePPU struct {
	readValue byte
	reads     []uint16
	writes    map[uint16]byte
}

func (p *fakePPU) readRegister(addr uint16) byte {
	p.reads = append(p.reads, addr)
	return p.readValue
}

func (p *fakePPU) writeRegister(addr uint16, data byte) {
	if p.writes == nil {
		p.writes = map[uint16]byte{}
	}
	p.writes[addr] = data
}

// fakeAPU は読み書きされたレジスタを残す APU。
type fakeAPU struct {
	status      byte
	statusReads int
	writes      map[uint16]byte
	cycles      uint64
}

func (a *fakeAPU) readStatus() byte {
	a.statusReads++
	return a.status
}

func (a *fakeAPU) writeRegister(addr uint16, data byte) {
	if a.writes == nil {
		a.writes = map[uint16]byte{}
	}
	a.writes[addr] = data
}

func (a *fakeAPU) cpuCycles() uint64 { return a.cycles }

// newTestBus は 32KB の PRG-ROM・8KB の CHR-ROM のカートリッジをつないだバスを作る。
func newTestBus(t *testing.T, flags6 byte) (*bus, *fakePPU, *fakeAPU) {
	t.Helper()

	cart, err := newCartridge(buildROM(t, 2, 1, flags6, 0))
	if err != nil {
		t.Fatalf("failed to create cartridge: %v", err)
	}
	b := newBus(cart)
	p := &fakePPU{readValue: 0x5A}
	a := &fakeAPU{status: 0x40}
	b.ppu, b.apu = p, a
	return b, p, a
}

func TestBusRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		setup func(b *bus)
		addr  uint16
		want  byte
	}{
		{name: "when $0800 is read, mirror $0000", setup: func(b *bus) { b.ram[0x0000] = 0x11 }, addr: 0x0800, want: 0x11},
		{name: "when $1FFF is read, mirror $07FF", setup: func(b *bus) { b.ram[0x07FF] = 0x22 }, addr: 0x1FFF, want: 0x22},
		{name: "when $2002 is read, read from ppu", addr: 0x2002, want: 0x5A},
		{name: "when $3FFF is read, read from ppu", addr: 0x3FFF, want: 0x5A},
		{name: "when $4015 is read, read apu status", addr: 0x4015, want: 0x40},
		{name: "when $4000 is read, return the last written value", setup: func(b *bus) { b.io[0x00] = 0x33 }, addr: 0x4000, want: 0x33},
		{name: "when $4004 is read after power on, return FF like nes-go", addr: 0x4004, want: 0xFF},
		{name: "when $5000 is read, return 0", addr: 0x5000, want: 0x00},
		{name: "when $6000 is read, read prg-ram", setup: func(b *bus) { b.cart.prgRAM[0] = 0x44 }, addr: 0x6000, want: 0x44},
		{name: "when $8001 is read, read prg-rom", addr: 0x8001, want: 0x01},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, _, _ := newTestBus(t, 0)
			if tt.setup != nil {
				tt.setup(b)
			}
			if got := b.read(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
		})
	}
}

func TestBusPeek(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		addr            uint16
		want            byte
		wantPPUReads    int
		wantStatusReads int
	}{
		{name: "when ppu register is peeked, return 0 without reading ppu", addr: 0x2002, want: 0x00},
		{name: "when $4015 is peeked, return the last written value without reading apu", addr: 0x4015, want: 0xFF},
		{name: "when $4016 is peeked, return the next bit", addr: 0x4016, want: 0x01},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, p, a := newTestBus(t, 0)
			b.pads[0].load(machine.Buttons(machine.ButtonA))
			if got := b.peek(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
			if len(p.reads) != tt.wantPPUReads || a.statusReads != tt.wantStatusReads || b.pads[0].readCount != 0 {
				t.Errorf("wrong side effects\nwant:ppu=%d apu=%d pad=0\ngot :ppu=%d apu=%d pad=%d", tt.wantPPUReads, tt.wantStatusReads, len(p.reads), a.statusReads, b.pads[0].readCount)
			}
		})
	}
}

func TestBusWrite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		addr      uint16
		check     func(b *bus, p *fakePPU, a *fakeAPU) (got, want byte)
		wantStall int
	}{
		{
			name:  "when $1800 is written, write ram $0000",
			addr:  0x1800,
			check: func(b *bus, _ *fakePPU, _ *fakeAPU) (byte, byte) { return b.ram[0], 0xAB },
		},
		{
			name:  "when $2006 is written, write to ppu",
			addr:  0x2006,
			check: func(_ *bus, p *fakePPU, _ *fakeAPU) (byte, byte) { return p.writes[0x2006], 0xAB },
		},
		{
			name:      "when $4014 is written on a put cycle, write to ppu and stall 513 cycles",
			addr:      0x4014,
			check:     func(_ *bus, p *fakePPU, _ *fakeAPU) (byte, byte) { return p.writes[0x4014], 0xAB },
			wantStall: 513,
		},
		{
			name:  "when $4000 is written, write to apu and keep the value",
			addr:  0x4000,
			check: func(b *bus, _ *fakePPU, a *fakeAPU) (byte, byte) { return a.writes[0x4000] & b.io[0x00], 0xAB },
		},
		{
			name:  "when $4018 is written, keep the value without apu",
			addr:  0x4018,
			check: func(b *bus, _ *fakePPU, a *fakeAPU) (byte, byte) { return b.io[0x18] | byte(len(a.writes)), 0xAB },
		},
		{
			name:  "when $5000 is written, ignore it",
			addr:  0x5000,
			check: func(b *bus, _ *fakePPU, _ *fakeAPU) (byte, byte) { return b.read(0x5000), 0x00 },
		},
		{
			name:  "when $7000 is written, write prg-ram",
			addr:  0x7000,
			check: func(b *bus, _ *fakePPU, _ *fakeAPU) (byte, byte) { return b.cart.prgRAM[0x1000], 0xAB },
		},
		{
			name:  "when $8000 is written, prg-rom does not change",
			addr:  0x8000,
			check: func(b *bus, _ *fakePPU, _ *fakeAPU) (byte, byte) { return b.read(0x8000), 0x00 },
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, p, a := newTestBus(t, 0)
			a.cycles = 1 // 1 + 4 は奇数なので put サイクル
			b.write(tt.addr, 0xAB)
			if got, want := tt.check(b, p, a); got != want {
				t.Errorf("wrong value\nwant:%#02x\ngot :%#02x", want, got)
			}
			if got := b.takeStallCycles(); got != tt.wantStall {
				t.Errorf("wrong stall cycles\nwant:%d\ngot :%d", tt.wantStall, got)
			}
		})
	}
}

func TestBusOAMDMACycles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		apuCycles uint64
		want      int
	}{
		{name: "when the cycle after the write is a get cycle, stall 514", apuCycles: 2, want: 514},
		{name: "when the cycle after the write is a put cycle, stall 513", apuCycles: 3, want: 513},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, _, a := newTestBus(t, 0)
			a.cycles = tt.apuCycles
			b.write(0x4014, 0x02)
			b.addStallCycles(1)
			if got := b.takeStallCycles(); got != tt.want+1 {
				t.Errorf("wrong stall cycles\nwant:%d\ngot :%d", tt.want+1, got)
			}
			if got := b.takeStallCycles(); got != 0 {
				t.Errorf("wrong stall cycles after take\nwant:0\ngot :%d", got)
			}
		})
	}
}

func TestBusPPUSpace(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		flags6    byte
		writeAddr uint16
		data      byte
		readAddr  uint16
		want      byte
	}{
		{name: "when chr-rom is written, it does not change", writeAddr: 0x0000, data: 0x01, readAddr: 0x0000, want: 0xC0},
		{name: "when vertical, $2000 and $2800 share a table", flags6: 0x01, writeAddr: 0x2000, data: 0x12, readAddr: 0x2800, want: 0x12},
		{name: "when horizontal, $2000 and $2400 share a table", flags6: 0x00, writeAddr: 0x2000, data: 0x13, readAddr: 0x2400, want: 0x13},
		{name: "when horizontal, $2000 and $2800 are different", flags6: 0x00, writeAddr: 0x2000, data: 0x14, readAddr: 0x2800, want: 0x00},
		{name: "when $3000 is written, $2000 changes", flags6: 0x01, writeAddr: 0x3000, data: 0x15, readAddr: 0x2000, want: 0x15},
		{name: "when $3F10 is written, $3F00 changes", writeAddr: 0x3F10, data: 0x16, readAddr: 0x3F00, want: 0x16},
		{name: "when $3F11 is written, $3F01 does not change", writeAddr: 0x3F11, data: 0x17, readAddr: 0x3F01, want: 0x00},
		{name: "when $3F25 is written, $3F05 changes", writeAddr: 0x3F25, data: 0x18, readAddr: 0x3F05, want: 0x18},
		{name: "when palette is written, keep only 6 bits", writeAddr: 0x3F01, data: 0xFF, readAddr: 0x3F01, want: 0x3F},
		{name: "when address is over $3FFF, wrap to 14 bits", flags6: 0x01, writeAddr: 0x6000, data: 0x19, readAddr: 0x2000, want: 0x19},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, _, _ := newTestBus(t, tt.flags6)
			b.writePPU(tt.writeAddr, tt.data)
			if got := b.readPPU(tt.readAddr); got != tt.want {
				t.Errorf("wrong value\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
		})
	}
}
