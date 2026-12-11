package nes

// opJSR は JSR。戻り先 - 1 を積んでサブルーチンへ飛ぶ。
// operand は下位バイトだけ。実機と同じく、戻り先を積んだあとで上位バイトを読む（データバスに最後に残るのは上位バイト。
// スタックに置いたコードでは、積んだ値で書き換わった上位バイトを読む）。
func opJSR(c *cpu, o *opcode, operand []byte) int {
	// 6502 の仕様：戻り先の1つ前のアドレス（いま PC が指している、上位バイトのアドレス）を積む
	pc := c.pc
	// 積む前に、スタックを読んで捨てるサイクルが1つある
	c.readStack()
	c.push(byte(pc >> 8))
	c.push(byte(pc))
	h := c.fetch()
	addr := uint16(h)<<8 | uint16(operand[0])
	c.traceAddress(addr)
	c.pc = addr
	return o.cycles
}
