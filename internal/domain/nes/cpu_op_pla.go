package nes

// opPLA は PLA。A を下ろす。
func opPLA(c *cpu, o *opcode, operand []byte) int {
	c.readStack()
	c.a = c.pop()
	c.setNZ(c.a)
	return o.cycles
}
