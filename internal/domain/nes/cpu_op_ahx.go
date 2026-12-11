package nes

// opAHX は AHX。非公式（SHA）。A AND X AND (アドレスの上位 + 1) を書く。
func opAHX(c *cpu, o *opcode, operand []byte) int {
	c.storeANDedWithHigh(o.mode, operand, c.a&c.x, c.y)
	return o.cycles
}
