package nes

// opBCC は BCC。C が 0 なら分岐する。
func opBCC(c *cpu, o *opcode, operand []byte) int {
	cycles := o.cycles
	addr, _ := c.address(o.mode, operand)
	if !c.flag(flagC) {
		c.pc = addr
		cycles++
	}
	return cycles
}
