package nes

// opISC は ISC（実行ログでは nes-go・nestest.log と同じく ISB と書く）。非公式。M に 1 を足して書き、A から引く（SBC）。
func opISC(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.writeAddress(o.mode, operand)
	b := c.readForModify(addr)
	c.traceData(b)
	inc := b + 1
	c.bus.write(addr, inc)
	c.addWithCarry(^inc)
	return o.cycles
}
