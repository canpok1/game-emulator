package nes

// opEOR は EOR。A XOR M を A に入れる。
func opEOR(c *cpu, o *opcode, operand []byte) {
	b := c.operandValue(o.mode, operand)
	c.a ^= b
	c.setNZ(c.a)
}
