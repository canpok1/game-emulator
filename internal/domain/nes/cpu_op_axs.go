package nes

// opAXS は AXS。非公式。(A AND X) - #i を X に入れる（借りは見ない）。
func opAXS(c *cpu, o *opcode, operand []byte) int {
	b := operand[0]
	c.traceData(b)
	ax := c.a & c.x
	c.x = ax - b
	c.setNZ(c.x)
	c.setFlag(flagC, ax >= b)
	return o.cycles
}
