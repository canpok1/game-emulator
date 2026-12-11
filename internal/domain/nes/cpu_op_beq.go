package nes

// opBEQ は BEQ。Z が 1なら分岐する。
func opBEQ(c *cpu, o *opcode, operand []byte) int {
	return c.branch(o, operand, c.flag(flagZ))
}
