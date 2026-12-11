package nes

// opPLP は PLP。P を下ろす。bit 4（B）と bit 5 は CPU の中に無いので無視する。
// I を変える前に割り込みを確かめるので、I の変化が効くのは次の命令のあと。
func opPLP(c *cpu, o *opcode, operand []byte) int {
	c.delayIRQPoll()
	c.readStack()
	c.p = c.pop()&^flagB | flagR
	return o.cycles
}
