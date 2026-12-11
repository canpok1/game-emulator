package nes

// opALR は ALR。非公式。A AND #i を1ビット右へずらす。
func opALR(c *cpu, o *opcode, operand []byte) {
	b := operand[0]
	c.traceData(b)
	and := c.a & b
	c.a = and >> 1
	c.setNZ(c.a)
	c.setFlag(flagC, and&0x01 != 0)
}
