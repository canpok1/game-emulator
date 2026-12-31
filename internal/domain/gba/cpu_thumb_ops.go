package gba

// 仕様: docs/spec/gba/cpu-thumb.md（「形 1」は THUMB.1）

// thumbTable は、Thumb 命令の bit 15〜6 から、実行する関数を引く表。
var thumbTable = buildThumbTable()

func buildThumbTable() [1024]func(*cpu, uint32) {
	var t [1024]func(*cpu, uint32)
	for i := range t {
		t[i] = decodeThumb(uint32(i) << 6)
	}
	return t
}

// decodeThumb は、命令の bit 15〜6 から実行する関数を決める。
func decodeThumb(op uint32) func(*cpu, uint32) {
	switch op >> 12 {
	case 0x0, 0x1:
		if op>>11 == 0b00011 {
			return (*cpu).thumbAddSubtract
		}
		return (*cpu).thumbShift
	case 0x2, 0x3:
		return (*cpu).thumbImmediate
	case 0x4:
		switch op >> 10 {
		case 0b010000:
			return (*cpu).thumbALU
		case 0b010001:
			return (*cpu).thumbHighRegister
		default:
			return (*cpu).thumbLoadPCRelative
		}
	case 0x5:
		return (*cpu).thumbTransferRegister
	case 0x6, 0x7:
		return (*cpu).thumbTransferImmediate
	case 0x8:
		return (*cpu).thumbTransferHalf
	case 0x9:
		return (*cpu).thumbTransferSP
	case 0xA:
		return (*cpu).thumbAddress
	case 0xB:
		switch {
		case op>>8 == 0xB0:
			return (*cpu).thumbAdjustSP
		case op>>9&3 == 0b10:
			return (*cpu).thumbPushPop
		default:
			return (*cpu).undefined
		}
	case 0xC:
		return (*cpu).thumbBlockTransfer
	case 0xD:
		switch op >> 8 & 0xF {
		case 0xE:
			return (*cpu).undefined
		case 0xF:
			return (*cpu).armSWI
		default:
			return (*cpu).thumbBranchConditional
		}
	case 0xE:
		if op>>11 == 0b11101 {
			return (*cpu).undefined
		}
		return (*cpu).thumbBranch
	default:
		if op&(1<<11) == 0 {
			return (*cpu).thumbBranchLinkHigh
		}
		return (*cpu).thumbBranchLinkLow
	}
}

// thumbShift は形 1。
func (c *cpu) thumbShift(op uint32) {
	v, carry := c.shiftImmediate(op>>11&3, c.r[op>>3&7], op>>6&0x1F)
	c.r[op&7] = v
	c.setNZ(v)
	c.c = carry
}

// thumbAddSubtract は形 2。
func (c *cpu) thumbAddSubtract(op uint32) {
	b := op >> 6 & 7
	if op&(1<<10) == 0 {
		b = c.r[b]
	}
	a := c.r[op>>3&7]
	if op&(1<<9) != 0 {
		c.r[op&7] = c.sub(a, b)
		return
	}
	c.r[op&7] = c.add(a, b, 0)
}

// thumbImmediate は形 3。
func (c *cpu) thumbImmediate(op uint32) {
	rd, v := op>>8&7, op&0xFF
	switch op >> 11 & 3 {
	case 0:
		c.r[rd] = v
		c.setNZ(v)
	case 1:
		c.sub(c.r[rd], v)
	case 2:
		c.r[rd] = c.add(c.r[rd], v, 0)
	default:
		c.r[rd] = c.sub(c.r[rd], v)
	}
}

// thumbALU は形 4。
func (c *cpu) thumbALU(op uint32) {
	rd := op & 7
	a, b := c.r[rd], c.r[op>>3&7]
	switch code := op >> 6 & 0xF; code {
	case 0x2: // LSL
		c.thumbShiftRegister(rd, shiftLSL, b)
	case 0x3: // LSR
		c.thumbShiftRegister(rd, shiftLSR, b)
	case 0x4: // ASR
		c.thumbShiftRegister(rd, shiftASR, b)
	case 0x7: // ROR
		c.thumbShiftRegister(rd, shiftROR, b)
	case 0x5: // ADC
		c.r[rd] = c.add(a, b, c.carry())
	case 0x6: // SBC
		c.r[rd] = c.add(a, ^b, c.carry())
	case 0x9: // NEG
		c.r[rd] = c.sub(0, b)
	case 0xA: // CMP
		c.sub(a, b)
	case 0xB: // CMN
		c.add(a, b, 0)
	case 0xD: // MUL
		c.idle(multiplyCycles(a, true)) // ARM の Rs にあたるのは Rd の元の値
		c.r[rd] = a * b
		c.setNZ(c.r[rd])
	case 0x8: // TST
		c.setNZ(a & b)
	default: // AND・EOR・ORR・BIC・MVN は ARM と同じ番号
		c.r[rd] = c.aluResult(code, a, b)
		c.setNZ(c.r[rd])
	}
}

func (c *cpu) thumbShiftRegister(rd, kind, amount uint32) {
	c.idle(1)
	v, carry := c.shiftRegister(kind, c.r[rd], amount&0xFF)
	c.r[rd] = v
	c.setNZ(v)
	c.c = carry
}

// thumbHighRegister は形 5。R8〜R15 も使える。
func (c *cpu) thumbHighRegister(op uint32) {
	rd, v := op&7|op>>4&8, c.r[op>>3&0xF]
	switch op >> 8 & 3 {
	case 0:
		c.setLoaded(rd, c.r[rd]+v)
	case 1:
		c.sub(c.r[rd], v)
	case 2:
		c.setLoaded(rd, v)
	default:
		c.branchExchange(v)
	}
}

// thumbLoadPCRelative は形 6。
func (c *cpu) thumbLoadPCRelative(op uint32) {
	v := c.load32(c.r[regPC]&^2 + op&0xFF*4)
	c.idle(1)
	c.r[op>>8&7] = v
}

// thumbTransferRegister は形 7・8。
func (c *cpu) thumbTransferRegister(op uint32) {
	addr, rd := c.r[op>>3&7]+c.r[op>>6&7], op&7
	var v uint32
	switch op >> 9 & 7 {
	case 0: // STR
		c.store32(addr, c.r[rd])
		return
	case 1: // STRH
		c.store16(addr, c.r[rd])
		return
	case 2: // STRB
		c.store8(addr, c.r[rd])
		return
	case 3: // LDSB
		v = signExtend8(c.load8(addr))
	case 4: // LDR
		v = c.load32(addr)
	case 5: // LDRH
		v = c.load16(addr)
	case 6: // LDRB
		v = c.load8(addr)
	default: // LDSH
		v = c.loadSigned16(addr)
	}
	c.idle(1)
	c.r[rd] = v
}

// thumbTransferImmediate は形 9。
func (c *cpu) thumbTransferImmediate(op uint32) {
	base, offset, rd := c.r[op>>3&7], op>>6&0x1F, op&7
	switch op >> 11 & 3 {
	case 0:
		c.store32(base+offset*4, c.r[rd])
	case 1:
		c.loadTo(rd, c.load32(base+offset*4))
	case 2:
		c.store8(base+offset, c.r[rd])
	default:
		c.loadTo(rd, c.load8(base+offset))
	}
}

// loadTo は、読んだ値 v を rd に入れる（読み出しの最後の 1I を含む）。
func (c *cpu) loadTo(rd, v uint32) {
	c.idle(1)
	c.r[rd] = v
}

// thumbTransferHalf は形 10。
func (c *cpu) thumbTransferHalf(op uint32) {
	addr, rd := c.r[op>>3&7]+op>>5&0x3E, op&7
	if op&(1<<11) == 0 {
		c.store16(addr, c.r[rd])
		return
	}
	c.loadTo(rd, c.load16(addr))
}

// thumbTransferSP は形 11。
func (c *cpu) thumbTransferSP(op uint32) {
	addr, rd := c.r[regSP]+op&0xFF*4, op>>8&7
	if op&(1<<11) == 0 {
		c.store32(addr, c.r[rd])
		return
	}
	c.loadTo(rd, c.load32(addr))
}

// thumbAddress は形 12。
func (c *cpu) thumbAddress(op uint32) {
	base := c.r[regPC] &^ 2
	if op&(1<<11) != 0 {
		base = c.r[regSP]
	}
	c.r[op>>8&7] = base + op&0xFF*4
}

// thumbAdjustSP は形 13。
func (c *cpu) thumbAdjustSP(op uint32) {
	if offset := op & 0x7F * 4; op&(1<<7) != 0 {
		c.r[regSP] -= offset
	} else {
		c.r[regSP] += offset
	}
}

// thumbPushPop は形 14。同じ動きをする ARM の STMDB・LDMIA の命令に直して実行する。bit 8 は R14（PUSH）か R15（POP）。
func (c *cpu) thumbPushPop(op uint32) {
	const (
		push = 0xE92D0000 // STMDB SP!
		pop  = 0xE8BD0000 // LDMIA SP!
	)
	list := op & 0xFF
	if op&(1<<11) == 0 {
		c.armBlockTransfer(push | list | op&(1<<8)<<(regLR-8))
		return
	}
	c.armBlockTransfer(pop | list | op&(1<<8)<<(regPC-8))
}

// thumbBlockTransfer は形 15。同じ動きをする ARM の STMIA・LDMIA の命令に直して実行する。
func (c *cpu) thumbBlockTransfer(op uint32) {
	const (
		stmia = 0xE8A00000 // STMIA Rn!
		ldmia = 0xE8B00000 // LDMIA Rn!
	)
	code := uint32(stmia)
	if op&(1<<11) != 0 {
		code = ldmia
	}
	c.armBlockTransfer(code | op>>8&7<<16 | op&0xFF)
}

// thumbBranchConditional は形 16。
func (c *cpu) thumbBranchConditional(op uint32) {
	if c.condition(op >> 8 & 0xF) {
		c.jump(c.r[regPC] + signExtend8(op)*2)
	}
}

// thumbBranch は形 18。
func (c *cpu) thumbBranch(op uint32) {
	c.jump(c.r[regPC] + uint32(int32(op<<21)>>20))
}

// thumbBranchLinkHigh は形 19 の 1 つ目。
func (c *cpu) thumbBranchLinkHigh(op uint32) {
	c.r[regLR] = c.r[regPC] + uint32(int32(op<<21)>>9)
}

// thumbBranchLinkLow は形 19 の 2 つ目。
func (c *cpu) thumbBranchLinkLow(op uint32) {
	target := c.r[regLR] + op&0x7FF*2
	c.r[regLR] = c.nextInstruction() | 1
	c.jump(target)
}
