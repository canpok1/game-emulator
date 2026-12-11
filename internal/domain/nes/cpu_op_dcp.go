package nes

// opDCP は DCP。非公式。M から 1 を引いて書き、A と比べる。
func opDCP(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.address(o.mode, operand)
	// nes-go と同じく、読み出しはバスの状態を変えない読み方をする
	b := c.bus.peek(addr)
	c.traceData(b)
	ans := b - 1
	c.bus.write(addr, ans)
	c.setNZ(c.a - ans)
	// nes-go と同じく、C は引く前の値と比べる
	c.setFlag(flagC, c.a >= b)
	return o.cycles
}
