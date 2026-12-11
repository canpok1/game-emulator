package nes

// opCLV は CLV。P の V を 0 にする。
func opCLV(c *cpu, o *opcode, operand []byte) {
	c.setFlag(flagV, false)
}
