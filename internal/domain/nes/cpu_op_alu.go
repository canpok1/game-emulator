package nes

// 仕様: docs/spec/nes/cpu.md

// 演算・比較の命令と、レジスタの増減の命令。演算の本体（ora・and・eor・compare）は非公式の命令も使う。

// ora は A OR b を A に入れる。
func (c *cpu) ora(b byte) {
	c.a |= b
	c.setNZ(c.a)
}

// and は A AND b を A に入れる。
func (c *cpu) and(b byte) {
	c.a &= b
	c.setNZ(c.a)
}

// eor は A XOR b を A に入れる。
func (c *cpu) eor(b byte) {
	c.a ^= b
	c.setNZ(c.a)
}

// compare は reg - b で N・Z・C を決める。
func (c *cpu) compare(reg, b byte) {
	c.setNZ(reg - b)
	c.setFlag(flagC, reg >= b)
}

// opORA は ORA。A OR M を A に入れる。
func opORA(c *cpu, o *opcode, operand []byte) {
	c.ora(c.operandValue(o.mode, operand))
}

// opAND は AND。A AND M を A に入れる。
func opAND(c *cpu, o *opcode, operand []byte) {
	c.and(c.operandValue(o.mode, operand))
}

// opEOR は EOR。A XOR M を A に入れる。
func opEOR(c *cpu, o *opcode, operand []byte) {
	c.eor(c.operandValue(o.mode, operand))
}

// opADC は ADC。A + M + C を A に入れる（10進モードは無い）。
func opADC(c *cpu, o *opcode, operand []byte) {
	c.addWithCarry(c.operandValue(o.mode, operand))
}

// opSBC は SBC。A - M - (1 - C) を A に入れる（10進モードは無い）。
func opSBC(c *cpu, o *opcode, operand []byte) {
	c.addWithCarry(^c.operandValue(o.mode, operand))
}

// opCMP は CMP。A - M で N・Z・C を決める。
func opCMP(c *cpu, o *opcode, operand []byte) {
	c.compare(c.a, c.operandValue(o.mode, operand))
}

// opCPX は CPX。X - M で N・Z・C を決める。
func opCPX(c *cpu, o *opcode, operand []byte) {
	c.compare(c.x, c.operandValue(o.mode, operand))
}

// opCPY は CPY。Y - M で N・Z・C を決める。
func opCPY(c *cpu, o *opcode, operand []byte) {
	c.compare(c.y, c.operandValue(o.mode, operand))
}

// opBIT は BIT。A AND M で Z を、M の bit 7・bit 6 で N・V を決める。
func opBIT(c *cpu, o *opcode, operand []byte) {
	addr, _ := c.address(o.mode, operand)
	b := c.read(addr)
	c.traceData(b)
	c.setFlag(flagZ, c.a&b == 0)
	c.setFlag(flagN, b&0x80 != 0)
	c.setFlag(flagV, b&0x40 != 0)
}

// opINX は INX。X に 1 を足す。
func opINX(c *cpu, _ *opcode, _ []byte) {
	c.x++
	c.setNZ(c.x)
}

// opINY は INY。Y に 1 を足す。
func opINY(c *cpu, _ *opcode, _ []byte) {
	c.y++
	c.setNZ(c.y)
}

// opDEX は DEX。X から 1 を引く。
func opDEX(c *cpu, _ *opcode, _ []byte) {
	c.x--
	c.setNZ(c.x)
}

// opDEY は DEY。Y から 1 を引く。
func opDEY(c *cpu, _ *opcode, _ []byte) {
	c.y--
	c.setNZ(c.y)
}
