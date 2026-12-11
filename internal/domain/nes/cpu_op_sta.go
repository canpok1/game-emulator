package nes

// opSTA は STA。A を M に書く。
func opSTA(c *cpu, o *opcode, operand []byte) {
	addr, _ := c.writeAddress(o.mode, operand)
	c.tracePeek(addr)
	c.write(addr, c.a)
}
