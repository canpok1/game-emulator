package nes

// opANC は ANC。非公式。A AND #i。C に結果の bit 7 を入れる。
func opANC(c *cpu, o *opcode, operand []byte) {
	b := operand[0]
	c.traceData(b)
	c.a &= b
	c.setNZ(c.a)
	c.setFlag(flagC, c.flag(flagN))
}
