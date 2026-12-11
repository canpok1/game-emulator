package nes

// opSRE は SRE。非公式。M を右へずらして書き、A に XOR する。
func opSRE(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.writeAddress(o.mode, operand)
	b := c.readForModify(addr)
	c.traceData(b)
	ans := b >> 1
	c.bus.write(addr, ans)
	c.a ^= ans
	c.setNZ(c.a)
	c.setFlag(flagC, b&0x01 != 0)
	return o.cycles
}
