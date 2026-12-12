package gb

// executeCB は $CB 前置の命令。op の bit 7〜6 が種類（0: ローテート・シフト、1: BIT、2: RES、3: SET）、
// bit 5〜3 が番号（ローテート・シフトの種類か、ビットの位置）、bit 2〜0 がオペランド。
func (c *cpu) executeCB(op byte) {
	y := op >> 3 & 7
	z := op & 7
	switch op >> 6 {
	case 0:
		r := c.rotateShift(y, c.r8(z))
		c.setR8(z, r)
		c.f |= zeroFlag(r) // CB のローテート・シフトは Z を結果で決める
	case 1: // BIT
		v := c.r8(z)
		c.f = c.f&flagC | boolFlag(v&(1<<y) == 0, flagZ) | flagH
	case 2: // RES
		c.setR8(z, c.r8(z)&^(1<<y))
	default: // SET
		c.setR8(z, c.r8(z)|1<<y)
	}
}

// rotateShift はローテート・シフト（番号 i が RLC・RRC・RL・RR・SLA・SRA・SWAP・SRL）。
// 結果を返し、Z = 0、N = 0、H = 0、C = 外へ出たビット（SWAP は 0）にする。CB の命令は、呼ぶ側で Z を結果から決め直す。
func (c *cpu) rotateShift(i, v byte) byte {
	var r byte
	var out bool
	switch i & 7 {
	case 0: // RLC
		r, out = v<<1|v>>7, v&0x80 != 0
	case 1: // RRC
		r, out = v>>1|v<<7, v&0x01 != 0
	case 2: // RL
		r, out = v<<1|c.carry(), v&0x80 != 0
	case 3: // RR
		r, out = v>>1|c.carry()<<7, v&0x01 != 0
	case 4: // SLA
		r, out = v<<1, v&0x80 != 0
	case 5: // SRA（bit 7 はそのまま）
		r, out = v>>1|v&0x80, v&0x01 != 0
	case 6: // SWAP
		r = v<<4 | v>>4
	default: // SRL
		r, out = v>>1, v&0x01 != 0
	}
	c.f = boolFlag(out, flagC)
	return r
}
