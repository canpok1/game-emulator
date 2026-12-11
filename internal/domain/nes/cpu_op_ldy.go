package nes

// opLDY は LDY。M を Y に入れる。
func opLDY(c *cpu, o *opcode, operand []byte) int {
	b, extra := c.readOperand(o, operand)
	c.y = b
	c.setNZ(b)
	return o.cycles + extra
}
