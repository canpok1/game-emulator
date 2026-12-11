package nes

// opBCC は BCC。C が 0なら分岐する。
func opBCC(c *cpu, o *opcode, operand []byte) int {
	return c.branch(o, operand, !c.flag(flagC))
}
