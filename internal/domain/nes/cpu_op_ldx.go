package nes

// opLDX は LDX。M を X に入れる。
func opLDX(c *cpu, o *opcode, operand []byte) int {
	b, extra := c.readOperand(o, operand)
	c.x = b
	c.setNZ(b)
	return o.cycles + extra
}
