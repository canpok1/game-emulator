package nes

// opRTS は RTS。積んだアドレス + 1 へ戻る。
func opRTS(c *cpu, o *opcode, operand []byte) int {
	l := c.pop()
	h := c.pop()
	c.pc = (uint16(h)<<8 | uint16(l)) + 1
	return o.cycles
}
