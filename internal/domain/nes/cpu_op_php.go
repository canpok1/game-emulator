package nes

// opPHP は PHP。P を積む（B を 1 にして積む）。
func opPHP(c *cpu, o *opcode, operand []byte) int {
	c.push(c.p | flagB)
	return o.cycles
}
