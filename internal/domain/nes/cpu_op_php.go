package nes

// opPHP は PHP。P を積む（B と bit 5 を 1 にして積む）。
func opPHP(c *cpu, o *opcode, operand []byte) int {
	c.push(c.p | flagB | flagR)
	return o.cycles
}
