package nes

// opTSX は TSX。S を X に写す。
func opTSX(c *cpu, o *opcode, operand []byte) {
	c.x = c.s
	c.setNZ(c.x)
}
