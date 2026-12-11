package nes

// opBVS は BVS。V が 1 なら分岐する。
func opBVS(c *cpu, o *opcode, operand []byte) int {
	cycles := o.cycles
	addr, _ := c.address(o.mode, operand)
	if c.flag(flagV) {
		c.pc = addr
		cycles++
	}
	return cycles
}
