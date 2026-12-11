package nes

// 仕様: docs/spec/nes/cpu.md

// 分岐・ジャンプ・サブルーチン・割り込みから戻る命令。

// branchIf は、P のビット f が set と同じなら分岐する分岐命令を作る。
func branchIf(f byte, set bool) opFunc {
	return func(c *cpu, o *opcode, operand []byte) {
		c.branch(o, operand, c.flag(f) == set)
	}
}

// 分岐命令。
var (
	opBPL = branchIf(flagN, false) // N が 0 なら分岐する
	opBMI = branchIf(flagN, true)  // N が 1 なら分岐する
	opBVC = branchIf(flagV, false) // V が 0 なら分岐する
	opBVS = branchIf(flagV, true)  // V が 1 なら分岐する
	opBCC = branchIf(flagC, false) // C が 0 なら分岐する
	opBCS = branchIf(flagC, true)  // C が 1 なら分岐する
	opBNE = branchIf(flagZ, false) // Z が 0 なら分岐する
	opBEQ = branchIf(flagZ, true)  // Z が 1 なら分岐する
)

// opJMP は JMP。実効アドレスへ飛ぶ。
func opJMP(c *cpu, o *opcode, operand []byte) {
	addr, _ := c.address(o.mode, operand)
	c.pc = addr
}

// opJSR は JSR。戻り先 - 1 を積んでサブルーチンへ飛ぶ。
// operand は下位バイトだけ。実機と同じく、戻り先を積んだあとで上位バイトを読む（データバスに最後に残るのは上位バイト。
// スタックに置いたコードでは、積んだ値で書き換わった上位バイトを読む）。
func opJSR(c *cpu, _ *opcode, operand []byte) {
	// 6502 の仕様：戻り先の1つ前のアドレス（いま PC が指している、上位バイトのアドレス）を積む
	pc := c.pc
	// 積む前に、スタックを読んで捨てるサイクルが1つある
	c.readStack()
	c.push(byte(pc >> 8))
	c.push(byte(pc))
	h := c.fetch()
	addr := uint16(h)<<8 | uint16(operand[0])
	c.traceAddress(addr)
	c.pc = addr
}

// opRTS は RTS。積んだアドレス + 1 へ戻る。
func opRTS(c *cpu, _ *opcode, _ []byte) {
	c.readStack()
	l := c.pop()
	h := c.pop()
	c.pc = uint16(h)<<8 | uint16(l)
	// 戻り先の1つ前（JSR のオペランドの上位バイト）を読んで捨ててから PC を進める
	c.read(c.pc)
	c.pc++
}

// opBRK は BRK。ソフトウェア割り込み。PC + 2 と P（B = 1）を積み、IRQ のベクタへ飛ぶ。
func opBRK(c *cpu, _ *opcode, _ []byte) {
	// BRK の次の1バイトは読み飛ばす（戻り先は BRK の2バイト後）
	c.pc++
	// スタックに積む P は B（bit 4）と bit 5 を 1 にする。積むあいだに NMI が来ると NMI のベクタへ行く
	c.pushInterrupt(vectorIRQ, c.p|flagB|flagR)
}

// opRTI は RTI。割り込みから戻る。P、PC の順に下ろす。P の bit 4（B）と bit 5 は無視する。
func opRTI(c *cpu, _ *opcode, _ []byte) {
	c.readStack()
	c.p = c.pop()&^flagB | flagR
	l := c.pop()
	h := c.pop()
	c.pc = uint16(h)<<8 | uint16(l)
}
