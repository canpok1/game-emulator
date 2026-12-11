package nes

// opBNE は BNE。Z が 0 なら分岐する。
func opBNE(c *cpu, o *opcode, operand []byte) int {
	cycles := o.cycles
	addr, _ := c.address(o.mode, operand)
	if !c.flag(flagZ) {
		c.pc = addr
		cycles++
	}
	return cycles
}
