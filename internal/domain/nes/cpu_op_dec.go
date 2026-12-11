package nes

// opDEC は DEC。M から 1 を引く。
func opDEC(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.address(o.mode, operand)
	// nes-go と同じく、読み出しはバスの状態を変えない読み方をする
	b := c.bus.peek(addr)
	c.traceData(b)
	ans := b - 1
	c.bus.write(addr, ans)
	c.setNZ(ans)
	return o.cycles
}
