package nes

// opEOR は EOR。A XOR M を A に入れる。
func opEOR(c *cpu, o *opcode, operand []byte) int {
	b, extra := c.readOperand(o, operand)
	c.a ^= b
	c.setNZ(c.a)
	return o.cycles + extra
}
