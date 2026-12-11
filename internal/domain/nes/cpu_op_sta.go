package nes

// opSTA は STA。A を M に書く。
func opSTA(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.writeAddress(o.mode, operand)
	c.tracePeek(addr)
	c.bus.write(addr, c.a)
	return o.cycles
}
