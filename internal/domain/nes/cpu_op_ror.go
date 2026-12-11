package nes

// opROR は ROR。C を通して1ビット右へ回す。
func opROR(c *cpu, o *opcode, operand []byte) int {
	var b, ans byte
	if o.mode == modeAccumulator {
		b = c.a
		c.traceData(b)
		ans = b>>1 | (c.p&flagC)<<7
		c.a = ans
	} else {
		addr, _ := c.writeAddress(o.mode, operand)
		b = c.readForModify(addr)
		c.traceData(b)
		ans = b>>1 | (c.p&flagC)<<7
		c.bus.write(addr, ans)
	}
	c.setNZ(ans)
	c.setFlag(flagC, b&0x01 != 0)
	return o.cycles
}
