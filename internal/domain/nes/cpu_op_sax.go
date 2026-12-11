package nes

// opSAX は SAX。非公式。A AND X を M に書く。
func opSAX(c *cpu, o *opcode, operand []byte) int {
	cycles := o.cycles
	addr, pageCrossed := c.address(o.mode, operand)
	c.tracePeek(addr)
	if o.mode == modeAbsoluteX && pageCrossed {
		cycles++
	}
	c.bus.write(addr, c.a&c.x)
	return cycles
}
