package nes

// opBEQ は BEQ。Z が 1 なら分岐する。
func opBEQ(c *cpu, o *opcode, operand []byte) int {
	cycles := o.cycles
	addr, pageCrossed := c.address(o.mode, operand)
	if c.flag(flagZ) {
		c.pc = addr
		cycles++
		if pageCrossed {
			cycles++
		}
	}
	return cycles
}
