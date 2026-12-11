package nes

// opLAX は LAX。非公式。M を A と X に入れる。
func opLAX(c *cpu, o *opcode, operand []byte) int {
	cycles := o.cycles
	b, pageCrossed := c.operandValue(o.mode, operand)
	if pageCrossed && o.mode == modeIndirectY {
		cycles++
	}
	c.a = b
	c.x = b
	c.setNZ(b)
	return cycles
}
