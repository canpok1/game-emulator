package nes

// opCPX は CPX。X - M で N・Z・C を決める。
func opCPX(c *cpu, o *opcode, operand []byte) int {
	b, _ := c.operandValue(o.mode, operand)
	c.setNZ(c.x - b)
	c.setFlag(flagC, c.x >= b)
	return o.cycles
}
