package nes

// opTXA は TXA。X を A に写す。
func opTXA(c *cpu, o *opcode, operand []byte) int {
	c.a = c.x
	c.setNZ(c.a)
	return o.cycles
}
