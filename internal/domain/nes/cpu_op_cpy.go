package nes

// opCPY は CPY。Y - M で N・Z・C を決める。
func opCPY(c *cpu, o *opcode, operand []byte) {
	b := c.operandValue(o.mode, operand)
	c.setNZ(c.y - b)
	c.setFlag(flagC, c.y >= b)
}
