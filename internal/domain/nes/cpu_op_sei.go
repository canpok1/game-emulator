package nes

// opSEI は SEI。P の I を 1 にする。
func opSEI(c *cpu, o *opcode, operand []byte) int {
	c.setFlag(flagI, true)
	return o.cycles
}
