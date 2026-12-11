package nes

// opBRK は BRK。ソフトウェア割り込み。PC + 2 と P（B = 1）を積み、IRQ のベクタへ飛ぶ。
func opBRK(c *cpu, o *opcode, operand []byte) int {
	// BRK の次の1バイトは読み飛ばす（戻り先は BRK の2バイト後）
	c.pc++
	// スタックに積む P は B（bit 4）と bit 5 を 1 にする。積むあいだに NMI が来ると NMI のベクタへ行く
	c.pushInterrupt(vectorIRQ, c.p|flagB|flagR)
	return o.cycles
}
