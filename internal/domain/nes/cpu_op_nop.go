package nes

// opNOP は NOP。何もしない。オペランドのアドレスがあれば、そこを読んで捨てる（読むと状態が変わるレジスタは変わる）。
func opNOP(c *cpu, o *opcode, operand []byte) int {
	cycles := o.cycles
	switch o.mode {
	case modeImmediate:
		c.traceData(operand[0])
	case modeImplied, modeAccumulator:
	default:
		addr, pageCrossed := c.address(o.mode, operand)
		c.traceData(c.bus.read(addr))
		if o.mode == modeAbsoluteX && pageCrossed {
			cycles++
		}
	}
	return cycles
}
