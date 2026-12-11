package nes

// opINC は INC。M に 1 を足す。
func opINC(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.address(o.mode, operand)
	b := c.bus.read(addr)
	c.traceData(b)
	ans := b + 1
	c.bus.write(addr, ans)
	c.setNZ(ans)
	return o.cycles
}
