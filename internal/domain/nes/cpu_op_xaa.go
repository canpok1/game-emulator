package nes

// opXAA は XAA。非公式。(A OR 定数) AND X AND #i を A に入れる。
func opXAA(c *cpu, o *opcode, operand []byte) int {
	b := operand[0]
	c.traceData(b)
	c.a = (c.a | unstableMagic) & c.x & b
	c.setNZ(c.a)
	return o.cycles
}
