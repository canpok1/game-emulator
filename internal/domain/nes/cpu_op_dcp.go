package nes

// opDCP は DCP。非公式。M から 1 を引いて書き、A と比べる（CMP）。
func opDCP(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.writeAddress(o.mode, operand)
	b := c.readForModify(addr)
	c.traceData(b)
	ans := b - 1
	c.bus.write(addr, ans)
	c.setNZ(c.a - ans)
	c.setFlag(flagC, c.a >= ans)
	return o.cycles
}
