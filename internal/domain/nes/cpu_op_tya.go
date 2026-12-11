package nes

// opTYA は TYA。Y を A に写す。
func opTYA(c *cpu, o *opcode, operand []byte) {
	c.a = c.y
	c.setNZ(c.a)
}
