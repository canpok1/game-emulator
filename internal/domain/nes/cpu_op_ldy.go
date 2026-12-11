package nes

// opLDY は LDY。M を Y に入れる。
func opLDY(c *cpu, o *opcode, operand []byte) {
	b := c.operandValue(o.mode, operand)
	c.y = b
	c.setNZ(b)
}
