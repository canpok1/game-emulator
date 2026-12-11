package nes

// opLDA は LDA。M を A に入れる。
func opLDA(c *cpu, o *opcode, operand []byte) {
	b := c.operandValue(o.mode, operand)
	c.a = b
	c.setNZ(b)
}
