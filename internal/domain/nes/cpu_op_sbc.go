package nes

// opSBC は SBC。A - M - (1 - C) を A に入れる（10進モードは無い）。
func opSBC(c *cpu, o *opcode, operand []byte) int {
	b, extra := c.readOperand(o, operand)
	c.addWithCarry(^b)
	return o.cycles + extra
}
