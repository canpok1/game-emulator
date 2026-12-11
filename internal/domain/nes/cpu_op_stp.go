package nes

// opSTP は STP。非公式（JAM）。CPU を止める。PC をこの命令に戻し、同じ命令を実行し続ける。
func opSTP(c *cpu, o *opcode, operand []byte) int {
	c.pc--
	return o.cycles
}
