package nes

import (
	"fmt"
	"strings"
)

// cpuTrace は1命令ぶんの実行ログ。形式は nestest.log と同じ（nes-go の Recorder を引き継ぐ）。
type cpuTrace struct {
	pc         uint16
	fetched    []byte
	mnemonic   string
	documented bool
	mode       addressingMode
	addresses  []uint16
	data       byte
	hasData    bool
	a, x, y    byte
	p, sp      byte

	// 以下は CPU の外（NES 本体）が入れる。
	dot, scanline uint16
	cycle         int
}

// begin は命令の頭で、前の命令の内容を消していまのレジスタを残す。
// 命令ごとに作り直さず、確保済みの領域を使い回す。
func (t *cpuTrace) begin(c *cpu) {
	t.pc = c.pc
	t.fetched = t.fetched[:0]
	t.mnemonic = "NOP"
	t.documented = false
	t.mode = modeImplied
	t.addresses = t.addresses[:0]
	t.hasData = false
	t.a, t.x, t.y = c.a, c.x, c.y
	t.p, t.sp = c.p, c.s
}

// String は nestest.log の1行の形にする。
func (t *cpuTrace) String() string {
	m := " "
	if !t.documented {
		m = "*"
	}
	return fmt.Sprintf("%04X  %v%v%v %v A:%02X X:%02X Y:%02X P:%02X SP:%02X PPU:%3d,%3d CYC:%d",
		t.pc, t.fetchedString(), m, t.mnemonic, t.operandString(), t.a, t.x, t.y, t.p, t.sp, t.dot, t.scanline, t.cycle)
}

func (t *cpuTrace) fetchedString() string {
	switch len(t.fetched) {
	case 1:
		return fmt.Sprintf("%02X       ", t.fetched[0])
	case 2:
		return fmt.Sprintf("%02X %02X    ", t.fetched[0], t.fetched[1])
	case 3:
		return fmt.Sprintf("%02X %02X %02X ", t.fetched[0], t.fetched[1], t.fetched[2])
	default:
		return "         "
	}
}

// hex は値があれば width 桁の16進数にする。無ければ空にする。
func hex(v uint16, ok bool, width int) string {
	if !ok {
		return ""
	}
	return fmt.Sprintf("%0*X", width, v)
}

func (t *cpuTrace) operandString() string {
	var f1, a0, a1, d string
	if len(t.fetched) >= 2 {
		f1 = fmt.Sprintf("%02X", t.fetched[1])
	}
	addr := func(i, width int) string {
		if len(t.addresses) <= i {
			return ""
		}
		return hex(t.addresses[i], true, width)
	}
	d = hex(uint16(t.data), t.hasData, 2)

	var operand string
	switch t.mode {
	case modeAccumulator:
		operand = "A"
	case modeImmediate:
		if t.hasData {
			operand = "#$" + d
		}
	case modeAbsolute, modeZeroPage:
		width := 4
		if t.mode == modeZeroPage {
			width = 2
		}
		a0 = addr(0, width)
		if a0 != "" {
			a0 = "$" + a0
		}
		operand = a0
		if t.hasData {
			operand = a0 + " = " + d
		}
	case modeZeroPageX:
		operand = fmt.Sprintf("$%s,X @ %s = %s", f1, addr(0, 2), d)
	case modeZeroPageY:
		operand = fmt.Sprintf("$%s,Y @ %s = %s", f1, addr(0, 2), d)
	case modeAbsoluteX:
		operand = fmt.Sprintf("$%s,X @ %s = %s", addr(0, 4), addr(1, 4), d)
	case modeAbsoluteY:
		operand = fmt.Sprintf("$%s,Y @ %s = %s", addr(0, 4), addr(1, 4), d)
	case modeRelative:
		operand = "$" + addr(0, 4)
	case modeIndirectX:
		a0, a1 = addr(0, 2), addr(1, 4)
		operand = fmt.Sprintf("($%s,X) @ %s = %s = %s", f1, a0, a1, d)
	case modeIndirectY:
		a0, a1 = addr(0, 4), addr(1, 4)
		operand = fmt.Sprintf("($%s),Y = %s @ %s = %s", f1, a0, a1, d)
	case modeIndirect:
		operand = fmt.Sprintf("($%s) = %s", addr(0, 4), addr(1, 4))
	case modeImplied:
	}

	s := operand + strings.Repeat(" ", 27)
	return s[:27]
}
