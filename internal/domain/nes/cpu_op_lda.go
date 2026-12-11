package nes

// opLDA は LDA。M を A に入れる。
func opLDA(c *cpu, o *opcode, operand []byte) int {
	cycles := o.cycles
	b, pageCrossed := c.operandValue(o.mode, operand)
	if pageCrossed && (o.mode == modeAbsoluteX || o.mode == modeAbsoluteY || o.mode == modeIndirectY) {
		cycles++
	}
	c.a = b
	c.setNZ(b)
	return cycles
}
