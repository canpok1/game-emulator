package nes

// opBPL は BPL。N が 0 なら分岐する。
func opBPL(c *cpu, o *opcode, operand []byte) int {
	cycles := o.cycles
	addr, _ := c.address(o.mode, operand)
	if !c.flag(flagN) {
		c.pc = addr
		cycles++
	}
	return cycles
}
