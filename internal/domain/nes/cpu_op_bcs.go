package nes

// opBCS は BCS。C が 1 なら分岐する。
func opBCS(c *cpu, o *opcode, operand []byte) int {
	cycles := o.cycles
	addr, _ := c.address(o.mode, operand)
	if c.flag(flagC) {
		c.pc = addr
		cycles++
	}
	return cycles
}
