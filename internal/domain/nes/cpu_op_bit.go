package nes

// opBIT は BIT。A AND M で Z を、M の bit 7・bit 6 で N・V を決める。
func opBIT(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.address(o.mode, operand)
	b := c.bus.read(addr)
	c.traceData(b)
	c.setFlag(flagZ, c.a&b == 0)
	c.setFlag(flagN, b&0x80 != 0)
	c.setFlag(flagV, b&0x40 != 0)
	return o.cycles
}
