package nes

// opCMP は CMP。A - M で N・Z・C を決める。
func opCMP(c *cpu, o *opcode, operand []byte) int {
	b, _ := c.operandValue(o.mode, operand)
	c.setNZ(c.a - b)
	c.setFlag(flagC, c.a >= b)
	return o.cycles
}
