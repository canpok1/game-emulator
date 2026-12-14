package nes

// 仕様: docs/spec/nes/cpu.md#非公式命令

// unstableMagic は XAA（ANE）の (A OR 定数) の定数。実機では CPU の個体や温度で変わる（$00・$EE・$FF など）ので $FF とする。
const unstableMagic byte = 0xFF

// stpIdleCycles は STP で、オペコードと次のバイトを読んだあとに止まるまでの、バスに触らないサイクル数（命令全体で 4 サイクル）。
const stpIdleCycles = 2

// opSLO は SLO。M を左へずらして書き（ASL）、A に OR する。
func opSLO(c *cpu, o *opcode, operand []byte) {
	c.ora(c.modify(o, operand, asl))
}

// opRLA は RLA。M を C を通して左へ回して書き（ROL）、A に AND する。
func opRLA(c *cpu, o *opcode, operand []byte) {
	c.and(c.modify(o, operand, rol))
}

// opSRE は SRE。M を右へずらして書き（LSR）、A に XOR する。
func opSRE(c *cpu, o *opcode, operand []byte) {
	c.eor(c.modify(o, operand, lsr))
}

// opRRA は RRA。M を C を通して右へ回して書き（ROR）、A に足す（ADC）。
func opRRA(c *cpu, o *opcode, operand []byte) {
	c.addWithCarry(c.modify(o, operand, ror))
}

// opDCP は DCP。M から 1 を引いて書き（DEC）、A と比べる（CMP）。
func opDCP(c *cpu, o *opcode, operand []byte) {
	ans := c.modify(o, operand, decrement)
	c.compare(c.a, ans)
}

// opISC は ISC（実行ログでは nestest.log と同じく ISB と書く）。M に 1 を足して書き（INC）、A から引く（SBC）。
func opISC(c *cpu, o *opcode, operand []byte) {
	c.addWithCarry(^c.modify(o, operand, increment))
}

// opLAX は LAX。M を A と X に入れる。即値（$AB）は (A OR 定数) AND #i を入れる（定数は unstableMagic）。
func opLAX(c *cpu, o *opcode, operand []byte) {
	b := c.operandValue(o.mode, operand)
	if o.mode == modeImmediate {
		b &= c.a | unstableMagic
		c.traceData(b)
	}
	c.a = b
	c.x = b
	c.setNZ(b)
}

// opSAX は SAX。A AND X を M に書く。
func opSAX(c *cpu, o *opcode, operand []byte) {
	c.store(o, operand, c.a&c.x)
}

// opLAS は LAS。M AND S を A・X・S に入れる。
func opLAS(c *cpu, o *opcode, operand []byte) {
	ans := c.operandValue(o.mode, operand) & c.s
	c.a, c.x, c.s = ans, ans, ans
	c.setNZ(ans)
}

// opANC は ANC。A AND #i。C に結果の bit 7 を入れる。
func opANC(c *cpu, o *opcode, operand []byte) {
	c.and(c.operandValue(o.mode, operand))
	c.setFlag(flagC, c.flag(flagN))
}

// opALR は ALR。A AND #i を1ビット右へずらす（LSR）。
func opALR(c *cpu, o *opcode, operand []byte) {
	c.a = lsr(c, c.a&c.operandValue(o.mode, operand))
	c.setNZ(c.a)
}

// opARR は ARR。A AND #i を C を通して右へ回し、bit 6・bit 5 から C・V を決める。
func opARR(c *cpu, o *opcode, operand []byte) {
	ans := (c.a&c.operandValue(o.mode, operand))>>1 | (c.p&flagC)<<7
	c.a = ans
	c.setNZ(ans)
	bit6 := ans >> 6 & 0x01
	bit5 := ans >> 5 & 0x01
	c.setFlag(flagC, bit6 == 0x01)
	c.setFlag(flagV, bit6^bit5 == 0x01)
}

// opAXS は AXS。(A AND X) - #i を X に入れる（借りは見ない）。
func opAXS(c *cpu, o *opcode, operand []byte) {
	b := c.operandValue(o.mode, operand)
	ax := c.a & c.x
	c.x = ax - b
	c.setNZ(c.x)
	c.setFlag(flagC, ax >= b)
}

// opXAA は XAA。(A OR 定数) AND X AND #i を A に入れる。
func opXAA(c *cpu, o *opcode, operand []byte) {
	c.a = (c.a | unstableMagic) & c.x & c.operandValue(o.mode, operand)
	c.setNZ(c.a)
}

// opAHX は AHX（SHA）。A AND X AND (アドレスの上位 + 1) を書く。
func opAHX(c *cpu, o *opcode, operand []byte) {
	c.storeANDedWithHigh(o.mode, operand, c.a&c.x, c.y)
}

// opSHX は SHX。X AND (アドレスの上位 + 1) を書く。
func opSHX(c *cpu, o *opcode, operand []byte) {
	c.storeANDedWithHigh(o.mode, operand, c.x, c.y)
}

// opSHY は SHY。Y AND (アドレスの上位 + 1) を書く。
func opSHY(c *cpu, o *opcode, operand []byte) {
	c.storeANDedWithHigh(o.mode, operand, c.y, c.x)
}

// opTAS は TAS。A AND X を S に入れ、A AND X AND (アドレスの上位 + 1) を書く。
func opTAS(c *cpu, o *opcode, operand []byte) {
	ax := c.a & c.x
	c.s = ax
	c.storeANDedWithHigh(o.mode, operand, ax, c.y)
}

// storeANDedWithHigh は AHX（SHA）・SHX・SHY・TAS の書き込み。
// value AND (オペランドのアドレスの上位バイト + 1) を書く。index を足してページをまたいだときは、
// 書き込み先の上位バイトも書く値に置き換わる。
// 書き込みの直前のサイクルが DMA で止まっていたときは、上位バイト + 1 を AND しない
// （AccuracyCoin の SH* のテストのコメント。SHX・SHY は STX・STY と、SHA・TAS は A AND X を書くのと同じになる）。
// writeAddress の最後のバスの読み書きは必ず実効アドレスのダミーの読み出しなので、そのすぐあとの lastReadHalted で判定できる。
// ページをまたいだときの書き込み先の上位バイトも、AND が抜けた書く値にしている（DMA と組み合わせた実機の動きは確かめていない）。
func (c *cpu) storeANDedWithHigh(mode addressingMode, operand []byte, value, index byte) {
	addr, pageCrossed := c.writeAddress(mode, operand)
	base := addr - uint16(index)
	mask := byte(base>>8) + 1
	if c.lastReadHalted {
		mask = 0xFF
	}
	data := value & mask
	if pageCrossed {
		addr = uint16(data)<<8 | addr&0x00FF
	}
	c.traceData(data)
	c.write(addr, data)
}

// opSTP は STP（JAM）。CPU を止める。RESET まで命令も NMI・IRQ も受け付けない。
func opSTP(c *cpu, _ *opcode, _ []byte) {
	for range stpIdleCycles {
		c.idle()
	}
	c.jammed = true
}
