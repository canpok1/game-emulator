package nes

// opBVC は BVC。V が 0 なら分岐する。
func opBVC(c *cpu, o *opcode, operand []byte) int {
	return c.branch(o, operand, !c.flag(flagV))
}
