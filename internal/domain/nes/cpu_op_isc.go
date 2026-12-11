package nes

// opISC は ISC（実行ログでは nes-go・nestest.log と同じく ISB と書く）。非公式。M に 1 を足して書き、A から引く（SBC）。
func opISC(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.address(o.mode, operand)
	b := c.bus.read(addr)
	c.traceData(b)
	inc := b + 1
	c.bus.write(addr, inc)
	ans := uint16(c.a) - uint16(inc)
	if !c.flag(flagC) {
		ans--
	}
	before := c.a
	c.a = byte(ans)
	c.setFlag(flagN, c.a&0x80 != 0)
	// nes-go と同じく、V は足す前の M の符号で判定する
	if before&0x80 == b&0x80 {
		c.setFlag(flagV, false)
	} else {
		c.setOverflow(before, c.a)
	}
	c.setFlag(flagZ, c.a == 0)
	c.setFlag(flagC, ans&0xFF00 == 0)
	return o.cycles
}
