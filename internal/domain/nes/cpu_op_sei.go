package nes

// opSEI は SEI。P の I を 1 にする。I を変える前に割り込みを確かめるので、効くのは次の命令のあと。
func opSEI(c *cpu, o *opcode, operand []byte) int {
	c.delayIRQPoll()
	c.setFlag(flagI, true)
	return o.cycles
}
