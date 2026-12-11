package nes

// opSTP は STP。非公式（JAM）。CPU を止める。RESET まで命令も NMI・IRQ も受け付けない。
func opSTP(c *cpu, o *opcode, operand []byte) int {
	c.jammed = true
	return o.cycles
}
