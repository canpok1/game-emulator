package nes

// opRTI は RTI。割り込みから戻る。P、PC の順に下ろす。
func opRTI(c *cpu, o *opcode, operand []byte) int {
	c.p = c.pop()
	l := c.pop()
	h := c.pop()
	c.pc = uint16(h)<<8 | uint16(l)
	return o.cycles
}
