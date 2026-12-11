package nes

// opRTI は RTI。割り込みから戻る。P、PC の順に下ろす。P の bit 4（B）と bit 5 は無視する。
func opRTI(c *cpu, o *opcode, operand []byte) int {
	c.readStack()
	c.p = c.pop()&^flagB | flagR
	l := c.pop()
	h := c.pop()
	c.pc = uint16(h)<<8 | uint16(l)
	return o.cycles
}
