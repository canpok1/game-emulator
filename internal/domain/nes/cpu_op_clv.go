package nes

// opCLV は CLV。P の V を 0 にする。
func opCLV(c *cpu, o *opcode, operand []byte) int {
	c.setFlag(flagV, false)
	return o.cycles
}
