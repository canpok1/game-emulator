package nes

// opSHX は SHX。非公式。X AND (アドレスの上位 + 1) を書く。
func opSHX(c *cpu, o *opcode, operand []byte) int {
	c.storeANDedWithHigh(o.mode, operand, c.x, c.y)
	return o.cycles
}
