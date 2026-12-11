package nes

// opDEC は DEC。M から 1 を引く。
func opDEC(c *cpu, o *opcode, operand []byte) {
	addr, _ := c.writeAddress(o.mode, operand)
	b := c.readForModify(addr)
	c.traceData(b)
	ans := b - 1
	c.write(addr, ans)
	c.setNZ(ans)
}
