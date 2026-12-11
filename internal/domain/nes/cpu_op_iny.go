package nes

// opINY は INY。Y に 1 を足す。
func opINY(c *cpu, o *opcode, operand []byte) {
	c.y++
	c.setNZ(c.y)
}
