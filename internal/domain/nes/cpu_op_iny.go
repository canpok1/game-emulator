package nes

// opINY は INY。Y に 1 を足す。
func opINY(c *cpu, o *opcode, operand []byte) int {
	c.y++
	c.setNZ(c.y)
	return o.cycles
}
