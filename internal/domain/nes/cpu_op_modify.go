package nes

// 仕様: docs/spec/nes/cpu.md

// 読み書きする命令（シフト・回転・増減）。値の変えかた（asl・lsr・rol・ror）は非公式の命令も使う。

// modify は読み書きする命令の共通の手順。A（アキュムレータのモード）か M を f で変えて書き戻し、書いた値を返す。
// M なら、読んだ値をそのまま一度書き戻してから（ダミーの書き込み）、変えた値を書く。
func (c *cpu) modify(o *opcode, operand []byte, f func(*cpu, byte) byte) byte {
	if o.mode == modeAccumulator {
		c.traceData(c.a)
		c.a = f(c, c.a)
		return c.a
	}
	addr, _ := c.writeAddress(o.mode, operand)
	b := c.readForModify(addr)
	c.traceData(b)
	ans := f(c, b)
	c.write(addr, ans)
	return ans
}

// asl は b を 1 ビット左へずらす。あふれたビットは C へ。
func asl(c *cpu, b byte) byte {
	c.setFlag(flagC, b&0x80 != 0)
	return b << 1
}

// lsr は b を 1 ビット右へずらす。あふれたビットは C へ。
func lsr(c *cpu, b byte) byte {
	c.setFlag(flagC, b&0x01 != 0)
	return b >> 1
}

// rol は b を C を通して 1 ビット左へ回す。
func rol(c *cpu, b byte) byte {
	ans := b<<1 | c.p&flagC
	c.setFlag(flagC, b&0x80 != 0)
	return ans
}

// ror は b を C を通して 1 ビット右へ回す。
func ror(c *cpu, b byte) byte {
	ans := b>>1 | (c.p&flagC)<<7
	c.setFlag(flagC, b&0x01 != 0)
	return ans
}

// increment は b に 1 を足す。
func increment(_ *cpu, b byte) byte { return b + 1 }

// decrement は b から 1 を引く。
func decrement(_ *cpu, b byte) byte { return b - 1 }

// opASL は ASL。1ビット左へずらす。あふれたビットは C へ。
func opASL(c *cpu, o *opcode, operand []byte) {
	c.setNZ(c.modify(o, operand, asl))
}

// opLSR は LSR。1ビット右へずらす。あふれたビットは C へ。
func opLSR(c *cpu, o *opcode, operand []byte) {
	c.setNZ(c.modify(o, operand, lsr))
}

// opROL は ROL。C を通して1ビット左へ回す。
func opROL(c *cpu, o *opcode, operand []byte) {
	c.setNZ(c.modify(o, operand, rol))
}

// opROR は ROR。C を通して1ビット右へ回す。
func opROR(c *cpu, o *opcode, operand []byte) {
	c.setNZ(c.modify(o, operand, ror))
}

// opINC は INC。M に 1 を足す。
func opINC(c *cpu, o *opcode, operand []byte) {
	c.setNZ(c.modify(o, operand, increment))
}

// opDEC は DEC。M から 1 を引く。
func opDEC(c *cpu, o *opcode, operand []byte) {
	c.setNZ(c.modify(o, operand, decrement))
}
