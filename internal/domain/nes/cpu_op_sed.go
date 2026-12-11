package nes

// opSED は SED。P の D を 1 にする。
func opSED(c *cpu, o *opcode, operand []byte) {
	c.setFlag(flagD, true)
}
