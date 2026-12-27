package nes

import (
	"reflect"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// fakePPU は読み書きされたレジスタを残す PPU。
type fakePPU struct {
	readValue   byte
	reads       []uint16
	writes      map[uint16]byte // アドレスごとの最後に書いた値
	writeCounts map[uint16]int  // アドレスごとの書いた回数
	// lateSpriteFlags は読み出しサイクルの終わりに返すスプライトのフラグ、latches は latchSpriteFlags を呼んだ回数
	lateSpriteFlags byte
	latches         int
	// lateOAMData は読み出しサイクルの終わりに返す OAMDATA の値、oamLatches は latchOAMData を呼んだ回数
	lateOAMData byte
	oamLatches  int
	onCatchUp   func() // catchUp で呼ぶ（nil なら何もしない）
	oamData     []byte // $2004 に書いた値をすべて順に（OAMDMA の 256 回の書き込みを確かめる。writes は最後の値だけ）
}

func (p *fakePPU) readRegister(addr uint16) byte {
	p.reads = append(p.reads, addr)
	return p.readValue
}

// latchSpriteFlags は lateSpriteFlags をスプライトのフラグ（bit 6・5）に入れる。
func (p *fakePPU) latchSpriteFlags(data byte) byte {
	p.latches++
	return data&^0x60 | p.lateSpriteFlags
}

// catchUp は onCatchUp を呼ぶ。
func (p *fakePPU) catchUp() {
	if p.onCatchUp != nil {
		p.onCatchUp()
	}
}

// latchOAMData は lateOAMData を返す。
func (p *fakePPU) latchOAMData(byte) byte {
	p.oamLatches++
	return p.lateOAMData
}

func (p *fakePPU) writeRegister(addr uint16, data byte) {
	if p.writes == nil {
		p.writes = map[uint16]byte{}
		p.writeCounts = map[uint16]int{}
	}
	p.writes[addr] = data
	p.writeCounts[addr]++
	if addr == 0x2004 {
		p.oamData = append(p.oamData, data)
	}
}

// fakeAPU は読み書きされたレジスタを残す APU。
type fakeAPU struct {
	status      byte
	statusReads int
	writes      map[uint16]byte
	cycles      uint64

	dmcWanted bool   // DMC がサンプルを待っている
	dmcAddr   uint16 // DMC が読むアドレス
	dmcFilled []byte // DMA で渡されたサンプル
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

func (a *fakeAPU) dmcRequest() (uint16, bool) { return a.dmcAddr, a.dmcWanted }

func (a *fakeAPU) dmcFill(data byte) {
	a.dmcFilled = append(a.dmcFilled, data)
	a.dmcWanted = false
}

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
		// スプライトのフラグ（bit 6・5）は読み出しサイクルの終わりの値に置き換わる
		{name: "when $2002 is read, read from ppu and take sprite flags at end of the cycle", setup: func(b *bus) { b.ppu.(*fakePPU).lateSpriteFlags = 0x20 }, addr: 0x2002, want: 0x3A},
		{name: "when $200A is read, take sprite flags at end of the cycle as $2002", setup: func(b *bus) { b.ppu.(*fakePPU).lateSpriteFlags = 0x60 }, addr: 0x200A, want: 0x7A},
		{name: "when $3FFF is read, read from ppu", addr: 0x3FFF, want: 0x5A},
		{name: "when $4015 is read, read apu status", addr: 0x4015, want: 0x40},
		{name: "when $4015 is read, take bit 5 from the internal data bus", setup: func(b *bus) { b.internalBus = 0xFF }, addr: 0x4015, want: 0x60},
		{name: "when $4015 is read, ignore bit 5 of the external data bus", setup: func(b *bus) { b.openBus = 0xFF }, addr: 0x4015, want: 0x40},
		{name: "when $4000 is read, return open bus instead of the last written value", setup: func(b *bus) { b.writeNoTick(0x4000, 0x33); b.openBus = 0x40 }, addr: 0x4000, want: 0x40},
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

func TestBusReadPPULatch(t *testing.T) {
	t.Parallel()

	// 読み出しの終わりに値を取り直すのは PPUSTATUS（$2002 とそのミラー）のスプライトのフラグと、OAMDATA（$2004 とそのミラー）だけ。
	// PPU のレジスタの読み出し値は 0x5A（newTestBus）、終わりのスプライトのフラグは 0x60（$2002 は 0x5A&^0x60|0x60 = 0x7A）、終わりの OAMDATA は 0x33
	tests := []struct {
		name           string
		addr           uint16
		want           byte
		wantLatches    int
		wantOAMLatches int
	}{
		{name: "when $2002 is read, latch sprite flags", addr: 0x2002, want: 0x7A, wantLatches: 1},
		{name: "when $3FFA is read, latch sprite flags as $2002", addr: 0x3FFA, want: 0x7A, wantLatches: 1},
		{name: "when $2004 is read, latch OAM data", addr: 0x2004, want: 0x33, wantOAMLatches: 1},
		{name: "when $3FFC is read, latch OAM data as $2004", addr: 0x3FFC, want: 0x33, wantOAMLatches: 1},
		{name: "when $2000 is read, do not latch", addr: 0x2000, want: 0x5A},
		{name: "when $2001 is read, do not latch", addr: 0x2001, want: 0x5A},
		{name: "when $2003 is read, do not latch", addr: 0x2003, want: 0x5A},
		{name: "when $2007 is read, do not latch", addr: 0x2007, want: 0x5A},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, p, _ := newTestBus(t, 0)
			p.lateSpriteFlags, p.lateOAMData = 0x60, 0x33
			checkEqual(t, "read", tt.want, b.read(tt.addr))
			checkEqual(t, "data bus", tt.want, b.openBus)
			checkEqual(t, "sprite flag latches", tt.wantLatches, p.latches)
			checkEqual(t, "OAM data latches", tt.wantOAMLatches, p.oamLatches)
		})
	}
}

func TestBusPeek(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		openBus     byte
		internalBus byte
		addr        uint16
		want        []byte // 3回 peek した値
	}{
		{name: "when ppu register is peeked, return 0 without reading ppu", addr: 0x2002, want: []byte{0, 0, 0}},
		{name: "when $4015 is peeked, return the status without reading apu", addr: 0x4015, want: []byte{0x40, 0x40, 0x40}},
		{name: "when $4016 is peeked, keep returning the next bit", addr: 0x4016, want: []byte{1, 1, 1}},
		{name: "when $4017 is peeked, keep returning the next bit", addr: 0x4017, want: []byte{0, 0, 0}},
		{name: "when $4015 is peeked, take bit 5 from the internal data bus", internalBus: 0xFF, addr: 0x4015, want: []byte{0x60, 0x60, 0x60}},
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
			b.internalBus = tt.internalBus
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
		name     string
		addr     uint16
		wantPPU  map[uint16]byte
		wantRAM0 byte
	}{
		{name: "when $4014 is dummy-written, do not start OAMDMA", addr: 0x4014, wantPPU: nil},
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
			checkEqual(t, "OAMDMA pending", false, b.oamDMAPending)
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
		wantPadOutput byte
		wantPRGRAM0   byte // $7000（prgRAM[0x1000]）
		wantOAMDMA    bool
		wantReadAfter map[uint16]byte
	}{
		{name: "when $1800 is written, write ram $0000", addr: 0x1800, wantRAM0: 0xAB},
		{name: "when $2006 is written, write to ppu", addr: 0x2006, wantPPU: map[uint16]byte{0x2006: 0xAB}},
		{name: "when $4014 is written, start OAMDMA at the next read", addr: 0x4014, wantOAMDMA: true},
		{name: "when $4000 is written, write to apu", addr: 0x4000, wantAPU: map[uint16]byte{0x4000: 0xAB}},
		{name: "when $4013 is written, write to apu", addr: 0x4013, wantAPU: map[uint16]byte{0x4013: 0xAB}},
		{name: "when $4015 is written, write to apu", addr: 0x4015, wantAPU: map[uint16]byte{0x4015: 0xAB}},
		{name: "when $4016 is written, keep the value for the pad strobe without apu", addr: 0x4016, wantPadOutput: 0xAB},
		{name: "when $4017 is written, write to apu", addr: 0x4017, wantAPU: map[uint16]byte{0x4017: 0xAB}},
		{name: "when $4018 is written, write nothing", addr: 0x4018},
		{name: "when $4019 is written, write nothing", addr: 0x4019},
		{name: "when $5000 is written, change nothing", addr: 0x5000},
		{name: "when $7000 is written, write prg-ram", addr: 0x7000, wantPRGRAM0: 0xAB},
		{name: "when $8000 is written, prg-rom does not change", addr: 0x8000, wantReadAfter: map[uint16]byte{0x8000: 0x00}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, p, a := newTestBus(t, 0)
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
			if b.padOutput != tt.wantPadOutput {
				t.Errorf("wrong pad output\nwant:%#02x\ngot :%#02x", tt.wantPadOutput, b.padOutput)
			}
			if b.cart.prgRAM[0x1000] != tt.wantPRGRAM0 {
				t.Errorf("wrong prg-ram $7000\nwant:%#02x\ngot :%#02x", tt.wantPRGRAM0, b.cart.prgRAM[0x1000])
			}
			for addr, v := range tt.wantReadAfter {
				if got := b.read(addr); got != v {
					t.Errorf("wrong value at %#04x\nwant:%#02x\ngot :%#02x", addr, v, got)
				}
			}
			checkEqual(t, "OAMDMA pending", tt.wantOAMDMA, b.oamDMAPending)
		})
	}
}

func TestBusWriteCatchesUpPPU(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		addr uint16
		want int
	}{
		{name: "when a mapper register is written, catch up PPU before banks change", addr: 0x8000, want: 1},
		{name: "when prg-ram is written, do not catch up PPU", addr: 0x7FFF, want: 0},
		{name: "when ram is written, do not catch up PPU", addr: 0x0000, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, p, _ := newTestBus(t, 0x10) // マッパー1
			m, ok := b.cart.mapper.(*mmc1)
			if !ok {
				t.Fatalf("failed to get MMC1; mapper: %T", b.cart.mapper)
			}
			catchUps := 0
			p.onCatchUp = func() {
				catchUps++
				checkEqual(t, "register writes received by mapper before catch up", 0, m.shiftCount)
			}
			b.write(tt.addr, 0x00)
			checkEqual(t, "catch up count", tt.want, catchUps)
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
		{name: "when read without tick, do not tick", access: func(b *bus) { b.readNoTick(0x0000) }, wantTicks: 0},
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

// newDMATestBus は、時間を進めるたびに APU のサイクル数（get / put の区別）を進め、進めた回数を数えるバスを作る。
func newDMATestBus(t *testing.T, apuCycles uint64) (*bus, *fakePPU, *fakeAPU, *int) {
	t.Helper()

	b, p, a := newTestBus(t, 0)
	a.cycles = apuCycles
	ticks := 0
	b.clock = func() {
		ticks++
		a.cycles++
	}
	return b, p, a, &ticks
}

func TestBusOAMDMA(t *testing.T) {
	t.Parallel()

	// $4014 に書いたあとの読み出しで CPU が止まる。読み出しの 1 サイクルと、止まるサイクルの合計を見る
	tests := []struct {
		name      string
		apuCycles uint64 // 読み出しを始めるときの APU のサイクル数（偶数なら get）
		want      int
	}{
		{name: "when CPU halts on a get cycle, take 1 + 514 cycles", apuCycles: 100, want: 1 + 514},
		{name: "when CPU halts on a put cycle, take 1 + 513 cycles", apuCycles: 101, want: 1 + 513},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, p, _, ticks := newDMATestBus(t, 0)
			for i := range 256 {
				b.ram[0x0200+i] = byte(i)
			}
			b.writeNoTick(0x4014, 0x02)
			b.apu.(*fakeAPU).cycles = tt.apuCycles
			b.read(0x0000)
			checkEqual(t, "cycles", tt.want, *ticks)
			// 写した最後のバイトが $2004 に書かれている
			checkEqual(t, "last $2004 write", byte(0xFF), p.writes[0x2004])
			checkEqual(t, "OAMDMA pending", false, b.oamDMAPending)
		})
	}
}

func TestBusOAMDMAWithDMC(t *testing.T) {
	t.Parallel()

	// OAMDMA の最中に DMC がサンプルを待ち始めたとき。DMC は止まる・ダミーのサイクルを OAMDMA と重ねて待ち、そのあとの get サイクルを先に使う。
	// 止まったサイクルは get（1 + 514 サイクル）で、DMA の n サイクル目（止まるサイクルを 1 とする）は n が奇数なら get。
	// OAM の読み出しは 3, 5, …, 513 サイクル目、書き込みは 4, 6, …, 514 サイクル目
	tests := []struct {
		name   string
		wantAt int // DMC が待ち始めるサイクル（このサイクルの APU を進めたあとに待つ）
		want   int // 読み出しの 1 サイクルと止まるサイクルの合計
	}{
		{name: "when DMC starts waiting in the middle, add 2 cycles", wantAt: 100, want: 1 + 514 + 2},
		{name: "when DMC starts waiting on the second-to-last put, add 1 cycle", wantAt: 512, want: 1 + 514 + 1},
		{name: "when DMC starts waiting on the last put, add 3 cycles", wantAt: 514, want: 1 + 514 + 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, p, a, ticks := newDMATestBus(t, 100)
			for i := range 256 {
				b.ram[0x0200+i] = byte(i)
			}
			b.ram[0x0123] = 0x5A
			a.dmcAddr = 0x0123
			b.clock = func() {
				*ticks++
				a.cycles++
				if *ticks == tt.wantAt {
					a.dmcWanted = true
				}
			}
			b.writeNoTick(0x4014, 0x02)
			b.read(0x0000)
			checkEqual(t, "cycles", tt.want, *ticks)
			checkEqual(t, "DMC samples", 1, len(a.dmcFilled))
			checkEqual(t, "last $2004 write", byte(0xFF), p.writes[0x2004])
			checkEqual(t, "$2004 writes", 256, p.writeCounts[0x2004])
		})
	}
}

func TestBusDMCDMA(t *testing.T) {
	t.Parallel()

	// DMC がサンプルを待っているときの CPU の読み出し。止まる・ダミー・get にそろえる・読み出しのあと、CPU が読む
	tests := []struct {
		name       string
		apuCycles  uint64
		addr       uint16 // CPU が読むアドレス
		want       int    // 読み出しの 1 サイクルと止まるサイクルの合計
		wantStatus int    // $4015 を読んだ回数（止まっているあいだの読み直しを含む）
		wantPad    int    // コントローラ 1 を読んだ回数
	}{
		{name: "when CPU halts on a get cycle, take 1 + 3 cycles", apuCycles: 100, addr: 0x0000, want: 1 + 3},
		{name: "when CPU halts on a put cycle, take 1 + 4 cycles", apuCycles: 101, addr: 0x0000, want: 1 + 4},
		{name: "when CPU is halted on $4015, read it again on idle cycles", apuCycles: 100, addr: 0x4015, want: 1 + 3, wantStatus: 3},
		{name: "when CPU is halted on $4016, clock the controller once per run of reads", apuCycles: 100, addr: 0x4016, want: 1 + 3, wantPad: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, _, a, ticks := newDMATestBus(t, tt.apuCycles)
			b.ram[0x0123] = 0x5A
			a.dmcWanted, a.dmcAddr = true, 0x0123
			b.read(tt.addr)
			checkEqual(t, "cycles", tt.want, *ticks)
			checkEqual(t, "DMC samples", 1, len(a.dmcFilled))
			if len(a.dmcFilled) == 1 {
				checkEqual(t, "DMC sample", byte(0x5A), a.dmcFilled[0])
			}
			checkEqual(t, "$4015 reads", tt.wantStatus, a.statusReads)
			checkEqual(t, "pad reads", tt.wantPad, b.pads[0].readCount)
		})
	}
}

func TestBusInternalDataBus(t *testing.T) {
	t.Parallel()

	// CPU の読み書きは中と外の両方のデータバスに残る。$4015 の読み出しだけは中のバスにだけ残る
	tests := []struct {
		name         string
		act          func(b *bus, p *fakePPU, a *fakeAPU)
		wantOpenBus  byte
		wantInternal byte
	}{
		{name: "when $4015 is read, change only the internal data bus", act: func(b *bus, _ *fakePPU, a *fakeAPU) {
			b.write(0x0000, 0x99)
			a.status = 0x41
			b.read(0x4015)
		}, wantOpenBus: 0x99, wantInternal: 0x41},
		{name: "when a value is written, put it on both buses", act: func(b *bus, _ *fakePPU, _ *fakeAPU) { b.write(0x0000, 0x34) }, wantOpenBus: 0x34, wantInternal: 0x34},
		{name: "when $4014 is dummy-written, put the value on both buses", act: func(b *bus, _ *fakePPU, _ *fakeAPU) { b.dummyWrite(0x4014, 0x02) }, wantOpenBus: 0x02, wantInternal: 0x02},
		{name: "when $2002 is read, put the value with the latched sprite flags on both buses", act: func(b *bus, p *fakePPU, _ *fakeAPU) {
			p.readValue = 0x80
			p.lateSpriteFlags = 0x40
			b.read(0x2002)
		}, wantOpenBus: 0xC0, wantInternal: 0xC0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, p, a := newTestBus(t, 0)
			tt.act(b, p, a)
			checkEqual(t, "external data bus", tt.wantOpenBus, b.openBus)
			checkEqual(t, "internal data bus", tt.wantInternal, b.internalBus)
		})
	}
}

func TestBusDMAInternalDataBus(t *testing.T) {
	t.Parallel()

	// DMC の DMA が $4015 の読み出しを止めて、bit 5 が立ったサンプルを読む。DMA の読み出しは外のデータバスにだけ載る
	tests := []struct {
		name         string
		addr         uint16 // CPU が読むアドレス
		want         byte   // CPU が読んだ値
		wantOpenBus  byte   // 読んだあとの外のデータバス
		wantInternal byte   // 読んだあとの中のデータバス
	}{
		{name: "when DMA halts a $4015 read, take bit 5 from the internal data bus, not the sample", addr: 0x4015, want: 0x40, wantOpenBus: 0x60, wantInternal: 0x40},
		{name: "when DMA halts a RAM read, put the RAM value on both buses", addr: 0x0010, want: 0x12, wantOpenBus: 0x12, wantInternal: 0x12},
		// 止まっているあいだの読み直しも CPU の読み出しなので、両方のバスに残る。コントローラが返すのは bit 0 だけで、
		// bit 7〜5 は外のバスに残った DMA のサンプル（0x60）
		{name: "when DMA halts a $4016 read, take bits 7-5 from the sample and put the value on both buses", addr: 0x4016, want: 0x60, wantOpenBus: 0x60, wantInternal: 0x60},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, _, a, _ := newDMATestBus(t, 100) // 100: 止まるサイクルが get サイクル
			b.ram[0x0010] = 0x12
			b.ram[0x0123] = 0x60
			a.dmcWanted, a.dmcAddr = true, 0x0123
			checkEqual(t, "read", tt.want, b.read(tt.addr))
			checkEqual(t, "external data bus", tt.wantOpenBus, b.openBus)
			checkEqual(t, "internal data bus", tt.wantInternal, b.internalBus)
		})
	}
}

func TestBusDMARead(t *testing.T) {
	t.Parallel()

	// DMA の読み出しは、止まった CPU のアドレスバスが $4000〜$401F のときだけ APU・コントローラのレジスタにつながり、
	// DMA のアドレスの下位 5 ビットのレジスタとメモリの読み出しがぶつかる。
	// APU の状態は 0x04、コントローラは 1・2 とも A ボタンを押している（bit 0 が 1）。RAM の $0015・$0016 は 0xFF、PPU のレジスタは 0x5A、
	// 外のデータバス（オープンバス）は 0x70
	inside := haltedCPU{addr: 0x4001, hasAddr: true}
	tests := []struct {
		name          string
		addr          uint16    // DMA が読むアドレス
		cpu           haltedCPU // 止まった CPU の読み出し
		oamActive     bool      // OAMDMA の最中か
		want          byte
		wantRereading bool
		wantOpenBus   byte // 読んだあとの外のデータバス
		wantStatus    int  // $4015 を読んだ回数
		wantPad1      int  // コントローラ 1 が進んだ回数
		wantPad2      int  // コントローラ 2 が進んだ回数
	}{
		{name: "when CPU reads nothing, read open bus from $4015", addr: 0x4015, cpu: haltedCPU{addr: 0x4001}, want: 0x70, wantOpenBus: 0x70},
		{name: "when CPU address is $3FFF, read open bus from $4015", addr: 0x4015, cpu: haltedCPU{addr: 0x3FFF, hasAddr: true}, want: 0x70, wantOpenBus: 0x70},
		{name: "when CPU address is $4020, read open bus from $4016 without clocking the controller", addr: 0x4016, cpu: haltedCPU{addr: 0x4020, hasAddr: true}, want: 0x70, wantOpenBus: 0x70},
		{name: "when CPU address is $401F, read APU status", addr: 0x4015, cpu: haltedCPU{addr: 0x401F, hasAddr: true}, want: 0x24, wantOpenBus: 0x70, wantStatus: 1},
		{name: "when CPU address is inside $4000-$401F, read APU status from a mirror with bit 5 of open bus", addr: 0x5035, cpu: inside, oamActive: true, want: 0x24, wantOpenBus: 0x70, wantStatus: 1},
		{name: "when CPU address is inside $4000-$401F, read controller 1 from a mirror with bits 7-5 of open bus", addr: 0x5016, cpu: inside, oamActive: true, want: 0x61, wantOpenBus: 0x61, wantPad1: 1},
		{name: "when CPU address is inside $4000-$401F, read controller 2 from $xx17", addr: 0x5037, cpu: inside, want: 0x61, wantOpenBus: 0x61, wantPad2: 1},
		{name: "when DMC reads ROM at a controller mirror, take bit 0 from the controller and bits 7-5 from ROM", addr: 0xC0F6, cpu: haltedCPU{addr: 0x4000, hasAddr: true}, want: 0xE1, wantOpenBus: 0xE1, wantPad1: 1},
		{name: "when DMC reads RAM at a controller mirror outside OAM DMA, take bit 0 from the controller", addr: 0x0016, cpu: inside, want: 0xE1, wantOpenBus: 0xE1, wantPad1: 1},
		{name: "when RAM is read at a controller mirror during OAM DMA, keep the RAM value but clock the controller", addr: 0x0016, cpu: inside, oamActive: true, want: 0xFF, wantOpenBus: 0xFF, wantPad1: 1},
		{name: "when a PPU register is read at a controller mirror during OAM DMA, keep the PPU value but clock the controller", addr: 0x2016, cpu: inside, oamActive: true, want: 0x5A, wantOpenBus: 0x5A, wantPad1: 1},
		{name: "when RAM is read at an APU status mirror, return the status with bit 5 of RAM and keep RAM on the bus", addr: 0x0015, cpu: inside, oamActive: true, want: 0x24, wantOpenBus: 0xFF, wantStatus: 1},
		{name: "when CPU is reading the same controller port, clock it and count as a consecutive read", addr: 0x0016, cpu: haltedCPU{addr: 0x4016, hasAddr: true}, want: 0xE1, wantRereading: true, wantOpenBus: 0xE1, wantPad1: 1},
		{name: "when CPU is rereading the same controller port, do not clock it", addr: 0x0016, cpu: haltedCPU{addr: 0x4016, hasAddr: true, rereading: true}, want: 0xE1, wantRereading: true, wantOpenBus: 0xE1},
		{name: "when CPU is rereading the other controller port, clock it", addr: 0x0016, cpu: haltedCPU{addr: 0x4017, hasAddr: true, rereading: true}, want: 0xE1, wantOpenBus: 0xE1, wantPad1: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, _, a := newTestBus(t, 0)
			a.status = 0x04
			b.pads[0].load(machine.Buttons(machine.ButtonA))
			b.pads[1].load(machine.Buttons(machine.ButtonA))
			b.ram[0x15], b.ram[0x16] = 0xFF, 0xFF
			b.openBus = 0x70
			got, rereading := b.dmaRead(tt.addr, tt.cpu, tt.oamActive)
			checkEqual(t, "read", tt.want, got)
			checkEqual(t, "rereading", tt.wantRereading, rereading)
			checkEqual(t, "external data bus", tt.wantOpenBus, b.openBus)
			checkEqual(t, "$4015 reads", tt.wantStatus, a.statusReads)
			checkEqual(t, "controller 1 clocks", tt.wantPad1, b.pads[0].readCount)
			checkEqual(t, "controller 2 clocks", tt.wantPad2, b.pads[1].readCount)
		})
	}
}

func TestBusDMAConflict(t *testing.T) {
	t.Parallel()

	// serviceDMA が、止まった CPU のアドレスを DMA の読み出しに渡していることを確かめる。
	// CPU が $4001 を読もうとして止まる。コントローラ 1 は A ボタンを押している。
	tests := []struct {
		name string
		oam  bool // OAMDMA を写すか（false なら DMC の DMA だけ）
		// want は DMA が読んだ値（DMC は渡したサンプル、OAMDMA は OAM に書いた値）
		want []byte
	}{
		// DMC が RAM の $0016（0xFF）を読むと、コントローラとぶつかって bit 0 がコントローラ、bit 7〜5 が RAM になる
		{name: "when DMC reads $0016 while CPU reads $4001, take bit 0 from the controller", want: []byte{0xE1}},
		// OAMDMA はページ $50（何もつながっていない）を読む。$4014 を書いた値 0x50 がバスに残っている。
		// $5015 では APU の状態 0xC4（bit 5 はバスの 0x50 の bit 5 で 0）を $2004 に書き、その値がバスに載る。
		// 続く $5016 は、コントローラの bit 0（1）とバスの bit 7〜5（0xC4 の 0xC0）で 0xC1 になる
		{name: "when OAM DMA writes to $2004, the value stays on the bus for the next open bus read", oam: true, want: []byte{0xC4, 0xC1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, p, a, _ := newDMATestBus(t, 100) // 100: 止まるサイクルが get サイクル
			a.status = 0xC4
			b.pads[0].load(machine.Buttons(machine.ButtonA))
			b.ram[0x0016] = 0xFF
			if tt.oam {
				b.write(0x4014, 0x50)
			} else {
				a.dmcWanted, a.dmcAddr = true, 0x0016
			}
			b.read(0x4001)
			got := a.dmcFilled
			if tt.oam {
				if len(p.oamData) != oamDMABytes {
					t.Fatalf("wrong number of OAM writes\nwant:%d\ngot :%d", oamDMABytes, len(p.oamData))
				}
				got = p.oamData[0x15:0x17]
			}
			if !reflect.DeepEqual(tt.want, got) {
				t.Errorf("wrong DMA read\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestBusDMAWaitsForRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
	}{
		{name: "when DMC waits during a write, do not halt until the next read"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, _, a, ticks := newDMATestBus(t, 100)
			a.dmcWanted, a.dmcAddr = true, 0x0000
			b.write(0x0000, 0x01)
			checkEqual(t, "cycles after write", 1, *ticks)
			checkEqual(t, "DMC waits", true, a.dmcWanted)
			b.read(0x0000)
			checkEqual(t, "DMC waits after read", false, a.dmcWanted)
		})
	}
}

func TestBusCycleEnd(t *testing.T) {
	t.Parallel()

	// どの経路でも、1 サイクルにつき読み書きの前（clock）とあと（clockEnd）を 1 回ずつ呼ぶ。DMA で止まっているサイクルでは haltedCycleEnd も呼ぶ
	tests := []struct {
		name       string
		operate    func(b *bus)
		wantTicks  int
		wantHalted int
	}{
		{name: "when CPU reads, call clock and clockEnd once", operate: func(b *bus) { b.read(0x0000) }, wantTicks: 1},
		{name: "when CPU writes, call clock and clockEnd once", operate: func(b *bus) { b.write(0x0000, 1) }, wantTicks: 1},
		{name: "when CPU writes a dummy value, call clock and clockEnd once", operate: func(b *bus) { b.dummyWrite(0x0000, 1) }, wantTicks: 1},
		{name: "when CPU is idle, call clock and clockEnd once", operate: func(b *bus) { b.idle() }, wantTicks: 1},
		{
			name: "when OAMDMA halts CPU, call clockEnd every cycle and haltedCycleEnd every halted cycle",
			operate: func(b *bus) {
				b.writeNoTick(0x4014, 0x02)
				b.read(0x0000)
			},
			wantTicks: 1 + 514, wantHalted: 514,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b, _, _, ticks := newDMATestBus(t, 100)
			ends, halted := 0, 0
			b.clockEnd = func() { ends++ }
			b.haltedCycleEnd = func() { halted++ }
			tt.operate(b)
			checkEqual(t, "clock", tt.wantTicks, *ticks)
			checkEqual(t, "clockEnd", tt.wantTicks, ends)
			checkEqual(t, "haltedCycleEnd", tt.wantHalted, halted)
		})
	}
}
