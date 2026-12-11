package nes

// opADC は ADC。A + M + C を A に入れる（10進モードは無い）。
func opADC(c *cpu, o *opcode, operand []byte) {
	b := c.operandValue(o.mode, operand)
	c.addWithCarry(b)
}
