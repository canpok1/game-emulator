package nes

// opARR は ARR。非公式。A AND #i を C を通して右へ回し、bit 6・bit 5 から C・V を決める。
func opARR(c *cpu, o *opcode, operand []byte) int {
	b := operand[0]
	c.traceData(b)
	ans := (c.a & b) >> 1
	if c.flag(flagC) {
		ans |= 0x80
	}
	c.a = ans
	c.setNZ(ans)
	bit6 := ans >> 6 & 0x01
	bit5 := ans >> 5 & 0x01
	c.setFlag(flagC, bit6 == 0x01)
	c.setFlag(flagV, bit6^bit5 == 0x01)
	return o.cycles
}
