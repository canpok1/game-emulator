package nes

// opORA は ORA。A OR M を A に入れる。
func opORA(c *cpu, o *opcode, operand []byte) int {
	b, extra := c.readOperand(o, operand)
	c.a |= b
	c.setNZ(c.a)
	return o.cycles + extra
}
