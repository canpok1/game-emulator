package nes

import (
	"reflect"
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

func (a *fakeAPU) peekStatus() byte { return a.status }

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
		{name: "when $4015 is read, take bit 5 from open bus", setup: func(b *bus) { b.openBus = 0xFF }, addr: 0x4015, want: 0x60},
		{name: "when $4000 is read, return open bus instead of the last written value", setup: func(b *bus) { b.io[0x00] = 0x33; b.openBus = 0x40 }, addr: 0x4000, want: 0x40},
		{name: "when $4014 is read, return open bus", setup: func(b *bus) { b.openBus = 0x40 }, addr: 0x4014, want: 0x40},
		{name: "when $4018 is read, return open bus", setup: func(b *bus) { b.openBus = 0x40 }, addr: 0x4018, want: 0x40},
		{name: "when $5000 is read, return open bus", setup: func(b *bus) { b.openBus = 0x50 }, addr: 0x5000, want: 0x50},
		{name: "when $4016 is read, take bits 7-5 from open bus", setup: func(b *bus) { b.openBus = 0x5F; b.pads[0].load(machine.Buttons(machine.ButtonA)) }, addr: 0x4016, want: 0x41},
		{name: "when $4017 is read, take bits 7-5 from open bus", setup: func(b *bus) { b.openBus = 0xE0 }, addr: 0x4017, want: 0xE0},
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
		name    string
		openBus byte
		addr    uint16
		want    []byte // 3回 peek した値
	}{
		{name: "when ppu register is peeked, return 0 without reading ppu", addr: 0x2002, want: []byte{0, 0, 0}},
		{name: "when $4015 is peeked, return the status without reading apu", addr: 0x4015, want: []byte{0x40, 0x40, 0x40}},
		{name: "when $4016 is peeked, keep returning the next bit", addr: 0x4016, want: []byte{1, 1, 1}},
		{name: "when $4017 is peeked, keep returning the next bit", addr: 0x4017, want: []byte{0, 0, 0}},
		{name: "when $4015 is peeked, take bit 5 from open bus", openBus: 0xFF, addr: 0x4015, want: []byte{0x60, 0x60, 0x60}},
		{name: "when $4016 is peeked, take bits 7-5 from open bus", openBus: 0xFF, addr: 0x4016, want: []byte{0xE1, 0xE1, 0xE1}},
		{name: "when $5000 is peeked, return open bus", openBus: 0x50, addr: 0x5000, want: []byte{0x50, 0x50, 0x50}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, p, a := newTestBus(t, 0)
			b.pads[0].load(machine.Buttons(machine.ButtonA))
			b.pads[1].load(machine.Buttons(machine.ButtonB))
			b.openBus = tt.openBus
			got := []byte{b.peek(tt.addr), b.peek(tt.addr), b.peek(tt.addr)}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong values\nwant:%#v\ngot :%#v", tt.want, got)
			}
			if len(p.reads) != 0 || a.statusReads != 0 || b.pads[0].readCount != 0 || b.pads[1].readCount != 0 {
				t.Errorf("wrong side effects\nwant:none\ngot :ppu=%d apu=%d pad1=%d pad2=%d", len(p.reads), a.statusReads, b.pads[0].readCount, b.pads[1].readCount)
			}
		})
	}
}

func TestBusOpenBus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		act  func(b *bus)
		want byte // act のあとに $5000（何もつながっていない）を読んだ値
	}{
		{name: "when RAM is read, leave the value on the bus", act: func(b *bus) { b.ram[0x10] = 0x12; b.read(0x0010) }, want: 0x12},
		{name: "when PRG-ROM is read, leave the value on the bus", act: func(b *bus) { b.read(0x8001) }, want: 0x01},
		{name: "when a value is written, leave it on the bus", act: func(b *bus) { b.write(0x0000, 0x34) }, want: 0x34},
		{name: "when $4015 is read, keep the bus unchanged", act: func(b *bus) { b.write(0x0000, 0x56); b.read(0x4015) }, want: 0x56},
		{name: "when $4016 is read, leave the read value on the bus", act: func(b *bus) {
			b.pads[0].load(machine.Buttons(machine.ButtonA))
			b.write(0x0000, 0xFF)
			b.read(0x4016)
		}, want: 0xE1},
		{name: "when an address is peeked, keep the bus unchanged", act: func(b *bus) { b.write(0x0000, 0x56); b.peek(0x8001); b.peek(0x4016) }, want: 0x56},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, _, _ := newTestBus(t, 0)
			tt.act(b)
			if got := b.read(0x5000); got != tt.want {
				t.Errorf("wrong open bus\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
		})
	}
}

func TestBusDummyWrite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		addr      uint16
		wantPPU   map[uint16]byte
		wantRAM0  byte
		wantStall int
	}{
		{name: "when $4014 is dummy-written, do not start OAMDMA", addr: 0x4014, wantPPU: nil, wantStall: 0},
		{name: "when RAM is dummy-written, write it", addr: 0x0000, wantRAM0: 0xAB},
		{name: "when $2007 is dummy-written, write to ppu", addr: 0x2007, wantPPU: map[uint16]byte{0x2007: 0xAB}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, p, _ := newTestBus(t, 0)
			b.dummyWrite(tt.addr, 0xAB)
			if !reflect.DeepEqual(p.writes, tt.wantPPU) {
				t.Errorf("wrong ppu writes\nwant:%#v\ngot :%#v", tt.wantPPU, p.writes)
			}
			if b.ram[0] != tt.wantRAM0 {
				t.Errorf("wrong ram $0000\nwant:%#02x\ngot :%#02x", tt.wantRAM0, b.ram[0])
			}
			if got := b.takeStallCycles(); got != tt.wantStall {
				t.Errorf("wrong stall cycles\nwant:%d\ngot :%d", tt.wantStall, got)
			}
			if got := b.read(0x5000); got != 0xAB {
				t.Errorf("wrong open bus\nwant:%#02x\ngot :%#02x", 0xAB, got)
			}
		})
	}
}

func TestBusWrite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		addr          uint16
		wantRAM0      byte
		wantPPU       map[uint16]byte
		wantAPU       map[uint16]byte
		wantIO        map[uint16]byte // $4000 からのオフセットではなくアドレスで書く
		wantPRGRAM0   byte            // $7000（prgRAM[0x1000]）
		wantStall     int
		wantReadAfter map[uint16]byte
	}{
		{name: "when $1800 is written, write ram $0000", addr: 0x1800, wantRAM0: 0xAB},
		{name: "when $2006 is written, write to ppu", addr: 0x2006, wantPPU: map[uint16]byte{0x2006: 0xAB}},
		{name: "when $4014 is written on a put cycle, write to ppu and stall 513 cycles", addr: 0x4014, wantPPU: map[uint16]byte{0x4014: 0xAB}, wantStall: 513, wantIO: map[uint16]byte{0x4014: 0x00}},
		{name: "when $4000 is written, write to apu and keep the value", addr: 0x4000, wantAPU: map[uint16]byte{0x4000: 0xAB}, wantIO: map[uint16]byte{0x4000: 0xAB}},
		{name: "when $4013 is written, write to apu", addr: 0x4013, wantAPU: map[uint16]byte{0x4013: 0xAB}, wantIO: map[uint16]byte{0x4013: 0xAB}},
		{name: "when $4015 is written, write to apu", addr: 0x4015, wantAPU: map[uint16]byte{0x4015: 0xAB}, wantIO: map[uint16]byte{0x4015: 0xAB}},
		{name: "when $4016 is written, keep the value without apu", addr: 0x4016, wantIO: map[uint16]byte{0x4016: 0xAB}},
		{name: "when $4017 is written, write to apu", addr: 0x4017, wantAPU: map[uint16]byte{0x4017: 0xAB}, wantIO: map[uint16]byte{0x4017: 0xAB}},
		{name: "when $4018 is written, keep the value without apu", addr: 0x4018, wantIO: map[uint16]byte{0x4018: 0xAB}},
		{name: "when $4019 is written, keep the value without apu", addr: 0x4019, wantIO: map[uint16]byte{0x4019: 0xAB}},
		{name: "when $5000 is written, change nothing", addr: 0x5000},
		{name: "when $7000 is written, write prg-ram", addr: 0x7000, wantPRGRAM0: 0xAB},
		{name: "when $8000 is written, prg-rom does not change", addr: 0x8000, wantReadAfter: map[uint16]byte{0x8000: 0x00}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, p, a := newTestBus(t, 0)
			a.cycles = 1 // 1 + 4 は奇数なので put サイクル
			before := b.io
			b.write(tt.addr, 0xAB)

			if b.ram[0] != tt.wantRAM0 {
				t.Errorf("wrong ram $0000\nwant:%#02x\ngot :%#02x", tt.wantRAM0, b.ram[0])
			}
			if !reflect.DeepEqual(p.writes, tt.wantPPU) {
				t.Errorf("wrong ppu writes\nwant:%#v\ngot :%#v", tt.wantPPU, p.writes)
			}
			if !reflect.DeepEqual(a.writes, tt.wantAPU) {
				t.Errorf("wrong apu writes\nwant:%#v\ngot :%#v", tt.wantAPU, a.writes)
			}
			wantIO := before
			for addr, v := range tt.wantIO {
				wantIO[addr-0x4000] = v
			}
			if b.io != wantIO {
				t.Errorf("wrong io\nwant:%#v\ngot :%#v", wantIO, b.io)
			}
			if b.cart.prgRAM[0x1000] != tt.wantPRGRAM0 {
				t.Errorf("wrong prg-ram $7000\nwant:%#02x\ngot :%#02x", tt.wantPRGRAM0, b.cart.prgRAM[0x1000])
			}
			for addr, v := range tt.wantReadAfter {
				if got := b.read(addr); got != v {
					t.Errorf("wrong value at %#04x\nwant:%#02x\ngot :%#02x", addr, v, got)
				}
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
			if got := b.takeStallCycles(); got != tt.want {
				t.Errorf("wrong stall cycles\nwant:%d\ngot :%d", tt.want, got)
			}
			if got := b.takeStallCycles(); got != 0 {
				t.Errorf("wrong stall cycles after take\nwant:0\ngot :%d", got)
			}
		})
	}
}

func TestBusAddStallCycles(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		adds []int
		dma  bool
		want int
	}{
		{name: "when dmc dma stalls, return the added cycles", adds: []int{4}, want: 4},
		{name: "when dmc dma stalls twice, sum them", adds: []int{4, 3}, want: 7},
		{name: "when dmc dma and oam dma both stall, sum them", adds: []int{4}, dma: true, want: 517},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, _, a := newTestBus(t, 0)
			a.cycles = 3
			if tt.dma {
				b.write(0x4014, 0x02)
			}
			for _, c := range tt.adds {
				b.addStallCycles(c)
			}
			if got := b.takeStallCycles(); got != tt.want {
				t.Errorf("wrong stall cycles\nwant:%d\ngot :%d", tt.want, got)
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

func TestBusTick(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		access    func(b *bus)
		wantTicks int
	}{
		{name: "when read, tick once", access: func(b *bus) { b.read(0x0000) }, wantTicks: 1},
		{name: "when write, tick once", access: func(b *bus) { b.write(0x0000, 0x01) }, wantTicks: 1},
		{name: "when dummy write to $4014, tick once", access: func(b *bus) { b.dummyWrite(0x4014, 0x02) }, wantTicks: 1},
		{name: "when idle, tick once", access: func(b *bus) { b.idle() }, wantTicks: 1},
		{name: "when read for DMA, do not tick", access: func(b *bus) { b.readDMA(0x0000) }, wantTicks: 0},
		{name: "when peek, do not tick", access: func(b *bus) { b.peek(0x0000) }, wantTicks: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, _, _ := newTestBus(t, 0)
			ticks := 0
			b.clock = func() { ticks++ }
			tt.access(b)
			if ticks != tt.wantTicks {
				t.Errorf("wrong ticks\nwant:%d\ngot :%d", tt.wantTicks, ticks)
			}
		})
	}
}

func TestBusWithoutClock(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		want byte
	}{
		{name: "when clock is not connected, read and write still work", want: 0x5A},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, _, _ := newTestBus(t, 0)
			b.write(0x0000, tt.want)
			if got := b.read(0x0000); got != tt.want {
				t.Errorf("wrong value\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
		})
	}
}
