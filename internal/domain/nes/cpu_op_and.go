package nes

// opAND は AND。A AND M を A に入れる。
func opAND(c *cpu, o *opcode, operand []byte) int {
	b, extra := c.readOperand(o, operand)
	c.a &= b
	c.setNZ(c.a)
	return o.cycles + extra
}
