package nes

// opLAS は LAS。非公式。M AND S を A・X・S に入れる。
func opLAS(c *cpu, o *opcode, operand []byte) int {
	cycles := o.cycles
	addr, pageCrossed := c.address(o.mode, operand)
	b := c.bus.read(addr)
	c.traceData(b)
	if pageCrossed {
		cycles++
	}
	ans := b & c.s
	c.a, c.x, c.s = ans, ans, ans
	c.setNZ(ans)
	return cycles
}
