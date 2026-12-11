package nes

// opPLP は PLP。P を下ろす。
func opPLP(c *cpu, o *opcode, operand []byte) int {
	c.p = c.pop()
	return o.cycles
}
