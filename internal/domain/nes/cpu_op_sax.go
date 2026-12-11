package nes

// opSAX は SAX。非公式。A AND X を M に書く。
func opSAX(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.writeAddress(o.mode, operand)
	c.tracePeek(addr)
	c.bus.write(addr, c.a&c.x)
	return o.cycles
}
