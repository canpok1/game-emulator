package nes

// opTAS は TAS。非公式。A AND X を S に入れ、A AND X AND (アドレスの上位 + 1) を書く。
func opTAS(c *cpu, o *opcode, operand []byte) int {
	ax := c.a & c.x
	c.s = ax
	c.storeANDedWithHigh(o.mode, operand, ax, c.y)
	return o.cycles
}
