package nes

// opTAY は TAY。A を Y に写す。
func opTAY(c *cpu, o *opcode, operand []byte) int {
	c.y = c.a
	c.setNZ(c.y)
	return o.cycles
}
