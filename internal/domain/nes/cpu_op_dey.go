package nes

// opDEY は DEY。Y に 1 を引く。
func opDEY(c *cpu, o *opcode, operand []byte) {
	c.y--
	c.setNZ(c.y)
}
