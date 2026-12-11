package nes

// opLDA は LDA。M を A に入れる。
func opLDA(c *cpu, o *opcode, operand []byte) int {
	b, extra := c.readOperand(o, operand)
	c.a = b
	c.setNZ(b)
	return o.cycles + extra
}
