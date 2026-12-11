package nes

// opTXS は TXS。X を S に写す（フラグは変えない）。
func opTXS(c *cpu, o *opcode, operand []byte) int {
	c.s = c.x
	return o.cycles
}
