package nes

// opPHA は PHA。A を積む。
func opPHA(c *cpu, o *opcode, operand []byte) int {
	c.push(c.a)
	return o.cycles
}
