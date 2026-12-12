package gb

// ldR8R8 は LD r8,r8（ブロック 1。bit 5〜3 が書き先、bit 2〜0 が読み元）。
func (c *cpu) ldR8R8(op byte) {
	c.setR8(op>>3&7, c.r8(op))
}

// ldIndirectA は [BC]・[DE]・[HL+]・[HL-] と A の読み書き（$02・$12・$22・$32 が書き込み、$0A・$1A・$2A・$3A が読み出し）。
func (c *cpu) ldIndirectA(op byte) {
	var addr uint16
	switch op >> 4 & 3 {
	case 0:
		addr = c.bc()
	case 1:
		addr = c.de()
	case 2:
		addr = c.hl()
		c.setHL(addr + 1)
	default:
		addr = c.hl()
		c.setHL(addr - 1)
	}
	if op&0x08 == 0 {
		c.bus.write(addr, c.a)
	} else {
		c.a = c.bus.read(addr)
	}
}

// ldA16SP は LD [a16],SP。SP の下位バイトを a16 に、上位バイトを a16+1 に書く。
func (c *cpu) ldA16SP() {
	addr := c.fetch16()
	c.bus.write(addr, byte(c.sp))
	c.bus.write(addr+1, byte(c.sp>>8))
}

// ldHigh は LDH [a8],A・LDH A,[a8]・LDH [C],A・LDH A,[C]・LD [a16],A・LD A,[a16]。
// LDH のアドレスは $FF00 + a8（または C）。オペコードの bit 4 が 0 なら A を書き、1 なら A に読む。
func (c *cpu) ldHigh(op byte) {
	var addr uint16
	switch op {
	case 0xE0, 0xF0:
		addr = 0xFF00 | uint16(c.fetch())
	case 0xE2, 0xF2:
		addr = 0xFF00 | uint16(c.c)
	default: // $EA・$FA
		addr = c.fetch16()
	}
	if op&0x10 == 0 {
		c.bus.write(addr, c.a)
	} else {
		c.a = c.bus.read(addr)
	}
}

// pushR16 は PUSH r16（番号 0〜3 が BC・DE・HL・AF）。積む前に何もしない 1 M サイクルがある。
func (c *cpu) pushR16(i byte) {
	v := c.af()
	if i != 3 {
		v = c.r16(i)
	}
	c.bus.idle()
	c.push(v)
}

// popR16 は POP r16（番号 0〜3 が BC・DE・HL・AF）。
func (c *cpu) popR16(i byte) {
	v := c.pop()
	if i == 3 {
		c.setAF(v)
		return
	}
	c.setR16(i, v)
}
