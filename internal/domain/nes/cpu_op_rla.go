package nes

// opRLA は RLA。非公式。M を C を通して左へ回して書き、A に AND する。
func opRLA(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.writeAddress(o.mode, operand)
	b := c.readForModify(addr)
	c.traceData(b)
	ans := b<<1 | c.p&flagC
	c.bus.write(addr, ans)
	c.a &= ans
	c.setNZ(c.a)
	c.setFlag(flagC, b&0x80 != 0)
	return o.cycles
}
