package nes

import (
	"errors"
	"fmt"
)

// 仕様: docs/spec/nes/cpu.md

// errUnsupportedOpcode はオペコードの表に無い命令を実行しようとしたときのエラー。
var errUnsupportedOpcode = errors.New("unsupported opcode")

// P（ステータスレジスタ）のビット。
const (
	flagC byte = 0x01 // キャリー
	flagZ byte = 0x02 // ゼロ
	flagI byte = 0x04 // IRQ 禁止
	flagD byte = 0x08 // デシマル（NES では演算に効かない）
	flagB byte = 0x10 // ブレーク（スタックに積むときだけ意味がある）
	flagR byte = 0x20 // 予約（常に 1）
	flagV byte = 0x40 // オーバーフロー
	flagN byte = 0x80 // ネガティブ
)

// 割り込みベクタ。
const (
	vectorNMI   uint16 = 0xFFFA
	vectorReset uint16 = 0xFFFC
	vectorIRQ   uint16 = 0xFFFE
)

// interruptCycles は割り込み（RESET・NMI・IRQ）の受け付けにかかるサイクル数。
const interruptCycles = 7

// cpuBus は CPU から見たバス。
type cpuBus interface {
	// read は addr を読む。PPU のレジスタなど、読むと状態が変わるところは変わる。
	read(addr uint16) byte
	// write は addr に書く。
	write(addr uint16, data byte)
	// peek は addr の値を、状態を変えずに返す（実行ログ用。PPU のレジスタは 0）。
	peek(addr uint16) byte
	// takeStallCycles は OAMDMA などで CPU が止まるサイクル数を返し、0 に戻す。
	takeStallCycles() int
}

// cpu は 2A03 の 6502 部分。1命令ずつ進める。
type cpu struct {
	a, x, y byte
	s       byte // スタックポインタ
	p       byte // ステータスレジスタ
	pc      uint16

	bus cpuBus

	shouldReset bool
	shouldNMI   bool
	nmiLine     bool // 前に受け取った NMI 線の状態（下りから上りへ変わったときに割り込む）
	irqLine     bool // IRQ 線の状態（レベルで受けるので、線が立っているあいだ I = 0 なら割り込む）

	// resetPC があれば、RESET でベクタを読まずにここから始める（nestest の自動実行用）。
	resetPC    uint16
	hasResetPC bool

	trace *cpuTrace // 実行ログ。nil なら取らない
}

// newCPU は電源を入れた直後の CPU を作る。最初の step で RESET を受け付ける。
func newCPU(bus cpuBus) *cpu {
	return &cpu{
		s:           0xFD,
		p:           flagR | flagI,
		bus:         bus,
		shouldReset: true,
	}
}

// step は1命令（または割り込みの受け付け）を実行し、かかったサイクル数を返す。
func (c *cpu) step() (int, error) {
	if c.trace != nil {
		c.trace.begin(c)
	}

	if c.shouldReset {
		c.reset()
		return interruptCycles, nil
	}
	if c.shouldNMI {
		c.interrupt(vectorNMI)
		c.shouldNMI = false
		return interruptCycles, nil
	}
	if c.irqLine && c.p&flagI == 0 {
		// IRQ 線は割り込みの原因が下ろすまで立ったままなので、ここでは下ろさない
		c.interrupt(vectorIRQ)
		return interruptCycles, nil
	}

	code := c.fetch()
	o := &opcodes[code]
	if o.exec == nil {
		return 0, fmt.Errorf("failed to execute, opcode is not in the table; opcode: %#02x, pc: %#04x: %w", code, c.pc-1, errUnsupportedOpcode)
	}

	var buf [2]byte
	operand := buf[:o.mode.operandSize()]
	for i := range operand {
		operand[i] = c.fetch()
	}
	if c.trace != nil {
		c.trace.mnemonic = o.mnemonic
		c.trace.documented = o.documented
		c.trace.mode = o.mode
	}

	cycles := o.exec(c, o, operand)
	return cycles + c.bus.takeStallCycles(), nil
}

// fetch は PC の1バイトを読み、PC を進める。
func (c *cpu) fetch() byte {
	b := c.bus.read(c.pc)
	c.pc++
	if c.trace != nil {
		c.trace.fetched = append(c.trace.fetched, b)
	}
	return b
}

// reset は RESET を受け付ける。I を 1 にして、ベクタ（または resetPC）から始める。
func (c *cpu) reset() {
	c.p |= flagI
	if c.hasResetPC {
		c.pc = c.resetPC
	} else {
		c.pc = c.readWord(vectorReset)
	}
	c.shouldReset = false
}

// interrupt は NMI・IRQ の共通の手順。PC と P（B = 0、bit 5 = 1）を積み、I を 1 にして、ベクタから PC を読む。
func (c *cpu) interrupt(vector uint16) {
	c.p &^= flagB
	c.push(byte(c.pc >> 8))
	c.push(byte(c.pc))
	c.push(c.p&^flagB | flagR)
	c.p |= flagI
	c.pc = c.readWord(vector)
}

// readWord は addr から下位、addr+1 から上位の順に読む。
func (c *cpu) readWord(addr uint16) uint16 {
	l := c.bus.read(addr)
	h := c.bus.read(addr + 1)
	return uint16(h)<<8 | uint16(l)
}

// receiveNMI は NMI 線の状態を受け取る。下りから上りへ変わったときに、次の step で NMI を受け付ける。
func (c *cpu) receiveNMI(active bool) {
	if !c.nmiLine && active {
		c.shouldNMI = true
	}
	c.nmiLine = active
}

// receiveIRQ は IRQ 線の状態を受け取る（レベルで受ける）。
func (c *cpu) receiveIRQ(active bool) {
	c.irqLine = active
}

// push はスタックに積む。
func (c *cpu) push(b byte) {
	c.bus.write(0x0100|uint16(c.s), b)
	c.s--
}

// pop はスタックから下ろす。
func (c *cpu) pop() byte {
	c.s++
	return c.bus.read(0x0100 | uint16(c.s))
}

// setFlag は P のビット f を v にする。
func (c *cpu) setFlag(f byte, v bool) {
	if v {
		c.p |= f
	} else {
		c.p &^= f
	}
}

// flag は P のビット f が 1 かを返す。
func (c *cpu) flag(f byte) bool {
	return c.p&f != 0
}

// setNZ は値から N と Z を決める。
func (c *cpu) setNZ(v byte) {
	c.setFlag(flagN, v&0x80 != 0)
	c.setFlag(flagZ, v == 0)
}

// setOverflow は before から after への変化で符号が変わったかで V を決める。
func (c *cpu) setOverflow(before, after byte) {
	c.setFlag(flagV, (before^after)&0x80 != 0)
}
