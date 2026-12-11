package nes

// opNOP は NOP。何もしない。オペランドがあれば、アドレスを作るだけで読みはしない（nes-go と同じ）。
func opNOP(c *cpu, o *opcode, operand []byte) int {
	cycles := o.cycles
	switch o.mode {
	case modeImmediate:
		c.traceData(operand[0])
	case modeImplied, modeAccumulator:
	default:
		addr, pageCrossed := c.address(o.mode, operand)
		c.tracePeek(addr)
		if o.mode == modeAbsoluteX && pageCrossed {
			cycles++
		}
	}
	return cycles
}
