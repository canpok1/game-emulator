package nes

// opTSX は TSX。S を X に写す。
func opTSX(c *cpu, o *opcode, operand []byte) int {
	c.x = c.s
	c.setNZ(c.x)
	return o.cycles
}
