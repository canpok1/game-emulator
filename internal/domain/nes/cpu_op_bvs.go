package nes

// opBVS は BVS。V が 1なら分岐する。
func opBVS(c *cpu, o *opcode, operand []byte) int {
	return c.branch(o, operand, c.flag(flagV))
}
