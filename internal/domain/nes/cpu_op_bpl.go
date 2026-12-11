package nes

// opBPL は BPL。N が 0 なら分岐する。
func opBPL(c *cpu, o *opcode, operand []byte) int {
	return c.branch(o, operand, !c.flag(flagN))
}
