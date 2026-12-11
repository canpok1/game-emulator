package nes

// opTAX は TAX。A を X に写す。
func opTAX(c *cpu, o *opcode, operand []byte) int {
	c.x = c.a
	c.setNZ(c.x)
	return o.cycles
}
