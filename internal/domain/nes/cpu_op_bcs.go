package nes

// opBCS は BCS。C が 1なら分岐する。
func opBCS(c *cpu, o *opcode, operand []byte) int {
	return c.branch(o, operand, c.flag(flagC))
}
