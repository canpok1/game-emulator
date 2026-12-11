package nes

// opINX は INX。X に 1 を足す。
func opINX(c *cpu, o *opcode, operand []byte) int {
	c.x++
	c.setNZ(c.x)
	return o.cycles
}
