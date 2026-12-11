package nes

// opLDX は LDX。M を X に入れる。
func opLDX(c *cpu, o *opcode, operand []byte) {
	b := c.operandValue(o.mode, operand)
	c.x = b
	c.setNZ(b)
}
