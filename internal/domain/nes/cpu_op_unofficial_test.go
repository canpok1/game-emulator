package nes

import "testing"

func TestCPUUnofficial(t *testing.T) {
	t.Parallel()

	const p0 = flagR | flagI // RESET 直後の P
	pc := func(n uint16) uint16 { return testProgramStart + n }

	tests := []struct {
		name       string
		prog       []byte
		setup      func(c *cpu, b *fakeCPUBus)
		want       cpuRegs // s は wantS が false なら 0xFD とみなす
		wantS      bool
		wantMem    map[uint16]byte
		wantCycles int
	}{
		{name: "when ALR, AND then shift right", prog: []byte{0x4B, 0x03}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0xFF }, want: cpuRegs{a: 0x01, p: p0 | flagC, pc: pc(2)}, wantCycles: 2},
		{name: "when ANC, copy N to C", prog: []byte{0x0B, 0x80}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0xFF }, want: cpuRegs{a: 0x80, p: p0 | flagN | flagC, pc: pc(2)}, wantCycles: 2},
		{name: "when ARR with carry, set C and V from bits 6 and 5", prog: []byte{0x6B, 0xFF}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x80; c.p |= flagC }, want: cpuRegs{a: 0xC0, p: p0 | flagN | flagC | flagV, pc: pc(2)}, wantCycles: 2},
		{name: "when AXS, store (A AND X) minus operand in X", prog: []byte{0xCB, 0x01}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x0F; c.x = 0x03 }, want: cpuRegs{a: 0x0F, x: 0x02, p: p0 | flagC, pc: pc(2)}, wantCycles: 2},
		{name: "when XAA, use FF as the magic constant", prog: []byte{0x8B, 0x0F}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x00; c.x = 0x3C }, want: cpuRegs{a: 0x0C, x: 0x3C, p: p0, pc: pc(2)}, wantCycles: 2},
		{name: "when LAX zero page, load A and X", prog: []byte{0xA7, 0x10}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x10] = 0x81 }, want: cpuRegs{a: 0x81, x: 0x81, p: p0 | flagN, pc: pc(2)}, wantCycles: 3},
		{name: "when LAX (zp),Y crosses page, add 1 cycle", prog: []byte{0xB3, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.y = 0x10; b.mem[0x10] = 0xF8; b.mem[0x11] = 0x12; b.mem[0x1308] = 0x01 }, want: cpuRegs{a: 0x01, x: 0x01, y: 0x10, p: p0, pc: pc(2)}, wantCycles: 6},
		{name: "when LAX absolute Y crosses page, add 1 cycle", prog: []byte{0xBF, 0xFF, 0x02}, setup: func(c *cpu, b *fakeCPUBus) { c.y = 0x01; b.mem[0x0300] = 0x01 }, want: cpuRegs{a: 0x01, x: 0x01, y: 0x01, p: p0, pc: pc(3)}, wantCycles: 5},
		{name: "when LAS crosses page, AND with S and add 1 cycle", prog: []byte{0xBB, 0xFF, 0x02}, setup: func(c *cpu, b *fakeCPUBus) { c.y = 0x01; b.mem[0x0300] = 0x0F }, want: cpuRegs{a: 0x0D, x: 0x0D, y: 0x01, s: 0x0D, p: p0, pc: pc(3)}, wantS: true, wantCycles: 5},
		{name: "when SAX zero page, write A AND X", prog: []byte{0x87, 0x10}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x0F; c.x = 0x3C }, want: cpuRegs{a: 0x0F, x: 0x3C, p: p0, pc: pc(2)}, wantMem: map[uint16]byte{0x10: 0x0C}, wantCycles: 3},
		{name: "when DCP, decrement and compare A with the new value", prog: []byte{0xC7, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.a = 0x01; b.mem[0x10] = 0x02 }, want: cpuRegs{a: 0x01, p: p0 | flagZ | flagC, pc: pc(2)}, wantMem: map[uint16]byte{0x10: 0x01}, wantCycles: 5},
		{name: "when ISC, increment and subtract", prog: []byte{0xE7, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.a = 0x05; c.p |= flagC; b.mem[0x10] = 0x01 }, want: cpuRegs{a: 0x03, p: p0 | flagC, pc: pc(2)}, wantMem: map[uint16]byte{0x10: 0x02}, wantCycles: 5},
		{name: "when ISC subtracts a negative M, set V from the incremented M", prog: []byte{0xE7, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.a = 0x00; c.p |= flagC; b.mem[0x10] = 0x7F }, want: cpuRegs{a: 0x80, p: p0 | flagN | flagV, pc: pc(2)}, wantMem: map[uint16]byte{0x10: 0x80}, wantCycles: 5},
		{name: "when RRA rotates carry into bit 7, take V from the rotated M", prog: []byte{0x67, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.a = 0x40; c.p |= flagC; b.mem[0x10] = 0x01 }, want: cpuRegs{a: 0xC1, p: p0 | flagN, pc: pc(2)}, wantMem: map[uint16]byte{0x10: 0x80}, wantCycles: 5},
		{name: "when RRA adds a positive rotated M with signed overflow, set V", prog: []byte{0x67, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.a = 0x7F; b.mem[0x10] = 0x80; c.p |= flagV }, want: cpuRegs{a: 0xBF, p: p0 | flagN | flagV, pc: pc(2)}, wantMem: map[uint16]byte{0x10: 0x40}, wantCycles: 5},
		{name: "when LAX immediate, load (A OR magic) AND operand", prog: []byte{0xAB, 0x0F}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x00 }, want: cpuRegs{a: 0x0F, x: 0x0F, p: p0, pc: pc(2)}, wantCycles: 2},
		{name: "when SLO (zp),Y, shift memory through the pointer", prog: []byte{0x13, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.y = 0x01; b.mem[0x10] = 0x00; b.mem[0x11] = 0x03; b.mem[0x0301] = 0x01 }, want: cpuRegs{a: 0x02, y: 0x01, p: p0, pc: pc(2)}, wantMem: map[uint16]byte{0x0301: 0x02}, wantCycles: 8},
		{name: "when SLO, shift left and OR", prog: []byte{0x07, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.a = 0x01; b.mem[0x10] = 0x81 }, want: cpuRegs{a: 0x03, p: p0 | flagC, pc: pc(2)}, wantMem: map[uint16]byte{0x10: 0x02}, wantCycles: 5},
		{name: "when RLA, rotate left and AND", prog: []byte{0x27, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.a = 0xFF; c.p |= flagC; b.mem[0x10] = 0x80 }, want: cpuRegs{a: 0x01, p: p0 | flagC, pc: pc(2)}, wantMem: map[uint16]byte{0x10: 0x01}, wantCycles: 5},
		{name: "when SRE, shift right and XOR", prog: []byte{0x47, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.a = 0x01; b.mem[0x10] = 0x03 }, want: cpuRegs{a: 0x00, p: p0 | flagZ | flagC, pc: pc(2)}, wantMem: map[uint16]byte{0x10: 0x01}, wantCycles: 5},
		{name: "when RRA, rotate right and add with the new carry", prog: []byte{0x67, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.a = 0x01; b.mem[0x10] = 0x03 }, want: cpuRegs{a: 0x03, p: p0, pc: pc(2)}, wantMem: map[uint16]byte{0x10: 0x01}, wantCycles: 5},
		{name: "when SHX without page cross, write X AND (high + 1)", prog: []byte{0x9E, 0x00, 0x02}, setup: func(c *cpu, _ *fakeCPUBus) { c.x = 0xFF; c.y = 0x01 }, want: cpuRegs{x: 0xFF, y: 0x01, p: p0, pc: pc(3)}, wantMem: map[uint16]byte{0x0201: 0x03}, wantCycles: 5},
		// haltAtRead は setup の時点の読み出し（RESET のぶん）に、命令の中で何回目の読み出しかを足す。
		// 絶対,X/Y は オペコード・下位・上位・ダミー（4 回目）、(d),Y は オペコード・d・ポインタ下位・上位・ダミー（5 回目）
		{name: "when DMA halts the dummy read just before the SHX write, write X without AND (high + 1)", prog: []byte{0x9E, 0x00, 0x02}, setup: func(c *cpu, b *fakeCPUBus) { c.x = 0xFF; c.y = 0x01; b.haltAtRead = len(b.reads) + 4 }, want: cpuRegs{x: 0xFF, y: 0x01, p: p0, pc: pc(3)}, wantMem: map[uint16]byte{0x0201: 0xFF}, wantCycles: 6},
		{name: "when DMA halts the operand high byte read of SHX, still write X AND (high + 1)", prog: []byte{0x9E, 0x00, 0x02}, setup: func(c *cpu, b *fakeCPUBus) { c.x = 0xFF; c.y = 0x01; b.haltAtRead = len(b.reads) + 3 }, want: cpuRegs{x: 0xFF, y: 0x01, p: p0, pc: pc(3)}, wantMem: map[uint16]byte{0x0201: 0x03}, wantCycles: 6},
		{name: "when DMA halts the dummy read just before the SHY write, write Y without AND (high + 1)", prog: []byte{0x9C, 0x00, 0x02}, setup: func(c *cpu, b *fakeCPUBus) { c.y = 0xF0; c.x = 0x01; b.haltAtRead = len(b.reads) + 4 }, want: cpuRegs{x: 0x01, y: 0xF0, p: p0, pc: pc(3)}, wantMem: map[uint16]byte{0x0201: 0xF0}, wantCycles: 6},
		{name: "when DMA halts the dummy read just before the AHX absolute Y write, write A AND X", prog: []byte{0x9F, 0x00, 0x02}, setup: func(c *cpu, b *fakeCPUBus) { c.a = 0xF7; c.x = 0x7F; b.haltAtRead = len(b.reads) + 4 }, want: cpuRegs{a: 0xF7, x: 0x7F, p: p0, pc: pc(3)}, wantMem: map[uint16]byte{0x0200: 0x77}, wantCycles: 6},
		{name: "when DMA halts the dummy read just before the AHX (d),Y write, write A AND X", prog: []byte{0x93, 0x10}, setup: func(c *cpu, b *fakeCPUBus) {
			c.a = 0xF7
			c.x = 0x7F
			b.mem[0x10] = 0x00
			b.mem[0x11] = 0x02
			b.haltAtRead = len(b.reads) + 5
		}, want: cpuRegs{a: 0xF7, x: 0x7F, p: p0, pc: pc(2)}, wantMem: map[uint16]byte{0x0200: 0x77}, wantCycles: 7},
		{name: "when DMA halts the dummy read just before the TAS write, set S to A AND X and write it without AND (high + 1)", prog: []byte{0x9B, 0x00, 0x02}, setup: func(c *cpu, b *fakeCPUBus) { c.a = 0xF7; c.x = 0x7F; b.haltAtRead = len(b.reads) + 4 }, want: cpuRegs{a: 0xF7, x: 0x7F, s: 0x77, p: p0, pc: pc(3)}, wantS: true, wantMem: map[uint16]byte{0x0200: 0x77}, wantCycles: 6},
		{name: "when SHY crosses page, replace the high byte of the address", prog: []byte{0x9C, 0xFF, 0x02}, setup: func(c *cpu, _ *fakeCPUBus) { c.y = 0x01; c.x = 0x01 }, want: cpuRegs{x: 0x01, y: 0x01, p: p0, pc: pc(3)}, wantMem: map[uint16]byte{0x0100: 0x01}, wantCycles: 5},
		{name: "when AHX, write A AND X AND (high + 1)", prog: []byte{0x9F, 0x00, 0x02}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0xFF; c.x = 0x07 }, want: cpuRegs{a: 0xFF, x: 0x07, p: p0, pc: pc(3)}, wantMem: map[uint16]byte{0x0200: 0x03}, wantCycles: 5},
		{name: "when TAS, set S to A AND X and write it AND (high + 1)", prog: []byte{0x9B, 0x00, 0x02}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0xF7; c.x = 0x7F }, want: cpuRegs{a: 0xF7, x: 0x7F, s: 0x77, p: p0, pc: pc(3)}, wantS: true, wantMem: map[uint16]byte{0x0200: 0x03}, wantCycles: 5},
		{name: "when STP $F2, stop the CPU", prog: []byte{0xF2}, want: cpuRegs{p: p0, pc: pc(1)}, wantCycles: 4},
		{name: "when STP, stop the CPU", prog: []byte{0x02}, want: cpuRegs{p: p0, pc: pc(1)}, wantCycles: 4},
		{name: "when unofficial SBC, subtract like SBC", prog: []byte{0xEB, 0x01}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x03; c.p |= flagC }, want: cpuRegs{a: 0x02, p: p0 | flagC, pc: pc(2)}, wantCycles: 2},
		{name: "when NOP immediate, skip the operand", prog: []byte{0x80, 0x55}, want: cpuRegs{p: p0, pc: pc(2)}, wantCycles: 2},
		{name: "when NOP absolute X crosses page, add 1 cycle", prog: []byte{0x1C, 0xFF, 0x02}, setup: func(c *cpu, _ *fakeCPUBus) { c.x = 0x01 }, want: cpuRegs{x: 0x01, p: p0, pc: pc(3)}, wantCycles: 5},
		{name: "when NOP zero page, skip the operand", prog: []byte{0x04, 0x10}, want: cpuRegs{p: p0, pc: pc(2)}, wantCycles: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, bus := newTestCPU(t, tt.prog)
			if tt.setup != nil {
				tt.setup(c, bus)
			}
			cycles := c.step()

			want := tt.want
			if !tt.wantS {
				want.s = 0xFD
			}
			if got := regsOf(c); got != want {
				t.Errorf("wrong registers\nwant:%#v\ngot :%#v", want, got)
			}
			if cycles != tt.wantCycles {
				t.Errorf("wrong cycles\nwant:%d\ngot :%d", tt.wantCycles, cycles)
			}
			for addr, v := range tt.wantMem {
				if got := bus.mem[addr]; got != v {
					t.Errorf("wrong memory at %#04x\nwant:%#02x\ngot :%#02x", addr, v, got)
				}
			}
		})
	}
}

func TestOpcodesTable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name           string
		wantDocumented int
	}{
		{name: "when the table is complete, every opcode has a mnemonic and a body, and 151 are documented", wantDocumented: 151},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			documented := 0
			for code, o := range opcodes {
				if o.exec == nil || o.mnemonic == "" {
					t.Errorf("wrong table entry at %#02x\nwant:mnemonic and body\ngot :mnemonic=%q body=%v", code, o.mnemonic, o.exec != nil)
				}
				if o.documented {
					documented++
				}
			}
			if documented != tt.wantDocumented {
				t.Errorf("wrong documented count\nwant:%d\ngot :%d", tt.wantDocumented, documented)
			}
		})
	}
}
