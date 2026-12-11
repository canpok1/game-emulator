package nes

// opASL は ASL。1ビット左へずらす。あふれたビットは C へ。
func opASL(c *cpu, o *opcode, operand []byte) int {
	var b, ans byte
	if o.mode == modeAccumulator {
		b = c.a
		c.traceData(b)
		ans = b << 1
		c.a = ans
	} else {
		addr, _ := c.address(o.mode, operand)
		b = c.bus.read(addr)
		c.traceData(b)
		ans = b << 1
		c.bus.write(addr, ans)
	}
	c.setNZ(ans)
	c.setFlag(flagC, b&0x80 != 0)
	return o.cycles
}
