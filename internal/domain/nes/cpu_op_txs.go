package nes

// opTXS は TXS。X を S に写す（フラグは変えない）。
func opTXS(c *cpu, o *opcode, operand []byte) {
	c.s = c.x
}
