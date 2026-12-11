package nes

// opLAX は LAX。非公式。M を A と X に入れる。即値（$AB）は (A OR 定数) AND #i を入れる（定数は unstableMagic）。
func opLAX(c *cpu, o *opcode, operand []byte) int {
	b, extra := c.readOperand(o, operand)
	if o.mode == modeImmediate {
		b &= c.a | unstableMagic
		c.traceData(b)
	}
	c.a = b
	c.x = b
	c.setNZ(b)
	return o.cycles + extra
}
