package nes

// opLAS は LAS。非公式。M AND S を A・X・S に入れる。
func opLAS(c *cpu, o *opcode, operand []byte) {
	addr, _ := c.address(o.mode, operand)
	b := c.read(addr)
	c.traceData(b)
	ans := b & c.s
	c.a, c.x, c.s = ans, ans, ans
	c.setNZ(ans)
}
