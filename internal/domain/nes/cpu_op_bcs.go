package nes

// opBCS は BCS。C が 1 なら分岐する。
func opBCS(c *cpu, o *opcode, operand []byte) {
	c.branch(o, operand, c.flag(flagC))
}
