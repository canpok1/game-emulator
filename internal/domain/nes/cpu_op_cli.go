package nes

// opCLI は CLI。P の I を 0 にする。
func opCLI(c *cpu, o *opcode, operand []byte) int {
	c.setFlag(flagI, false)
	return o.cycles
}
