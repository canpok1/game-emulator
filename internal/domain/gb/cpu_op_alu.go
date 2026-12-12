package gb

// alu は A と v の演算。番号 i（0〜7）が ADD・ADC・SUB・SBC・AND・XOR・OR・CP。
func (c *cpu) alu(i, v byte) {
	switch i & 7 {
	case 0:
		c.a = c.add8(v, 0)
	case 1:
		c.a = c.add8(v, c.carry())
	case 2:
		c.a = c.sub8(v, 0)
	case 3:
		c.a = c.sub8(v, c.carry())
	case 4:
		c.a &= v
		c.setFlags(c.a == 0, false, true, false)
	case 5:
		c.a ^= v
		c.setFlags(c.a == 0, false, false, false)
	case 6:
		c.a |= v
		c.setFlags(c.a == 0, false, false, false)
	default:
		c.sub8(v, 0) // CP は A を変えずにフラグだけ決める
	}
}

// carry は C フラグを 0 か 1 で返す。
func (c *cpu) carry() byte {
	if c.flag(flagC) {
		return 1
	}
	return 0
}

// add8 は A + v + cy を返し、フラグを決める。
func (c *cpu) add8(v, cy byte) byte {
	sum := uint16(c.a) + uint16(v) + uint16(cy)
	r := byte(sum)
	c.setFlags(r == 0, false, (c.a&0x0F)+(v&0x0F)+cy > 0x0F, sum > 0xFF)
	return r
}

// sub8 は A − v − cy を返し、フラグを決める（借りがあると H・C が 1）。
func (c *cpu) sub8(v, cy byte) byte {
	diff := int(c.a) - int(v) - int(cy)
	r := byte(diff)
	c.setFlags(r == 0, true, int(c.a&0x0F)-int(v&0x0F)-int(cy) < 0, diff < 0)
	return r
}

// inc8 は v + 1 を返す。C は変えない。
func (c *cpu) inc8(v byte) byte {
	r := v + 1
	c.f = c.f&flagC | zeroFlag(r) | boolFlag(v&0x0F == 0x0F, flagH)
	return r
}

// dec8 は v − 1 を返す。C は変えない。
func (c *cpu) dec8(v byte) byte {
	r := v - 1
	c.f = c.f&flagC | zeroFlag(r) | flagN | boolFlag(v&0x0F == 0x00, flagH)
	return r
}

// zeroFlag は v が 0 なら flagZ を返す。
func zeroFlag(v byte) byte {
	return boolFlag(v == 0, flagZ)
}

// boolFlag は b が true なら m を、false なら 0 を返す。
func boolFlag(b bool, m byte) byte {
	if b {
		return m
	}
	return 0
}

// incDecR16 は INC r16（$03・$13・$23・$33）と DEC r16（$0B・$1B・$2B・$3B）。フラグは変えない。
func (c *cpu) incDecR16(op byte) {
	i := op >> 4 & 3
	v := c.r16(i)
	if op&0x08 == 0 {
		v++
	} else {
		v--
	}
	c.bus.idle()
	c.setR16(i, v)
}

// addHL は ADD HL,r16。Z は変えず、N = 0、H は bit 11 から、C は bit 15 からの桁上がり。
func (c *cpu) addHL(v uint16) {
	hl := c.hl()
	sum := uint32(hl) + uint32(v)
	c.f = c.f&flagZ | boolFlag((hl&0x0FFF)+(v&0x0FFF) > 0x0FFF, flagH) | boolFlag(sum > 0xFFFF, flagC)
	c.bus.idle()
	c.setHL(uint16(sum))
}

// spPlusE8 は即値 e8（符号付き）を読み、SP + e8 を返す。Z = 0、N = 0 で、H・C は SP の下位バイトと e8 を
// 符号なしの 8 ビットとして足したときの bit 3・bit 7 からの桁上がり。
func (c *cpu) spPlusE8() uint16 {
	e := c.fetch()
	sp := c.sp
	c.setFlags(false, false, (sp&0x0F)+uint16(e&0x0F) > 0x0F, (sp&0xFF)+uint16(e) > 0xFF)
	return sp + uint16(int8(e))
}

// addSPE8 は ADD SP,e8。即値を読んだあと、何もしない M サイクルが 2 回ある（4 M サイクル）。
func (c *cpu) addSPE8() {
	v := c.spPlusE8()
	c.bus.idle()
	c.bus.idle()
	c.sp = v
}

// ldHLSPE8 は LD HL,SP+e8。即値を読んだあと、何もしない M サイクルが 1 回ある（3 M サイクル。ADD SP,e8 より 1 少ない）。
func (c *cpu) ldHLSPE8() {
	v := c.spPlusE8()
	c.bus.idle()
	c.setHL(v)
}

// accumulatorOp は A とフラグだけを相手にするブロック 0 の命令（bit 5〜3 の番号 i が RLCA・RRCA・RLA・RRA・DAA・CPL・SCF・CCF）。
func (c *cpu) accumulatorOp(i byte) {
	switch i {
	case 0, 1, 2, 3: // RLCA・RRCA・RLA・RRA は CB の RLC・RRC・RL・RR と同じ計算。Z は結果によらず 0（rotateShift が 0 にする）
		c.a = c.rotateShift(i, c.a)
	case 4:
		c.daa()
	case 5: // CPL
		c.a = ^c.a
		c.f |= flagN | flagH
	case 6: // SCF
		c.f = c.f&flagZ | flagC
	default: // CCF
		c.f = c.f&flagZ | (c.f^flagC)&flagC
	}
}

// daa は直前の足し算・引き算の結果を 2 進化 10 進数に直す。条件は調整する前の A とフラグで見る。
func (c *cpu) daa() {
	var adj byte
	cy := c.flag(flagC)
	if c.flag(flagN) {
		if c.flag(flagH) {
			adj |= 0x06
		}
		if cy {
			adj |= 0x60
		}
		c.a -= adj
	} else {
		if c.flag(flagH) || c.a&0x0F > 0x09 {
			adj |= 0x06
		}
		if cy || c.a > 0x99 {
			adj |= 0x60
			cy = true
		}
		c.a += adj
	}
	c.f = zeroFlag(c.a) | c.f&flagN | boolFlag(cy, flagC)
}
