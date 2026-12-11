package nes

// opSEC は SEC。P の C を 1 にする。
func opSEC(c *cpu, o *opcode, operand []byte) {
	c.setFlag(flagC, true)
}
