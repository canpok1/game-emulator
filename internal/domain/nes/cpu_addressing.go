package nes

// 仕様: docs/spec/nes/cpu.md#アドレッシングモード

// addressingMode はアドレッシングモード。
type addressingMode uint8

// アドレッシングモード。
const (
	modeImplied addressingMode = iota
	modeAccumulator
	modeImmediate
	modeZeroPage
	modeZeroPageX
	modeZeroPageY
	modeAbsolute
	modeAbsoluteX
	modeAbsoluteY
	modeRelative
	modeIndirect  // JMP ($nnnn)
	modeIndirectX // ($nn,X)
	modeIndirectY // ($nn),Y
)

// operandSize は命令に続くオペランドのバイト数を返す。
func (m addressingMode) operandSize() int {
	switch m {
	case modeImplied, modeAccumulator:
		return 0
	case modeAbsolute, modeAbsoluteX, modeAbsoluteY, modeIndirect:
		return 2
	case modeImmediate, modeZeroPage, modeZeroPageX, modeZeroPageY, modeRelative, modeIndirectX, modeIndirectY:
		return 1
	}
	return 0
}

// address はオペランドから実効アドレスを作る。pageCrossed は、インデックスを足して（または分岐で）ページをまたいだか。
// 間接のモードは、ここでバスを読む。
func (c *cpu) address(mode addressingMode, op []byte) (addr uint16, pageCrossed bool) {
	switch mode {
	case modeAbsolute:
		addr = uint16(op[1])<<8 | uint16(op[0])
		c.traceAddress(addr)
	case modeZeroPage:
		addr = uint16(op[0])
		c.traceAddress(addr)
	case modeZeroPageX:
		// インデックスを足すサイクルで、足す前のアドレスを読んで捨てる
		c.read(uint16(op[0]))
		addr = uint16(op[0] + c.x)
		c.traceAddress(addr)
	case modeZeroPageY:
		c.read(uint16(op[0]))
		addr = uint16(op[0] + c.y)
		c.traceAddress(addr)
	case modeAbsoluteX, modeAbsoluteY:
		base := uint16(op[1])<<8 | uint16(op[0])
		c.traceAddress(base)
		index := c.x
		if mode == modeAbsoluteY {
			index = c.y
		}
		addr = base + uint16(index)
		c.traceAddress(addr)
		pageCrossed = addr&0xFF00 != base&0xFF00
		c.dummyReadIfPageCrossed(base, addr)
	case modeRelative:
		addr = c.pc + uint16(int8(op[0]))
		c.traceAddress(addr)
		pageCrossed = addr&0xFF00 != c.pc&0xFF00
	case modeIndirectX:
		// X を足すサイクルで、足す前のアドレスを読んで捨てる
		c.read(uint16(op[0]))
		ptr := op[0] + c.x
		c.traceAddress(uint16(ptr))
		l := c.read(uint16(ptr))
		h := c.read(uint16(ptr + 1))
		addr = uint16(h)<<8 | uint16(l)
		c.traceAddress(addr)
	case modeIndirectY:
		ptr := op[0]
		l := c.read(uint16(ptr))
		h := c.read(uint16(ptr + 1))
		base := uint16(h)<<8 | uint16(l)
		c.traceAddress(base)
		addr = base + uint16(c.y)
		c.traceAddress(addr)
		pageCrossed = addr&0xFF00 != base&0xFF00
		c.dummyReadIfPageCrossed(base, addr)
	case modeIndirect:
		ptr := uint16(op[1])<<8 | uint16(op[0])
		// 6502 のバグ：上位バイトを読むアドレスは、下位バイトだけが繰り上がらずに1つ進む
		ptrH := uint16(op[1])<<8 | uint16(op[0]+1)
		c.traceAddress(ptr)
		l := c.read(ptr)
		h := c.read(ptrH)
		addr = uint16(h)<<8 | uint16(l)
		c.traceAddress(addr)
	case modeImplied, modeAccumulator, modeImmediate:
	}
	return addr, pageCrossed
}

// dummyReadIfPageCrossed は、インデックスを足してページをまたいだとき、実機と同じく先に「下位バイトだけ足したアドレス」
// （上位バイトが base のまま）を読んで捨てる。PPU などのレジスタなら読んだ副作用が起き、データバスの値も変わる。
func (c *cpu) dummyReadIfPageCrossed(base, addr uint16) {
	if addr&0xFF00 != base&0xFF00 {
		c.read(base&0xFF00 | addr&0x00FF)
	}
}

// writeAddress は書き込み・読み書きする命令の実効アドレスを作る。絶対,X・絶対,Y・間接,Y では、ページをまたがなくても
// 実機と同じく、書く前に実効アドレスを一度読んで捨てる（ページをまたいだときは address が別のアドレスを読む）。
func (c *cpu) writeAddress(mode addressingMode, op []byte) (addr uint16, pageCrossed bool) {
	addr, pageCrossed = c.address(mode, op)
	if !pageCrossed && (mode == modeAbsoluteX || mode == modeAbsoluteY || mode == modeIndirectY) {
		c.read(addr)
	}
	return addr, pageCrossed
}

// operandValue は Immediate ならオペランドを、そうでなければ実効アドレスを読んだ値を返す。
func (c *cpu) operandValue(mode addressingMode, op []byte) (v byte, pageCrossed bool) {
	if mode == modeImmediate {
		v = op[0]
	} else {
		var addr uint16
		addr, pageCrossed = c.address(mode, op)
		v = c.read(addr)
	}
	c.traceData(v)
	return v, pageCrossed
}

// readOperand は operandValue と同じく値を読み、読み出し命令でかかる追加のサイクル数を返す。
// 絶対,X・絶対,Y・間接,Y で実効アドレスがページをまたぐと 1 になる。
func (c *cpu) readOperand(o *opcode, op []byte) (v byte, extra int) {
	v, pageCrossed := c.operandValue(o.mode, op)
	if pageCrossed && (o.mode == modeAbsoluteX || o.mode == modeAbsoluteY || o.mode == modeIndirectY) {
		extra = 1
	}
	return v, extra
}

// traceAddress は実行ログにアドレスを足す。
func (c *cpu) traceAddress(addr uint16) {
	if c.trace != nil {
		c.trace.addresses = append(c.trace.addresses, addr)
	}
}

// traceData は実行ログに命令が扱った値を残す。
func (c *cpu) traceData(v byte) {
	if c.trace != nil {
		c.trace.data = v
		c.trace.hasData = true
	}
}

// tracePeek は実行ログ用に、状態を変えずに addr の値を読んで残す。書き込む命令が書く前の値を見せるのに使う。
func (c *cpu) tracePeek(addr uint16) {
	if c.trace != nil {
		c.traceData(c.bus.peek(addr))
	}
}

// branch は分岐命令の共通の手順。taken なら分岐し、成立で +1、分岐先が次の命令と別のページならさらに +1 する。
func (c *cpu) branch(o *opcode, op []byte, taken bool) int {
	addr, pageCrossed := c.address(o.mode, op)
	if !taken {
		return o.cycles
	}
	// 分岐するときは次の命令のバイトを読んで捨て、ページをまたぐときは上位バイトを直す前のアドレスも読んで捨てる
	next := c.pc
	c.read(next)
	c.pc = addr
	if pageCrossed {
		c.branchPoll = branchPollCrossed
		c.read(next&0xFF00 | addr&0x00FF)
		return o.cycles + 2
	}
	c.branchPoll = branchPollTaken
	return o.cycles + 1
}

// readForModify は読み書きする命令（ASL・INC など）の読み出し。実機と同じく、読んだ値をそのまま一度書き戻してから（ダミーの書き込み）返す。
// 命令は返した値を変えて、もう一度書く。
func (c *cpu) readForModify(addr uint16) byte {
	b := c.read(addr)
	c.dummyWrite(addr, b)
	return b
}
