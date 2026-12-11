package nes

// opADC は ADC。A + M + C を A に入れる（10進モードは無い）。
func opADC(c *cpu, o *opcode, operand []byte) int {
	b, extra := c.readOperand(o, operand)
	c.addWithCarry(b)
	return o.cycles + extra
}
