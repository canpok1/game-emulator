package nes

// opADC は ADC。A + M + C を A に入れる（10進モードは無い）。
func opADC(c *cpu, o *opcode, operand []byte) int {
	b, _ := c.operandValue(o.mode, operand)
	ans := uint16(c.a) + uint16(b)
	if c.flag(flagC) {
		ans++
	}
	before := c.a
	c.a = byte(ans)
	c.setFlag(flagN, c.a&0x80 != 0)
	if b&0x80 == 0 {
		c.setOverflow(before, c.a)
	} else {
		c.setFlag(flagV, false)
	}
	c.setFlag(flagZ, c.a == 0)
	c.setFlag(flagC, ans&0xFF00 != 0)
	return o.cycles
}
