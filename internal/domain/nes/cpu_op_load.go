package nes

// 仕様: docs/spec/nes/cpu.md

// 読み込み・書き込み・レジスタどうしの転送の命令。

// opLDA は LDA。M を A に入れる。
func opLDA(c *cpu, o *opcode, operand []byte) {
	c.a = c.operandValue(o.mode, operand)
	c.setNZ(c.a)
}

// opLDX は LDX。M を X に入れる。
func opLDX(c *cpu, o *opcode, operand []byte) {
	c.x = c.operandValue(o.mode, operand)
	c.setNZ(c.x)
}

// opLDY は LDY。M を Y に入れる。
func opLDY(c *cpu, o *opcode, operand []byte) {
	c.y = c.operandValue(o.mode, operand)
	c.setNZ(c.y)
}

// store は書き込みの命令の共通の手順。v を M に書く。
func (c *cpu) store(o *opcode, operand []byte, v byte) {
	addr, _ := c.writeAddress(o.mode, operand)
	c.tracePeek(addr)
	c.write(addr, v)
}

// opSTA は STA。A を M に書く。
func opSTA(c *cpu, o *opcode, operand []byte) {
	c.store(o, operand, c.a)
}

// opSTX は STX。X を M に書く。
func opSTX(c *cpu, o *opcode, operand []byte) {
	c.store(o, operand, c.x)
}

// opSTY は STY。Y を M に書く。
func opSTY(c *cpu, o *opcode, operand []byte) {
	c.store(o, operand, c.y)
}

// opTAX は TAX。A を X に写す。
func opTAX(c *cpu, _ *opcode, _ []byte) {
	c.x = c.a
	c.setNZ(c.x)
}

// opTAY は TAY。A を Y に写す。
func opTAY(c *cpu, _ *opcode, _ []byte) {
	c.y = c.a
	c.setNZ(c.y)
}

// opTSX は TSX。S を X に写す。
func opTSX(c *cpu, _ *opcode, _ []byte) {
	c.x = c.s
	c.setNZ(c.x)
}

// opTXA は TXA。X を A に写す。
func opTXA(c *cpu, _ *opcode, _ []byte) {
	c.a = c.x
	c.setNZ(c.a)
}

// opTXS は TXS。X を S に写す（フラグは変えない）。
func opTXS(c *cpu, _ *opcode, _ []byte) {
	c.s = c.x
}

// opTYA は TYA。Y を A に写す。
func opTYA(c *cpu, _ *opcode, _ []byte) {
	c.a = c.y
	c.setNZ(c.a)
}
