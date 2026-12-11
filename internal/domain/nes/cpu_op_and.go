package nes

// opAND は AND。A AND M を A に入れる。
func opAND(c *cpu, o *opcode, operand []byte) {
	b := c.operandValue(o.mode, operand)
	c.a &= b
	c.setNZ(c.a)
}
