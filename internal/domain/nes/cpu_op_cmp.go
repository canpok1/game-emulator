package nes

// opCMP は CMP。A - M で N・Z・C を決める。
func opCMP(c *cpu, o *opcode, operand []byte) int {
	b, extra := c.readOperand(o, operand)
	c.setNZ(c.a - b)
	c.setFlag(flagC, c.a >= b)
	return o.cycles + extra
}
