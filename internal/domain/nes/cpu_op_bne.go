package nes

// opBNE は BNE。Z が 0 なら分岐する。
func opBNE(c *cpu, o *opcode, operand []byte) int {
	return c.branch(o, operand, !c.flag(flagZ))
}
