package nes

// opLDY は LDY。M を Y に入れる。
func opLDY(c *cpu, o *opcode, operand []byte) int {
	cycles := o.cycles
	b, pageCrossed := c.operandValue(o.mode, operand)
	if pageCrossed && (o.mode == modeAbsoluteX) {
		cycles++
	}
	c.y = b
	c.setNZ(b)
	return cycles
}
