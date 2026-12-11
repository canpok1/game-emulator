package nes

// opRRA は RRA。非公式。M を C を通して右へ回して書き、A に足す（ADC）。
func opRRA(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.address(o.mode, operand)
	b := c.bus.read(addr)
	c.traceData(b)
	ror := b>>1 | (c.p&flagC)<<7
	c.bus.write(addr, ror)
	c.setFlag(flagC, b&0x01 != 0)
	ans := uint16(c.a) + uint16(ror)
	if c.flag(flagC) {
		ans++
	}
	before := c.a
	c.a = byte(ans)
	c.setFlag(flagN, c.a&0x80 != 0)
	// nes-go と同じく、V は回す前の M の bit 7 で判定する
	if b&0x80 == 0 {
		c.setOverflow(before, c.a)
	} else {
		c.setFlag(flagV, false)
	}
	c.setFlag(flagZ, c.a == 0)
	c.setFlag(flagC, ans&0xFF00 != 0)
	return o.cycles
}
