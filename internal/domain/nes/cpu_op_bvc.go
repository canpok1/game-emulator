package nes

// opBVC は BVC。V が 0 なら分岐する。
func opBVC(c *cpu, o *opcode, operand []byte) int {
	cycles := o.cycles
	addr, _ := c.address(o.mode, operand)
	if !c.flag(flagV) {
		c.pc = addr
		cycles++
	}
	return cycles
}
