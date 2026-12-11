package nes

// opRTS は RTS。積んだアドレス + 1 へ戻る。
func opRTS(c *cpu, o *opcode, operand []byte) int {
	c.readStack()
	l := c.pop()
	h := c.pop()
	c.pc = uint16(h)<<8 | uint16(l)
	// 戻り先の1つ前（JSR のオペランドの上位バイト）を読んで捨ててから PC を進める
	c.read(c.pc)
	c.pc++
	return o.cycles
}
