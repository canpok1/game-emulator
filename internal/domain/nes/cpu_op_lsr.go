package nes

// opLSR は LSR。1ビット右へずらす。あふれたビットは C へ。
func opLSR(c *cpu, o *opcode, operand []byte) int {
	var b, ans byte
	if o.mode == modeAccumulator {
		b = c.a
		c.traceData(b)
		ans = b >> 1
		c.a = ans
	} else {
		addr, _ := c.writeAddress(o.mode, operand)
		b = c.readForModify(addr)
		c.traceData(b)
		ans = b >> 1
		c.bus.write(addr, ans)
	}
	c.setNZ(ans)
	c.setFlag(flagC, b&0x01 != 0)
	return o.cycles
}
