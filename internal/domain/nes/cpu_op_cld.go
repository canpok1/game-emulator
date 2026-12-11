package nes

// opCLD は CLD。P の D を 0 にする。
func opCLD(c *cpu, o *opcode, operand []byte) int {
	c.setFlag(flagD, false)
	return o.cycles
}
