package nes

import (
	"slices"
	"testing"
)

// fakeCPUBus は 64KB の RAM だけのバス。
type fakeCPUBus struct {
	mem    [0x10000]byte
	stall  int
	reads  []uint16    // read で読んだアドレス（peek は含めない）
	writes []busAccess // write で書いたアドレスと値
	idles  int         // idle で進めたサイクル数

	// raiseAt 回目の読み書きのあとで raise を呼ぶ（命令の途中のサイクルで割り込みの線を上げるテスト用）。0 なら呼ばない
	raiseAt int
	raise   func()
}

// accessed は読み書きを 1 回数え、raiseAt 回目なら raise を呼ぶ。
func (b *fakeCPUBus) accessed() {
	if b.raiseAt != 0 && len(b.reads)+len(b.writes) == b.raiseAt {
		b.raise()
	}
}

// busAccess はバスへの書き込み1回。
type busAccess struct {
	addr uint16
	data byte
}

func (b *fakeCPUBus) read(addr uint16) byte {
	b.reads = append(b.reads, addr)
	b.accessed()
	return b.mem[addr]
}
func (b *fakeCPUBus) write(addr uint16, data byte) {
	b.writes = append(b.writes, busAccess{addr: addr, data: data})
	b.mem[addr] = data
	b.accessed()
}
func (b *fakeCPUBus) dummyWrite(addr uint16, data byte) { b.write(addr, data) }
func (b *fakeCPUBus) peek(addr uint16) byte             { return b.mem[addr] }
func (b *fakeCPUBus) takeStallCycles() (cycles int)     { cycles, b.stall = b.stall, 0; return cycles }
func (b *fakeCPUBus) takeDMACycles() int                { return 0 }
func (b *fakeCPUBus) idle()                             { b.idles++ }

// interruptCycles は割り込み（RESET・NMI・IRQ）の受け付けにかかるサイクル数。
const interruptCycles = 7

// testProgramStart はテストのプログラムを置くアドレス。
const testProgramStart uint16 = 0x8000

// newTestCPU は prog を testProgramStart に置き、RESET を済ませた CPU を作る。
func newTestCPU(t *testing.T, prog []byte) (*cpu, *fakeCPUBus) {
	t.Helper()

	bus := &fakeCPUBus{}
	copy(bus.mem[testProgramStart:], prog)
	bus.mem[vectorReset] = byte(testProgramStart & 0xFF)
	bus.mem[vectorReset+1] = byte(testProgramStart >> 8)
	c := newCPU(bus)
	c.step()
	return c, bus
}

// cpuRegs は比べるレジスタ。
type cpuRegs struct {
	a, x, y, s, p byte
	pc            uint16
}

func regsOf(c *cpu) cpuRegs {
	return cpuRegs{a: c.a, x: c.x, y: c.y, s: c.s, p: c.p, pc: c.pc}
}

func TestCPUStep(t *testing.T) {
	t.Parallel()

	const p0 = flagR | flagI // RESET 直後の P
	pc := func(n uint16) uint16 { return testProgramStart + n }

	tests := []struct {
		name       string
		prog       []byte
		setup      func(c *cpu, b *fakeCPUBus)
		want       cpuRegs // s は wantS が false なら 0xFD（RESET 直後のまま）とみなす
		wantS      bool
		wantMem    map[uint16]byte
		wantCycles int
	}{
		// 読み込み・書き込み
		{name: "when LDA immediate, load A and set N", prog: []byte{0xA9, 0x80}, want: cpuRegs{a: 0x80, p: p0 | flagN, pc: pc(2)}, wantCycles: 2},
		{name: "when LDA immediate zero, set Z", prog: []byte{0xA9, 0x00}, want: cpuRegs{p: p0 | flagZ, pc: pc(2)}, wantCycles: 2},
		{name: "when LDA zero page, read memory", prog: []byte{0xA5, 0x10}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x10] = 0x42 }, want: cpuRegs{a: 0x42, p: p0, pc: pc(2)}, wantCycles: 3},
		{name: "when LDA zero page X, wrap in zero page", prog: []byte{0xB5, 0xFF}, setup: func(c *cpu, b *fakeCPUBus) { c.x = 0x02; b.mem[0x01] = 0x11 }, want: cpuRegs{a: 0x11, x: 0x02, p: p0, pc: pc(2)}, wantCycles: 4},
		{name: "when LDA absolute X crosses page, add 1 cycle", prog: []byte{0xBD, 0xFF, 0x02}, setup: func(c *cpu, b *fakeCPUBus) { c.x = 0x01; b.mem[0x0300] = 0x33 }, want: cpuRegs{a: 0x33, x: 0x01, p: p0, pc: pc(3)}, wantCycles: 5},
		{name: "when LDA absolute Y does not cross page, no extra cycle", prog: []byte{0xB9, 0x00, 0x02}, setup: func(c *cpu, b *fakeCPUBus) { c.y = 0x01; b.mem[0x0201] = 0x33 }, want: cpuRegs{a: 0x33, y: 0x01, p: p0, pc: pc(3)}, wantCycles: 4},
		{name: "when LDA (zp,X), read pointer in zero page", prog: []byte{0xA1, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.x = 0x04; b.mem[0x14] = 0x34; b.mem[0x15] = 0x12; b.mem[0x1234] = 0x77 }, want: cpuRegs{a: 0x77, x: 0x04, p: p0, pc: pc(2)}, wantCycles: 6},
		{name: "when LDA (zp),Y crosses page, add 1 cycle", prog: []byte{0xB1, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.y = 0x10; b.mem[0x10] = 0xF8; b.mem[0x11] = 0x12; b.mem[0x1308] = 0x55 }, want: cpuRegs{a: 0x55, y: 0x10, p: p0, pc: pc(2)}, wantCycles: 6},
		{name: "when LDX absolute Y crosses page, add 1 cycle", prog: []byte{0xBE, 0xFF, 0x02}, setup: func(c *cpu, b *fakeCPUBus) { c.y = 0x01; b.mem[0x0300] = 0x01 }, want: cpuRegs{x: 0x01, y: 0x01, p: p0, pc: pc(3)}, wantCycles: 5},
		{name: "when LDX zero page Y, read memory", prog: []byte{0xB6, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.y = 0x01; b.mem[0x11] = 0x02 }, want: cpuRegs{x: 0x02, y: 0x01, p: p0, pc: pc(2)}, wantCycles: 4},
		{name: "when LDY absolute X crosses page, add 1 cycle", prog: []byte{0xBC, 0xFF, 0x02}, setup: func(c *cpu, b *fakeCPUBus) { c.x = 0x01; b.mem[0x0300] = 0x03 }, want: cpuRegs{x: 0x01, y: 0x03, p: p0, pc: pc(3)}, wantCycles: 5},
		{name: "when STA absolute, write A", prog: []byte{0x8D, 0x00, 0x02}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x9A }, want: cpuRegs{a: 0x9A, p: p0, pc: pc(3)}, wantMem: map[uint16]byte{0x0200: 0x9A}, wantCycles: 4},
		{name: "when STA (zp),Y, write through pointer", prog: []byte{0x91, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.a = 0x66; c.y = 0x01; b.mem[0x10] = 0x00; b.mem[0x11] = 0x03 }, want: cpuRegs{a: 0x66, y: 0x01, p: p0, pc: pc(2)}, wantMem: map[uint16]byte{0x0301: 0x66}, wantCycles: 6},
		{name: "when STA absolute Y, write A", prog: []byte{0x99, 0x00, 0x03}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x67; c.y = 0x02 }, want: cpuRegs{a: 0x67, y: 0x02, p: p0, pc: pc(3)}, wantMem: map[uint16]byte{0x0302: 0x67}, wantCycles: 5},
		{name: "when LDX immediate, load X", prog: []byte{0xA2, 0x7F}, want: cpuRegs{x: 0x7F, p: p0, pc: pc(2)}, wantCycles: 2},
		{name: "when STA absolute X crosses page, no extra cycle", prog: []byte{0x9D, 0xFF, 0x02}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x01; c.x = 0x01 }, want: cpuRegs{a: 0x01, x: 0x01, p: p0, pc: pc(3)}, wantMem: map[uint16]byte{0x0300: 0x01}, wantCycles: 5},
		{name: "when STX zero page Y, write X", prog: []byte{0x96, 0x10}, setup: func(c *cpu, _ *fakeCPUBus) { c.x = 0x05; c.y = 0x01 }, want: cpuRegs{x: 0x05, y: 0x01, p: p0, pc: pc(2)}, wantMem: map[uint16]byte{0x11: 0x05}, wantCycles: 4},
		{name: "when STY zero page X, write Y", prog: []byte{0x94, 0x10}, setup: func(c *cpu, _ *fakeCPUBus) { c.y = 0x06; c.x = 0x02 }, want: cpuRegs{x: 0x02, y: 0x06, p: p0, pc: pc(2)}, wantMem: map[uint16]byte{0x12: 0x06}, wantCycles: 4},
		// 演算
		{name: "when ADC with carry, add carry", prog: []byte{0x69, 0x01}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x01; c.p |= flagC }, want: cpuRegs{a: 0x03, p: p0, pc: pc(2)}, wantCycles: 2},
		{name: "when ADC overflows signed, set V and N", prog: []byte{0x69, 0x01}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x7F }, want: cpuRegs{a: 0x80, p: p0 | flagV | flagN, pc: pc(2)}, wantCycles: 2},
		{name: "when ADC carries out, set C and Z", prog: []byte{0x69, 0xFF}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x01 }, want: cpuRegs{p: p0 | flagC | flagZ, pc: pc(2)}, wantCycles: 2},
		{name: "when ADC absolute X crosses page, add 1 cycle", prog: []byte{0x7D, 0xFF, 0x02}, setup: func(c *cpu, b *fakeCPUBus) { c.x = 0x01; b.mem[0x0300] = 0x02 }, want: cpuRegs{a: 0x02, x: 0x01, p: p0, pc: pc(3)}, wantCycles: 5},
		{name: "when ADC of two negatives overflows, set V", prog: []byte{0x69, 0x80}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x80 }, want: cpuRegs{p: p0 | flagC | flagZ | flagV, pc: pc(2)}, wantCycles: 2},
		{name: "when ADC with D set, do not use decimal mode", prog: []byte{0x69, 0x01}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x09; c.p |= flagD }, want: cpuRegs{a: 0x0A, p: p0 | flagD, pc: pc(2)}, wantCycles: 2},
		{name: "when SBC with carry, subtract", prog: []byte{0xE9, 0x01}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x03; c.p |= flagC }, want: cpuRegs{a: 0x02, p: p0 | flagC, pc: pc(2)}, wantCycles: 2},
		{name: "when SBC borrows, clear C", prog: []byte{0xE9, 0x01}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x00; c.p |= flagC }, want: cpuRegs{a: 0xFF, p: p0 | flagN, pc: pc(2)}, wantCycles: 2},
		{name: "when SBC overflows signed, set V", prog: []byte{0xE9, 0x01}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x80; c.p |= flagC }, want: cpuRegs{a: 0x7F, p: p0 | flagC | flagV, pc: pc(2)}, wantCycles: 2},
		{name: "when SBC absolute Y crosses page, add 1 cycle", prog: []byte{0xF9, 0xFF, 0x02}, setup: func(c *cpu, b *fakeCPUBus) { c.a = 0x05; c.y = 0x01; c.p |= flagC; b.mem[0x0300] = 0x01 }, want: cpuRegs{a: 0x04, y: 0x01, p: p0 | flagC, pc: pc(3)}, wantCycles: 5},
		{name: "when AND (zp),Y crosses page, add 1 cycle", prog: []byte{0x31, 0x10}, setup: func(c *cpu, b *fakeCPUBus) {
			c.a = 0xFF
			c.y = 0x10
			b.mem[0x10] = 0xF8
			b.mem[0x11] = 0x12
			b.mem[0x1308] = 0x0F
		}, want: cpuRegs{a: 0x0F, y: 0x10, p: p0, pc: pc(2)}, wantCycles: 6},
		{name: "when CMP absolute X crosses page, add 1 cycle", prog: []byte{0xDD, 0xFF, 0x02}, setup: func(c *cpu, b *fakeCPUBus) { c.a = 0x01; c.x = 0x01; b.mem[0x0300] = 0x01 }, want: cpuRegs{a: 0x01, x: 0x01, p: p0 | flagZ | flagC, pc: pc(3)}, wantCycles: 5},
		{name: "when AND immediate, mask A", prog: []byte{0x29, 0x0F}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0xF3 }, want: cpuRegs{a: 0x03, p: p0, pc: pc(2)}, wantCycles: 2},
		{name: "when ORA immediate, set bits", prog: []byte{0x09, 0x80}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x01 }, want: cpuRegs{a: 0x81, p: p0 | flagN, pc: pc(2)}, wantCycles: 2},
		{name: "when EOR immediate, flip bits", prog: []byte{0x49, 0xFF}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0xFF }, want: cpuRegs{p: p0 | flagZ, pc: pc(2)}, wantCycles: 2},
		{name: "when CMP equal, set Z and C", prog: []byte{0xC9, 0x10}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x10 }, want: cpuRegs{a: 0x10, p: p0 | flagZ | flagC, pc: pc(2)}, wantCycles: 2},
		{name: "when CPX less, set N", prog: []byte{0xE0, 0x10}, setup: func(c *cpu, _ *fakeCPUBus) { c.x = 0x0F }, want: cpuRegs{x: 0x0F, p: p0 | flagN, pc: pc(2)}, wantCycles: 2},
		{name: "when CPY greater, set C", prog: []byte{0xC0, 0x10}, setup: func(c *cpu, _ *fakeCPUBus) { c.y = 0x11 }, want: cpuRegs{y: 0x11, p: p0 | flagC, pc: pc(2)}, wantCycles: 2},
		{name: "when BIT, take N and V from memory", prog: []byte{0x24, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.a = 0x01; b.mem[0x10] = 0xC0 }, want: cpuRegs{a: 0x01, p: p0 | flagN | flagV | flagZ, pc: pc(2)}, wantCycles: 3},
		// シフト・回転
		{name: "when ASL accumulator, shift out to C", prog: []byte{0x0A}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x81 }, want: cpuRegs{a: 0x02, p: p0 | flagC, pc: pc(1)}, wantCycles: 2},
		{name: "when ASL zero page, write back", prog: []byte{0x06, 0x10}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x10] = 0x40 }, want: cpuRegs{p: p0 | flagN, pc: pc(2)}, wantMem: map[uint16]byte{0x10: 0x80}, wantCycles: 5},
		{name: "when LSR accumulator, shift out to C", prog: []byte{0x4A}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x01 }, want: cpuRegs{p: p0 | flagC | flagZ, pc: pc(1)}, wantCycles: 2},
		{name: "when ROL with carry, rotate carry in", prog: []byte{0x2A}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x80; c.p |= flagC }, want: cpuRegs{a: 0x01, p: p0 | flagC, pc: pc(1)}, wantCycles: 2},
		{name: "when ROR absolute with carry, rotate carry in", prog: []byte{0x6E, 0x00, 0x02}, setup: func(c *cpu, b *fakeCPUBus) { c.p |= flagC; b.mem[0x0200] = 0x02 }, want: cpuRegs{p: p0 | flagN, pc: pc(3)}, wantMem: map[uint16]byte{0x0200: 0x81}, wantCycles: 6},
		// 増減
		{name: "when INC absolute, read, increment and write", prog: []byte{0xEE, 0x00, 0x02}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x0200] = 0x01 }, want: cpuRegs{p: p0, pc: pc(3)}, wantMem: map[uint16]byte{0x0200: 0x02}, wantCycles: 6},
		{name: "when INC zero page, add 1", prog: []byte{0xE6, 0x10}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x10] = 0xFF }, want: cpuRegs{p: p0 | flagZ, pc: pc(2)}, wantMem: map[uint16]byte{0x10: 0x00}, wantCycles: 5},
		{name: "when DEC absolute, subtract 1", prog: []byte{0xCE, 0x00, 0x02}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x0200] = 0x00 }, want: cpuRegs{p: p0 | flagN, pc: pc(3)}, wantMem: map[uint16]byte{0x0200: 0xFF}, wantCycles: 6},
		{name: "when INX, wrap to 0", prog: []byte{0xE8}, setup: func(c *cpu, _ *fakeCPUBus) { c.x = 0xFF }, want: cpuRegs{p: p0 | flagZ, pc: pc(1)}, wantCycles: 2},
		{name: "when DEX, wrap to FF", prog: []byte{0xCA}, want: cpuRegs{x: 0xFF, p: p0 | flagN, pc: pc(1)}, wantCycles: 2},
		{name: "when INY, add 1", prog: []byte{0xC8}, want: cpuRegs{y: 0x01, p: p0, pc: pc(1)}, wantCycles: 2},
		{name: "when DEY, subtract 1", prog: []byte{0x88}, setup: func(c *cpu, _ *fakeCPUBus) { c.y = 0x02 }, want: cpuRegs{y: 0x01, p: p0, pc: pc(1)}, wantCycles: 2},
		// フラグ
		{name: "when SEC, set C", prog: []byte{0x38}, want: cpuRegs{p: p0 | flagC, pc: pc(1)}, wantCycles: 2},
		{name: "when CLC, clear C", prog: []byte{0x18}, setup: func(c *cpu, _ *fakeCPUBus) { c.p |= flagC }, want: cpuRegs{p: p0, pc: pc(1)}, wantCycles: 2},
		{name: "when CLI, clear I", prog: []byte{0x58}, want: cpuRegs{p: flagR, pc: pc(1)}, wantCycles: 2},
		{name: "when SEI, set I", prog: []byte{0x78}, setup: func(c *cpu, _ *fakeCPUBus) { c.p = flagR }, want: cpuRegs{p: p0, pc: pc(1)}, wantCycles: 2},
		{name: "when SED, set D", prog: []byte{0xF8}, want: cpuRegs{p: p0 | flagD, pc: pc(1)}, wantCycles: 2},
		{name: "when CLD, clear D", prog: []byte{0xD8}, setup: func(c *cpu, _ *fakeCPUBus) { c.p |= flagD }, want: cpuRegs{p: p0, pc: pc(1)}, wantCycles: 2},
		{name: "when CLV, clear V", prog: []byte{0xB8}, setup: func(c *cpu, _ *fakeCPUBus) { c.p |= flagV }, want: cpuRegs{p: p0, pc: pc(1)}, wantCycles: 2},
		// 転送
		{name: "when TAX, copy A to X", prog: []byte{0xAA}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x80 }, want: cpuRegs{a: 0x80, x: 0x80, p: p0 | flagN, pc: pc(1)}, wantCycles: 2},
		{name: "when TXA, copy X to A", prog: []byte{0x8A}, setup: func(c *cpu, _ *fakeCPUBus) { c.x = 0x01 }, want: cpuRegs{a: 0x01, x: 0x01, p: p0, pc: pc(1)}, wantCycles: 2},
		{name: "when TAY, copy A to Y", prog: []byte{0xA8}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x01 }, want: cpuRegs{a: 0x01, y: 0x01, p: p0, pc: pc(1)}, wantCycles: 2},
		{name: "when TYA, copy Y to A", prog: []byte{0x98}, want: cpuRegs{p: p0 | flagZ, pc: pc(1)}, wantCycles: 2},
		{name: "when TSX, copy S to X", prog: []byte{0xBA}, want: cpuRegs{x: 0xFD, p: p0 | flagN, pc: pc(1)}, wantCycles: 2},
		{name: "when TXS, copy X to S without flags", prog: []byte{0x9A}, setup: func(c *cpu, _ *fakeCPUBus) { c.x = 0x00 }, wantS: true, want: cpuRegs{s: 0x00, p: p0, pc: pc(1)}, wantCycles: 2},
		// スタック
		{name: "when PHA, push A", prog: []byte{0x48}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x12 }, wantS: true, want: cpuRegs{a: 0x12, s: 0xFC, p: p0, pc: pc(1)}, wantMem: map[uint16]byte{0x01FD: 0x12}, wantCycles: 3},
		{name: "when PLA, pull A", prog: []byte{0x68}, setup: func(c *cpu, b *fakeCPUBus) { c.s = 0xFC; b.mem[0x01FD] = 0x00 }, want: cpuRegs{p: p0 | flagZ, pc: pc(1)}, wantCycles: 4},
		{name: "when PHP, push P with B set", prog: []byte{0x08}, wantS: true, want: cpuRegs{s: 0xFC, p: p0, pc: pc(1)}, wantMem: map[uint16]byte{0x01FD: p0 | flagB}, wantCycles: 3},
		{name: "when PLP, ignore B and keep bit 5", prog: []byte{0x28}, setup: func(c *cpu, b *fakeCPUBus) { c.s = 0xFC; b.mem[0x01FD] = 0xCF }, want: cpuRegs{p: 0xEF, pc: pc(1)}, wantCycles: 4},
		// 分岐・ジャンプ
		{name: "when BCC not taken, go next", prog: []byte{0x90, 0x10}, setup: func(c *cpu, _ *fakeCPUBus) { c.p |= flagC }, want: cpuRegs{p: p0 | flagC, pc: pc(2)}, wantCycles: 2},
		{name: "when BCC taken, add 1 cycle", prog: []byte{0x90, 0x10}, want: cpuRegs{p: p0, pc: pc(0x12)}, wantCycles: 3},
		{name: "when BCS taken backward, jump back", prog: []byte{0xB0, 0xFE}, setup: func(c *cpu, _ *fakeCPUBus) { c.p |= flagC }, want: cpuRegs{p: p0 | flagC, pc: pc(0)}, wantCycles: 3},
		{name: "when BEQ taken across page, add 2 cycles", prog: []byte{0xF0, 0x80}, setup: func(c *cpu, _ *fakeCPUBus) { c.p |= flagZ }, want: cpuRegs{p: p0 | flagZ, pc: pc(2) - 0x80}, wantCycles: 4},
		{name: "when BNE taken across page, add 2 cycles", prog: []byte{0xD0, 0x80}, want: cpuRegs{p: p0, pc: pc(2) - 0x80}, wantCycles: 4},
		{name: "when BVC taken, jump", prog: []byte{0x50, 0x02}, want: cpuRegs{p: p0, pc: pc(4)}, wantCycles: 3},
		{name: "when BVS not taken, go next", prog: []byte{0x70, 0x02}, want: cpuRegs{p: p0, pc: pc(2)}, wantCycles: 2},
		{name: "when BPL taken, jump", prog: []byte{0x10, 0x02}, want: cpuRegs{p: p0, pc: pc(4)}, wantCycles: 3},
		{name: "when BMI taken, jump", prog: []byte{0x30, 0x02}, setup: func(c *cpu, _ *fakeCPUBus) { c.p |= flagN }, want: cpuRegs{p: p0 | flagN, pc: pc(4)}, wantCycles: 3},
		{name: "when JMP absolute, jump", prog: []byte{0x4C, 0x34, 0x12}, want: cpuRegs{p: p0, pc: 0x1234}, wantCycles: 3},
		{name: "when JMP indirect at page end, read high byte from page start", prog: []byte{0x6C, 0xFF, 0x02}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x02FF] = 0x34; b.mem[0x0200] = 0x12; b.mem[0x0300] = 0x56 }, want: cpuRegs{p: p0, pc: 0x1234}, wantCycles: 5},
		{name: "when JSR runs in the stack page, read the high byte after pushing the return address", prog: []byte{0xEA}, setup: func(c *cpu, b *fakeCPUBus) {
			c.pc = 0x01FC
			c.s = 0xFF
			copy(b.mem[0x01FC:], []byte{0x20, 0x34, 0x12})
		}, wantS: true, want: cpuRegs{s: 0xFD, p: p0, pc: 0xFE34}, wantMem: map[uint16]byte{0x01FF: 0x01, 0x01FE: 0xFE}, wantCycles: 6},
		{name: "when JSR, push return address minus 1", prog: []byte{0x20, 0x34, 0x12}, wantS: true, want: cpuRegs{s: 0xFB, p: p0, pc: 0x1234}, wantMem: map[uint16]byte{0x01FD: 0x80, 0x01FC: 0x02}, wantCycles: 6},
		{name: "when RTS, return to pulled address plus 1", prog: []byte{0x60}, setup: func(c *cpu, b *fakeCPUBus) { c.s = 0xFB; b.mem[0x01FC] = 0x33; b.mem[0x01FD] = 0x12 }, want: cpuRegs{p: p0, pc: 0x1234}, wantCycles: 6},
		{name: "when BRK, push PC+2 and P with B and jump to IRQ vector", prog: []byte{0x00, 0xEA}, setup: func(c *cpu, b *fakeCPUBus) { c.p = flagR; b.mem[vectorIRQ] = 0x00; b.mem[vectorIRQ+1] = 0x90 }, wantS: true, want: cpuRegs{s: 0xFA, p: p0, pc: 0x9000}, wantMem: map[uint16]byte{0x01FD: 0x80, 0x01FC: 0x02, 0x01FB: flagR | flagB}, wantCycles: 7},
		{name: "when RTI, pull P ignoring B and bit 5, and PC", prog: []byte{0x40}, setup: func(c *cpu, b *fakeCPUBus) {
			c.s = 0xFA
			b.mem[0x01FB] = 0xD3
			b.mem[0x01FC] = 0x34
			b.mem[0x01FD] = 0x12
		}, want: cpuRegs{p: 0xE3, pc: 0x1234}, wantCycles: 6},
		{name: "when PHP, push P with B and bit 5 set even if bit 5 of P is clear", prog: []byte{0x08}, setup: func(c *cpu, _ *fakeCPUBus) { c.p = flagC }, wantS: true, want: cpuRegs{s: 0xFC, p: flagC, pc: pc(1)}, wantMem: map[uint16]byte{0x01FD: flagC | flagB | flagR}, wantCycles: 3},
		{name: "when NOP, only advance PC", prog: []byte{0xEA}, want: cpuRegs{p: p0, pc: pc(1)}, wantCycles: 2},
		// DMA などで止まったサイクル
		{name: "when bus stalls, add stall cycles", prog: []byte{0xEA}, setup: func(_ *cpu, b *fakeCPUBus) { b.stall = 513 }, want: cpuRegs{p: p0, pc: pc(1)}, wantCycles: 515},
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

func TestCPUInterrupts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		act        func(c *cpu)
		wantPC     uint16
		wantS      byte
		wantPushed byte // スタックに積んだ P（積まなければ 0）
		wantCycles int
	}{
		{
			name:       "when NMI rises, jump to NMI vector and push P without B",
			act:        func(c *cpu) { c.receiveNMI(true) },
			wantPC:     0x9100,
			wantS:      0xFA,
			wantPushed: flagR | flagI,
			wantCycles: interruptCycles,
		},
		{
			name:       "when NMI and IRQ come together, take NMI first",
			act:        func(c *cpu) { c.p = flagR; c.receiveIRQ(true); c.receiveNMI(true) },
			wantPC:     0x9100,
			wantS:      0xFA,
			wantPushed: flagR,
			wantCycles: interruptCycles,
		},
		{
			name:       "when NMI stays high, do not interrupt again",
			act:        func(c *cpu) { c.nmiLine = true; c.receiveNMI(true) },
			wantPC:     testProgramStart + 2,
			wantS:      0xFD,
			wantCycles: 2,
		},
		{
			name:       "when IRQ is high and I is set, ignore it",
			act:        func(c *cpu) { c.receiveIRQ(true) },
			wantPC:     testProgramStart + 2,
			wantS:      0xFD,
			wantCycles: 2,
		},
		{
			name:       "when IRQ is high and I is clear, jump to IRQ vector",
			act:        func(c *cpu) { c.p = flagR | flagB; c.receiveIRQ(true) },
			wantPC:     0x9200,
			wantS:      0xFA,
			wantPushed: flagR,
			wantCycles: interruptCycles,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// 線が変わったあとの命令（NOP）の中で割り込みを判定し、その次の step で受け付ける
			c, bus := newTestCPU(t, []byte{0xEA, 0xEA})
			bus.mem[vectorNMI+1] = 0x91
			bus.mem[vectorIRQ+1] = 0x92
			tt.act(c)
			c.step()
			cycles := c.step()
			if c.pc != tt.wantPC || c.s != tt.wantS {
				t.Errorf("wrong pc or s\nwant:%#04x %#02x\ngot :%#04x %#02x", tt.wantPC, tt.wantS, c.pc, c.s)
			}
			if cycles != tt.wantCycles {
				t.Errorf("wrong cycles\nwant:%d\ngot :%d", tt.wantCycles, cycles)
			}
			if got := bus.mem[0x01FB]; got != tt.wantPushed {
				t.Errorf("wrong pushed p\nwant:%#02x\ngot :%#02x", tt.wantPushed, got)
			}
			if tt.wantPushed != 0 {
				if c.p&flagI == 0 {
					t.Errorf("wrong i flag\nwant:set\ngot :clear")
				}
			}
		})
	}
}

func TestCPUBusReads(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		prog      []byte
		setup     func(c *cpu, b *fakeCPUBus)
		wantReads []uint16 // オペコードとオペランドを読んだあとの読み出し
	}{
		{name: "when NOP absolute, read the operand address", prog: []byte{0x0C, 0x02, 0x20}, wantReads: []uint16{0x2002}},
		{name: "when NOP zero page X, read the operand address", prog: []byte{0x14, 0x10}, setup: func(c *cpu, _ *fakeCPUBus) { c.x = 0x01 }, wantReads: []uint16{0x0010, 0x0011}},
		{name: "when INC absolute, read the address through the bus", prog: []byte{0xEE, 0x02, 0x20}, wantReads: []uint16{0x2002}},
		{name: "when DEC absolute, read the address through the bus", prog: []byte{0xCE, 0x02, 0x20}, wantReads: []uint16{0x2002}},
		{name: "when DCP absolute, read the address through the bus", prog: []byte{0xCF, 0x02, 0x20}, wantReads: []uint16{0x2002}},
		{name: "when LDA (zp),Y, read the pointer low byte first", prog: []byte{0xB1, 0x10}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x11] = 0x03 }, wantReads: []uint16{0x0010, 0x0011, 0x0300}},
		{name: "when LDA absolute X does not cross page, read only the target", prog: []byte{0xBD, 0xF2, 0x20}, setup: func(c *cpu, _ *fakeCPUBus) { c.x = 0x01 }, wantReads: []uint16{0x20F3}},
		{name: "when LDA absolute X crosses page, read the address in the old page first", prog: []byte{0xBD, 0xF2, 0x20}, setup: func(c *cpu, _ *fakeCPUBus) { c.x = 0x10 }, wantReads: []uint16{0x2002, 0x2102}},
		{name: "when LDA (zp),Y crosses page, read the address in the old page first", prog: []byte{0xB1, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.y = 0x3E; b.mem[0x10] = 0xF0; b.mem[0x11] = 0x3F }, wantReads: []uint16{0x0010, 0x0011, 0x3F2E, 0x402E}},
		{name: "when LDA absolute Y crosses page, read the address in the old page first", prog: []byte{0xB9, 0xF2, 0x20}, setup: func(c *cpu, _ *fakeCPUBus) { c.y = 0x10 }, wantReads: []uint16{0x2002, 0x2102}},
		{name: "when STA absolute Y does not cross page, read the target before writing", prog: []byte{0x99, 0x02, 0x20}, wantReads: []uint16{0x2002}},
		{name: "when STA (zp),Y crosses page, read the address in the old page only", prog: []byte{0x91, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.y = 0x3E; b.mem[0x10] = 0xF0; b.mem[0x11] = 0x3F }, wantReads: []uint16{0x0010, 0x0011, 0x3F2E}},
		{name: "when INC absolute X crosses page, read the old page and then the target", prog: []byte{0xFE, 0xF2, 0x20}, setup: func(c *cpu, _ *fakeCPUBus) { c.x = 0x10 }, wantReads: []uint16{0x2002, 0x2102}},
		{name: "when STA absolute X does not cross page, read the target before writing", prog: []byte{0x9D, 0x02, 0x20}, wantReads: []uint16{0x2002}},
		{name: "when STA absolute X crosses page, read the address in the old page only", prog: []byte{0x9D, 0xF2, 0x20}, setup: func(c *cpu, _ *fakeCPUBus) { c.x = 0x10 }, wantReads: []uint16{0x2002}},
		{name: "when STA (zp),Y does not cross page, read the target before writing", prog: []byte{0x91, 0x10}, setup: func(c *cpu, b *fakeCPUBus) { c.y = 0x01; b.mem[0x11] = 0x20 }, wantReads: []uint16{0x0010, 0x0011, 0x2001}},
		{name: "when STA absolute, do not read the target", prog: []byte{0x8D, 0x02, 0x20}, wantReads: []uint16{}},
		{name: "when INC absolute X does not cross page, read the target twice", prog: []byte{0xFE, 0x02, 0x20}, wantReads: []uint16{0x2002, 0x2002}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, bus := newTestCPU(t, tt.prog)
			if tt.setup != nil {
				tt.setup(c, bus)
			}
			bus.reads = nil
			c.step()
			got := bus.reads[len(tt.prog):]
			if !slices.Equal(got, tt.wantReads) {
				t.Errorf("wrong reads\nwant:%#04x\ngot :%#04x", tt.wantReads, got)
			}
		})
	}
}

func TestCPUBusWrites(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		prog       []byte
		setup      func(c *cpu, b *fakeCPUBus)
		wantWrites []busAccess
	}{
		{name: "when INC, write the old value back before the new value", prog: []byte{0xEE, 0x00, 0x02}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x0200] = 0x41 }, wantWrites: []busAccess{{0x0200, 0x41}, {0x0200, 0x42}}},
		{name: "when ASL zero page, write the old value back before the new value", prog: []byte{0x06, 0x10}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x10] = 0x41 }, wantWrites: []busAccess{{0x0010, 0x41}, {0x0010, 0x82}}},
		{name: "when DCP, write the old value back before the new value", prog: []byte{0xC7, 0x10}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x10] = 0x41 }, wantWrites: []busAccess{{0x0010, 0x41}, {0x0010, 0x40}}},
		{name: "when LSR, write the old value back before the new value", prog: []byte{0x46, 0x10}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x10] = 0x42 }, wantWrites: []busAccess{{0x0010, 0x42}, {0x0010, 0x21}}},
		{name: "when ROL, write the old value back before the new value", prog: []byte{0x26, 0x10}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x10] = 0x41 }, wantWrites: []busAccess{{0x0010, 0x41}, {0x0010, 0x82}}},
		{name: "when ROR, write the old value back before the new value", prog: []byte{0x66, 0x10}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x10] = 0x42 }, wantWrites: []busAccess{{0x0010, 0x42}, {0x0010, 0x21}}},
		{name: "when DEC, write the old value back before the new value", prog: []byte{0xC6, 0x10}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x10] = 0x41 }, wantWrites: []busAccess{{0x0010, 0x41}, {0x0010, 0x40}}},
		{name: "when SLO, write the old value back before the new value", prog: []byte{0x07, 0x10}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x10] = 0x41 }, wantWrites: []busAccess{{0x0010, 0x41}, {0x0010, 0x82}}},
		{name: "when RLA, write the old value back before the new value", prog: []byte{0x27, 0x10}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x10] = 0x41 }, wantWrites: []busAccess{{0x0010, 0x41}, {0x0010, 0x82}}},
		{name: "when SRE, write the old value back before the new value", prog: []byte{0x47, 0x10}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x10] = 0x42 }, wantWrites: []busAccess{{0x0010, 0x42}, {0x0010, 0x21}}},
		{name: "when RRA, write the old value back before the new value", prog: []byte{0x67, 0x10}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x10] = 0x42 }, wantWrites: []busAccess{{0x0010, 0x42}, {0x0010, 0x21}}},
		{name: "when ISC, write the old value back before the new value", prog: []byte{0xE7, 0x10}, setup: func(_ *cpu, b *fakeCPUBus) { b.mem[0x10] = 0x41 }, wantWrites: []busAccess{{0x0010, 0x41}, {0x0010, 0x42}}},
		{name: "when ASL accumulator, do not write memory", prog: []byte{0x0A}, wantWrites: nil},
		{name: "when STA, write once", prog: []byte{0x85, 0x10}, setup: func(c *cpu, _ *fakeCPUBus) { c.a = 0x55 }, wantWrites: []busAccess{{0x0010, 0x55}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, bus := newTestCPU(t, tt.prog)
			if tt.setup != nil {
				tt.setup(c, bus)
			}
			bus.writes = nil
			c.step()
			if !slices.Equal(bus.writes, tt.wantWrites) {
				t.Errorf("wrong writes\nwant:%#v\ngot :%#v", tt.wantWrites, bus.writes)
			}
		})
	}
}

func TestCPUInterruptPollTiming(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		prog   []byte
		setup  func(c *cpu, b *fakeCPUBus)
		act    func(c *cpu) // 1 回目の step のあと
		steps  int          // act のあとに進める step の回数
		wantPC uint16
	}{
		{
			name:   "when CLI clears I with IRQ high, run one more instruction before IRQ",
			prog:   []byte{0x58, 0xEA, 0xEA},
			setup:  func(c *cpu, _ *fakeCPUBus) { c.receiveIRQ(true) },
			steps:  1,
			wantPC: testProgramStart + 2,
		},
		{
			name:   "when CLI clears I with IRQ high, take IRQ after the next instruction",
			prog:   []byte{0x58, 0xEA, 0xEA},
			setup:  func(c *cpu, _ *fakeCPUBus) { c.receiveIRQ(true) },
			steps:  2,
			wantPC: 0x9200,
		},
		{
			name:   "when SEI sets I with IRQ high, still take IRQ right after it",
			prog:   []byte{0x78, 0xEA},
			setup:  func(c *cpu, _ *fakeCPUBus) { c.p = flagR; c.receiveIRQ(true) },
			steps:  1,
			wantPC: 0x9200,
		},
		{
			name: "when PLP clears I with IRQ high, run one more instruction before IRQ",
			prog: []byte{0x28, 0xEA, 0xEA},
			setup: func(c *cpu, b *fakeCPUBus) {
				c.s = 0xFC
				b.mem[0x01FD] = flagR
				c.receiveIRQ(true)
			},
			steps:  1,
			wantPC: testProgramStart + 2,
		},
		{
			name: "when RTI clears I with IRQ high, take IRQ right after it",
			prog: []byte{0x40},
			setup: func(c *cpu, b *fakeCPUBus) {
				c.s = 0xFA
				b.mem[0x01FB] = flagR
				b.mem[0x01FC] = 0x00
				b.mem[0x01FD] = 0x88
				c.receiveIRQ(true)
			},
			steps:  1,
			wantPC: 0x9200,
		},
		{
			name:   "when STP has stopped the CPU, ignore NMI",
			prog:   []byte{0x02, 0xEA},
			act:    func(c *cpu) { c.receiveNMI(true) },
			steps:  2,
			wantPC: testProgramStart + 1,
		},
		{
			name:   "when STP has stopped the CPU, ignore IRQ even if I is clear",
			prog:   []byte{0x02, 0xEA},
			setup:  func(c *cpu, _ *fakeCPUBus) { c.p = flagR },
			act:    func(c *cpu) { c.receiveIRQ(true) },
			steps:  2,
			wantPC: testProgramStart + 1,
		},
		{
			// RESET でベクタ（STP の位置）から始め直し、もう一度 STP を実行して PC が 1 進む
			name:   "when STP has stopped the CPU and RESET comes, run again from reset vector",
			prog:   []byte{0x02, 0xEA},
			act:    func(c *cpu) { c.shouldReset = true },
			steps:  2,
			wantPC: testProgramStart + 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, bus := newTestCPU(t, tt.prog)
			bus.mem[vectorNMI+1] = 0x91
			bus.mem[vectorIRQ+1] = 0x92
			if tt.setup != nil {
				tt.setup(c, bus)
			}
			c.step()
			if tt.act != nil {
				tt.act(c)
			}
			for range tt.steps {
				c.step()
			}
			if c.pc != tt.wantPC {
				t.Errorf("wrong pc\nwant:%#04x\ngot :%#04x", tt.wantPC, c.pc)
			}
		})
	}
}

func TestCPUReset(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		setup  func(c *cpu)
		wantPC uint16
	}{
		{name: "when no reset pc, start from reset vector", setup: func(_ *cpu) {}, wantPC: 0x8123},
		{name: "when reset pc is set, start from it", setup: func(c *cpu) { c.resetPC, c.hasResetPC = 0xC000, true }, wantPC: 0xC000},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			bus := &fakeCPUBus{}
			bus.mem[vectorReset] = 0x23
			bus.mem[vectorReset+1] = 0x81
			c := newCPU(bus)
			tt.setup(c)
			cycles := c.step()
			if c.pc != tt.wantPC || cycles != interruptCycles || c.p != flagR|flagI || c.s != 0xFD {
				t.Errorf("wrong state after reset\nwant:pc=%#04x cycles=%d p=%#02x s=0xfd\ngot :pc=%#04x cycles=%d p=%#02x s=%#02x", tt.wantPC, interruptCycles, flagR|flagI, c.pc, cycles, c.p, c.s)
			}
		})
	}
}

func TestCPUTrace(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		prog  []byte
		setup func(c *cpu, b *fakeCPUBus)
		want  string
	}{
		{
			name: "when JMP absolute, print address",
			prog: []byte{0x4C, 0xF5, 0xC5},
			want: "8000  4C F5 C5  JMP $C5F5                       A:00 X:00 Y:00 P:24 SP:FD PPU:  0,  0 CYC:0",
		},
		{
			name:  "when STX zero page, print value before write",
			prog:  []byte{0x86, 0x00},
			setup: func(c *cpu, b *fakeCPUBus) { c.x = 0x01; b.mem[0x00] = 0x05 },
			want:  "8000  86 00     STX $00 = 05                    A:00 X:01 Y:00 P:24 SP:FD PPU:  0,  0 CYC:0",
		},
		{
			name: "when LDA immediate, print value",
			prog: []byte{0xA9, 0x10},
			want: "8000  A9 10     LDA #$10                        A:00 X:00 Y:00 P:24 SP:FD PPU:  0,  0 CYC:0",
		},
		{
			name:  "when LDA (zp),Y, print pointer and address",
			prog:  []byte{0xB1, 0x89},
			setup: func(c *cpu, b *fakeCPUBus) { c.y = 0x34; b.mem[0x89] = 0x00; b.mem[0x8A] = 0x03; b.mem[0x0334] = 0x89 },
			want:  "8000  B1 89     LDA ($89),Y = 0300 @ 0334 = 89  A:00 X:00 Y:34 P:24 SP:FD PPU:  0,  0 CYC:0",
		},
		{
			name: "when LSR accumulator, print A",
			prog: []byte{0x4A},
			want: "8000  4A        LSR A                           A:00 X:00 Y:00 P:24 SP:FD PPU:  0,  0 CYC:0",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, bus := newTestCPU(t, tt.prog)
			if tt.setup != nil {
				tt.setup(c, bus)
			}
			c.trace = &cpuTrace{}
			c.step()
			if got := c.trace.String(); got != tt.want {
				t.Errorf("wrong trace\nwant:%s\ngot :%s", tt.want, got)
			}
		})
	}
}

func TestCPUBusAccessPerCycle(t *testing.T) {
	t.Parallel()

	// どの命令も、バスの読み書きの回数がかかったサイクル数と同じになる（何もしないサイクルもダミーの読み書きをするため）。
	// バスは読み書きのたびに PPU・APU を 1 サイクル進めるので、ここがずれると命令の中のサイクルの位置がずれる。
	// STP は止まったあとバスに触らずに進めるので除く
	tests := []struct {
		name  string
		index byte // X・Y の値。$FF ならインデックスを足すとページをまたぐ
		p     byte
	}{
		{name: "when index does not cross page and flags are clear, access the bus once per cycle", index: 0x00, p: flagR},
		{name: "when index crosses page and flags are set, access the bus once per cycle", index: 0xFF, p: 0xFF},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			for code := range 256 {
				if opcodes[code].mnemonic == "STP" {
					continue
				}
				// オペランドは $80FF（絶対）と $FF（ゼロページ・間接）。($FF),Y の指す先も $80FF にする
				c, b := newTestCPU(t, []byte{byte(code), 0xFF, 0x80})
				b.mem[0x00FF] = 0xFF
				b.mem[0x0000] = 0x80
				c.x, c.y, c.p = tt.index, tt.index, tt.p
				b.reads, b.writes = nil, nil
				cycles := c.step()
				if got := len(b.reads) + len(b.writes); got != cycles || b.idles != 0 {
					t.Errorf("wrong bus access count at %#02x %v\nwant:%d accesses, 0 idles\ngot :%d accesses, %d idles", code, opcodes[code].mnemonic, cycles, got, b.idles)
				}
			}
		})
	}
}

func TestCPUCycleAccesses(t *testing.T) {
	t.Parallel()

	// 分岐・割り込み・RESET・止まっている CPU・DMA で止まるサイクルで、バスの読み書きと idle の回数を見る
	tests := []struct {
		name      string
		prog      []byte
		setup     func(c *cpu, b *fakeCPUBus)
		wantReads []uint16
		wantIdles int
		want      int
	}{
		{name: "when branch is not taken, read opcode and operand", prog: []byte{0xF0, 0x10}, setup: func(c *cpu, _ *fakeCPUBus) { c.p = flagR }, wantReads: []uint16{0x8000, 0x8001}, want: 2},
		{name: "when branch is taken, read the next opcode", prog: []byte{0xF0, 0x10}, setup: func(c *cpu, _ *fakeCPUBus) { c.p = flagR | flagZ }, wantReads: []uint16{0x8000, 0x8001, 0x8002}, want: 3},
		{name: "when branch is taken across a page, also read the address before fixing the high byte", prog: []byte{0xF0, 0x80}, setup: func(c *cpu, _ *fakeCPUBus) { c.p = flagR | flagZ }, wantReads: []uint16{0x8000, 0x8001, 0x8002, 0x8082}, want: 4},
		{name: "when ($nn,X), read the pointer before adding X", prog: []byte{0xA1, 0x10}, setup: func(c *cpu, _ *fakeCPUBus) { c.x = 0x02 }, wantReads: []uint16{0x8000, 0x8001, 0x0010, 0x0012, 0x0013, 0x0000}, want: 6},
		{name: "when LDX $nn,Y, read the address before adding Y", prog: []byte{0xB6, 0x10}, setup: func(c *cpu, _ *fakeCPUBus) { c.y = 0x02 }, wantReads: []uint16{0x8000, 0x8001, 0x0010, 0x0012}, want: 4},
		{
			name: "when NMI is taken, read PC twice and the vector",
			prog: []byte{0xEA},
			setup: func(c *cpu, _ *fakeCPUBus) {
				c.receiveNMI(true)
				c.pending = interruptPoll{nmi: true}
			},
			wantReads: []uint16{0x8000, 0x8000, vectorNMI, vectorNMI + 1},
			want:      interruptCycles,
		},
		{
			name: "when IRQ is taken, read PC twice and the vector",
			prog: []byte{0xEA},
			setup: func(c *cpu, _ *fakeCPUBus) {
				c.p = flagR
				c.receiveIRQ(true)
				c.pending = interruptPoll{irq: true}
			},
			wantReads: []uint16{0x8000, 0x8000, vectorIRQ, vectorIRQ + 1},
			want:      interruptCycles,
		},
		{
			name:      "when reset, read PC twice, the stack three times and the vector",
			prog:      []byte{0xEA},
			setup:     func(c *cpu, _ *fakeCPUBus) { c.shouldReset = true },
			wantReads: []uint16{0x8000, 0x8000, 0x0100, 0x01FF, 0x01FE, vectorReset, vectorReset + 1},
			want:      interruptCycles,
		},
		{name: "when jammed, take one idle cycle", prog: []byte{0x02}, setup: func(c *cpu, _ *fakeCPUBus) { c.jammed = true }, wantIdles: 1, want: 1},
		{name: "when DMA stalls the CPU, take the stall as idle cycles after the instruction", prog: []byte{0xEA}, setup: func(_ *cpu, b *fakeCPUBus) { b.stall = 3 }, wantReads: []uint16{0x8000, 0x8001}, wantIdles: 3, want: 2 + 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, b := newTestCPU(t, tt.prog)
			tt.setup(c, b)
			b.reads, b.writes = nil, nil
			got := c.step()
			checkEqual(t, "cycles", tt.want, got)
			checkEqual(t, "idles", tt.wantIdles, b.idles)
			if tt.wantReads != nil && !slices.Equal(b.reads, tt.wantReads) {
				t.Errorf("wrong reads\nwant:%#04x\ngot :%#04x", tt.wantReads, b.reads)
			}
		})
	}
}

func TestCPUInterruptPollCycle(t *testing.T) {
	t.Parallel()

	// 命令の途中のサイクル（raiseAt 回目の読み書き）で割り込みの線を上げ、2 回 step したあとの PC と積んだ P を見る。
	// 最後から 2 番目のサイクルまでに上がれば命令のすぐあとで受け付け、最後のサイクルなら次の命令のあとになる
	tests := []struct {
		name       string
		prog       []byte
		p          byte
		irq        bool // 上げるのは IRQ（false なら NMI）
		raiseAt    int
		wantPC     uint16
		wantPushed byte // スタックに積んだ P（$01FB。積まなければ 0）
	}{
		{name: "when NMI rises in the second-to-last cycle, take it right after the instruction", prog: []byte{0xAD, 0x00, 0x03, 0xEA}, raiseAt: 3, wantPC: 0x9100, wantPushed: flagR | flagI | flagZ},
		{name: "when NMI rises in the last cycle, run one more instruction before it", prog: []byte{0xAD, 0x00, 0x03, 0xEA}, raiseAt: 4, wantPC: testProgramStart + 4},
		{name: "when IRQ rises in the first cycle of a taken branch, take it right after the branch", prog: []byte{0xF0, 0x00, 0xEA}, p: flagR | flagZ, irq: true, raiseAt: 1, wantPC: 0x9200, wantPushed: flagR | flagZ},
		{name: "when IRQ rises in the second cycle of a taken branch, run one more instruction before it", prog: []byte{0xF0, 0x00, 0xEA}, p: flagR | flagZ, irq: true, raiseAt: 2, wantPC: testProgramStart + 3},
		{name: "when IRQ rises in the second cycle of a branch not taken, take it right after the branch", prog: []byte{0xF0, 0x00, 0xEA}, p: flagR, irq: true, raiseAt: 1, wantPC: 0x9200, wantPushed: flagR},
		{name: "when IRQ rises before fixing the high byte of a branch across a page, take it right after the branch", prog: []byte{0xF0, 0xFC}, p: flagR | flagZ, irq: true, raiseAt: 3, wantPC: 0x9200, wantPushed: flagR | flagZ},
		{name: "when NMI rises while BRK pushes PC, BRK jumps to NMI vector with B set", prog: []byte{0x00, 0x00}, raiseAt: 4, wantPC: 0x9101, wantPushed: flagR | flagB | flagI},
		{name: "when NMI rises after BRK pushed PC, BRK jumps to IRQ vector and NMI waits one instruction", prog: []byte{0x00, 0x00}, raiseAt: 5, wantPC: 0x9201, wantPushed: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, b := newTestCPU(t, tt.prog)
			// ハンドラは NOP（2 回目の step で 1 命令進む）
			b.mem[vectorNMI+1], b.mem[0x9100] = 0x91, 0xEA
			b.mem[vectorIRQ+1], b.mem[0x9200] = 0x92, 0xEA
			c.p = tt.p
			if tt.p == 0 {
				c.p = flagR | flagI
			}
			b.reads, b.writes = nil, nil
			b.raiseAt = tt.raiseAt
			b.raise = func() {
				if tt.irq {
					c.receiveIRQ(true)
				} else {
					c.receiveNMI(true)
				}
			}
			c.step()
			b.raiseAt = 0
			c.step()
			checkEqual(t, "PC", tt.wantPC, c.pc)
			if tt.wantPushed != 0 {
				checkEqual(t, "pushed P", tt.wantPushed, b.mem[0x01FB])
			}
		})
	}
}

func TestCPUInterruptHijackIRQ(t *testing.T) {
	t.Parallel()

	// IRQ を受け付けている途中で NMI が上がったとき。NOP のあと IRQ の 7 サイクルに入り、PC の下位を積むサイクル（4 サイクル目、通しで 6 回目の読み書き）までに
	// NMI を見つければ NMI のベクタを読む
	tests := []struct {
		name    string
		raiseAt int
		wantPC  uint16
	}{
		{name: "when NMI rises by the cycle pushing PCL, IRQ jumps to NMI vector", raiseAt: 6, wantPC: 0x9100},
		{name: "when NMI rises in the cycle pushing P, IRQ jumps to IRQ vector", raiseAt: 7, wantPC: 0x9200},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, b := newTestCPU(t, []byte{0xEA, 0xEA})
			b.mem[vectorNMI+1] = 0x91
			b.mem[vectorIRQ+1] = 0x92
			c.p = flagR
			c.receiveIRQ(true)
			b.reads, b.writes = nil, nil
			b.raiseAt = tt.raiseAt
			b.raise = func() { c.receiveNMI(true) }
			c.step()
			c.step()
			checkEqual(t, "PC", tt.wantPC, c.pc)
			// IRQ・NMI で積む P は B が 0
			checkEqual(t, "pushed P", flagR, b.mem[0x01FB])
		})
	}
}

func TestCPUNMISampledAtCycleEnd(t *testing.T) {
	t.Parallel()

	// NMI 線はサイクルの終わりに見る。NOP の 1 サイクル目の読み出しのあとで線を動かす
	tests := []struct {
		name    string
		lines   []bool // 1 サイクル目の中で、順に receiveNMI に渡す線の状態
		wantNMI bool
	}{
		{name: "when NMI line rises and stays high, take NMI", lines: []bool{true}, wantNMI: true},
		{name: "when NMI line rises and falls in the same cycle, ignore it", lines: []bool{true, false}, wantNMI: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, b := newTestCPU(t, []byte{0xEA, 0xEA})
			b.reads, b.writes = nil, nil
			b.raiseAt = 1
			b.raise = func() {
				for _, l := range tt.lines {
					c.receiveNMI(l)
				}
			}
			c.step()
			checkEqual(t, "NMI", tt.wantNMI, c.pending.nmi)
		})
	}
}

func TestCPUSampleNMI(t *testing.T) {
	t.Parallel()

	// DMA で止まっているサイクルでもバスが sampleNMI を呼ぶ。そこで上がった線は、あとで下りても NMI を覚えている
	c, _ := newTestCPU(t, []byte{0xEA})
	c.receiveNMI(true)
	c.sampleNMI()
	c.receiveNMI(false)
	c.sampleNMI()
	checkEqual(t, "NMI", true, c.shouldNMI)
}

// opcodeCycles はオペコードごとの基本のサイクル数（ページをまたがず、分岐しないとき）。
var opcodeCycles = [256]int{
	7, 6, 4, 8, 3, 3, 5, 5, 3, 2, 2, 2, 4, 4, 6, 6, // $00
	2, 5, 4, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7, // $10
	6, 6, 4, 8, 3, 3, 5, 5, 4, 2, 2, 2, 4, 4, 6, 6, // $20
	2, 5, 4, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7, // $30
	6, 6, 4, 8, 3, 3, 5, 5, 3, 2, 2, 2, 3, 4, 6, 6, // $40
	2, 5, 4, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7, // $50
	6, 6, 4, 8, 3, 3, 5, 5, 4, 2, 2, 2, 5, 4, 6, 6, // $60
	2, 5, 4, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7, // $70
	2, 6, 2, 6, 3, 3, 3, 3, 2, 2, 2, 2, 4, 4, 4, 4, // $80
	2, 6, 4, 6, 4, 4, 4, 4, 2, 5, 2, 5, 5, 5, 5, 5, // $90
	2, 6, 2, 6, 3, 3, 3, 3, 2, 2, 2, 2, 4, 4, 4, 4, // $A0
	2, 5, 4, 5, 4, 4, 4, 4, 2, 4, 2, 4, 4, 4, 4, 4, // $B0
	2, 6, 2, 8, 3, 3, 5, 5, 2, 2, 2, 2, 4, 4, 6, 6, // $C0
	2, 5, 4, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7, // $D0
	2, 6, 2, 8, 3, 3, 5, 5, 2, 2, 2, 2, 4, 4, 6, 6, // $E0
	2, 5, 4, 8, 4, 4, 6, 6, 2, 4, 2, 7, 4, 4, 7, 7, // $F0
}

// pageCrossReads は、絶対,X・絶対,Y・間接,Y でページをまたぐと 1 サイクル長くなる読み出しの命令。
// 書き込み・読み書きする命令は、またがなくても同じサイクル数で読み直すので長くならない。
var pageCrossReads = map[string]bool{
	"ADC": true, "AND": true, "CMP": true, "EOR": true, "LAS": true, "LAX": true,
	"LDA": true, "LDX": true, "LDY": true, "NOP": true, "ORA": true, "SBC": true,
}

func TestCPUOpcodeCycles(t *testing.T) {
	t.Parallel()

	// どの命令も、基本のサイクル数（ページをまたぐ読み出しの命令は +1）で終わる。
	// 分岐は成立するかでサイクル数が変わるので、分岐のテストで見る
	tests := []struct {
		name  string
		index byte // X・Y の値。$FF ならインデックスを足すとページをまたぐ
	}{
		{name: "when index does not cross page, take the base cycles", index: 0x00},
		{name: "when index crosses page, add 1 cycle to read instructions", index: 0xFF},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			for code := range 256 {
				o := &opcodes[code]
				if o.mode == modeRelative {
					continue
				}
				// オペランドは $80FF（絶対）と $FF（ゼロページ・間接）。($FF),Y の指す先も $80FF にする
				c, b := newTestCPU(t, []byte{byte(code), 0xFF, 0x80})
				b.mem[0x00FF] = 0xFF
				b.mem[0x0000] = 0x80
				c.x, c.y = tt.index, tt.index
				want := opcodeCycles[code]
				indexed := o.mode == modeAbsoluteX || o.mode == modeAbsoluteY || o.mode == modeIndirectY
				if tt.index == 0xFF && indexed && pageCrossReads[o.mnemonic] {
					want++
				}
				if got := c.step(); got != want {
					t.Errorf("wrong cycles at %#02x %v\nwant:%d\ngot :%d", code, o.mnemonic, want, got)
				}
			}
		})
	}
}
