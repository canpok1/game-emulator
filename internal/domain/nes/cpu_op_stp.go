package nes

// stpIdleCycles は STP で、オペコードと次のバイトを読んだあとに止まるまでの、バスに触らないサイクル数（命令全体で 4 サイクル）。
const stpIdleCycles = 2

// opSTP は STP。非公式（JAM）。CPU を止める。RESET まで命令も NMI・IRQ も受け付けない。
func opSTP(c *cpu, o *opcode, operand []byte) {
	for range stpIdleCycles {
		c.idle()
	}
	c.jammed = true
}
