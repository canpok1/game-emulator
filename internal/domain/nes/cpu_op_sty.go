package nes

// opSTY は STY。Y を M に書く。
func opSTY(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.writeAddress(o.mode, operand)
	c.tracePeek(addr)
	c.bus.write(addr, c.y)
	return o.cycles
}
