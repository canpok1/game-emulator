package nes

// opJMP は JMP。実効アドレスへ飛ぶ。
func opJMP(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.address(o.mode, operand)
	c.pc = addr
	return o.cycles
}
