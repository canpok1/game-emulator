package nes

// opLDX は LDX。M を X に入れる。
func opLDX(c *cpu, o *opcode, operand []byte) int {
	cycles := o.cycles
	b, pageCrossed := c.operandValue(o.mode, operand)
	if pageCrossed && (o.mode == modeAbsoluteY) {
		cycles++
	}
	c.x = b
	c.setNZ(b)
	return cycles
}
