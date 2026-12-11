package nes

// opSLO は SLO。非公式。M を左へずらして書き、A に OR する。
func opSLO(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.writeAddress(o.mode, operand)
	b := c.readForModify(addr)
	c.traceData(b)
	ans := b << 1
	c.bus.write(addr, ans)
	c.a |= ans
	c.setNZ(c.a)
	c.setFlag(flagC, b&0x80 != 0)
	return o.cycles
}
