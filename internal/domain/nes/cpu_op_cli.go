package nes

// opCLI は CLI。P の I を 0 にする。I を変える前に割り込みを確かめるので、効くのは次の命令のあと。
func opCLI(c *cpu, o *opcode, operand []byte) int {
	c.delayIRQPoll()
	c.setFlag(flagI, false)
	return o.cycles
}
