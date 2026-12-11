package nes

// opSAX は SAX。非公式。A AND X を M に書く。
func opSAX(c *cpu, o *opcode, operand []byte) {
	addr, _ := c.writeAddress(o.mode, operand)
	c.tracePeek(addr)
	c.write(addr, c.a&c.x)
}
