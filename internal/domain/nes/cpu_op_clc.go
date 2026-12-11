package nes

// opCLC は CLC。P の C を 0 にする。
func opCLC(c *cpu, o *opcode, operand []byte) int {
	c.setFlag(flagC, false)
	return o.cycles
}
