package nes

// opBMI は BMI。N が 1 なら分岐する。
func opBMI(c *cpu, o *opcode, operand []byte) int {
	return c.branch(o, operand, c.flag(flagN))
}
