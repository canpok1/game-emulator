package nes

// 仕様: docs/spec/nes/cpu.md

// スタックの命令・フラグの命令・NOP。

// opPHA は PHA。A を積む。
func opPHA(c *cpu, _ *opcode, _ []byte) {
	c.push(c.a)
}

// opPHP は PHP。P を積む（B と bit 5 を 1 にして積む）。
func opPHP(c *cpu, _ *opcode, _ []byte) {
	c.push(c.p | flagB | flagR)
}

// opPLA は PLA。A を下ろす。
func opPLA(c *cpu, _ *opcode, _ []byte) {
	c.readStack()
	c.a = c.pop()
	c.setNZ(c.a)
}

// opPLP は PLP。P を下ろす。bit 4（B）と bit 5 は CPU の中に無いので無視する。
// I を変える前に割り込みを確かめるので、I の変化が効くのは次の命令のあと。
func opPLP(c *cpu, _ *opcode, _ []byte) {
	c.readStack()
	c.p = c.pop()&^flagB | flagR
}

// setFlagTo は、P のビット f を v にするフラグの命令を作る。
func setFlagTo(f byte, v bool) opFunc {
	return func(c *cpu, _ *opcode, _ []byte) {
		c.setFlag(f, v)
	}
}

// フラグの命令。CLI・SEI は I を変える前に割り込みを確かめるので、効くのは次の命令のあと。
var (
	opCLC = setFlagTo(flagC, false)
	opSEC = setFlagTo(flagC, true)
	opCLI = setFlagTo(flagI, false)
	opSEI = setFlagTo(flagI, true)
	opCLV = setFlagTo(flagV, false)
	opCLD = setFlagTo(flagD, false)
	opSED = setFlagTo(flagD, true)
)

// opNOP は NOP。何もしない。オペランドのアドレスがあれば、そこを読んで捨てる（読むと状態が変わるレジスタは変わる）。
func opNOP(c *cpu, o *opcode, operand []byte) {
	switch o.mode {
	case modeImmediate:
		c.traceData(operand[0])
	case modeImplied, modeAccumulator:
	default:
		addr, _ := c.address(o.mode, operand)
		c.traceData(c.read(addr))
	}
}
