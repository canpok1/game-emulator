package nes

// opBMI は BMI。N が 1 なら分岐する。
func opBMI(c *cpu, o *opcode, operand []byte) int {
	cycles := o.cycles
	addr, _ := c.address(o.mode, operand)
	if c.flag(flagN) {
		c.pc = addr
		cycles++
	}
	return cycles
}
