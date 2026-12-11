package nes

// opBRK は BRK。ソフトウェア割り込み。PC + 2 と P（B = 1）を積み、IRQ のベクタへ飛ぶ。
func opBRK(c *cpu, o *opcode, operand []byte) int {
	// BRK の次の1バイトは読み飛ばす（戻り先は BRK の2バイト後）
	c.pc++
	c.push(byte(c.pc >> 8))
	c.push(byte(c.pc))
	// スタックに積む P は B（bit 4）と bit 5 を 1 にする
	c.push(c.p | flagB | flagR)
	c.p |= flagI
	c.pc = c.readWord(vectorIRQ)
	return o.cycles
}
