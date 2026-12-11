package nes

// opRRA は RRA。非公式。M を C を通して右へ回して書き、A に足す（ADC）。
func opRRA(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.writeAddress(o.mode, operand)
	b := c.readForModify(addr)
	c.traceData(b)
	ror := b>>1 | (c.p&flagC)<<7
	c.bus.write(addr, ror)
	c.setFlag(flagC, b&0x01 != 0)
	c.addWithCarry(ror)
	return o.cycles
}
