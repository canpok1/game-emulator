package nes

// opNOP は NOP。何もしない。オペランドのアドレスがあれば、そこを読んで捨てる（読むと状態が変わるレジスタは変わる）。
func opNOP(c *cpu, o *opcode, operand []byte) {
	switch o.mode {
	case modeImmediate:
		c.traceData(operand[0])
	case modeImplied, modeAccumulator:
	default:
		addr, _ := c.address(o.mode, operand)
		c.traceData(c.read(addr))
	}
}
