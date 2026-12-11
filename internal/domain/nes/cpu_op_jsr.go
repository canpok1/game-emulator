package nes

// opJSR は JSR。戻り先 - 1 を積んでサブルーチンへ飛ぶ。
func opJSR(c *cpu, o *opcode, operand []byte) int {
	addr, _ := c.address(o.mode, operand)
	// 6502 の仕様：戻り先の1つ前のアドレスを積む
	pc := c.pc - 1
	c.push(byte(pc >> 8))
	c.push(byte(pc))
	c.pc = addr
	return o.cycles
}
