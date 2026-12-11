package nes

// opSTX は STX。X を M に書く。
func opSTX(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.writeAddress(o.mode, operand)
	c.tracePeek(addr)
	c.bus.write(addr, c.x)
	return o.cycles
}
