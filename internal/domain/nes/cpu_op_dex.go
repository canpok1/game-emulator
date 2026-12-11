package nes

// opDEX は DEX。X に 1 を引く。
func opDEX(c *cpu, o *opcode, operand []byte) int {
	c.x--
	c.setNZ(c.x)
	return o.cycles
}
