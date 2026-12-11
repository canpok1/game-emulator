package nes

// opROL は ROL。C を通して1ビット左へ回す。
func opROL(c *cpu, o *opcode, operand []byte) int {
	var b, ans byte
	if o.mode == modeAccumulator {
		b = c.a
		c.traceData(b)
		ans = b<<1 | c.p&flagC
		c.a = ans
	} else {
		addr, _ := c.address(o.mode, operand)
		b = c.bus.read(addr)
		c.traceData(b)
		ans = b<<1 | c.p&flagC
		c.bus.write(addr, ans)
	}
	c.setNZ(ans)
	c.setFlag(flagC, b&0x80 != 0)
	return o.cycles
}
