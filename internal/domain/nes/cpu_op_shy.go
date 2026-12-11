package nes

// opSHY は SHY。非公式。Y AND (アドレスの上位 + 1) を書く。
func opSHY(c *cpu, o *opcode, operand []byte) int {
	c.storeANDedWithHigh(o.mode, operand, c.y, c.x)
	return o.cycles
}
