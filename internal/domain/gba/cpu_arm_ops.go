package gba

import "math/bits"

// 仕様: docs/spec/gba/cpu-arm.md
//
// ファイル名を cpu_arm.go にすると、Go は CPU が ARM の環境でだけビルドするので、_ops を付けている。

// armTable は、ARM 命令の bit 27〜20 と bit 7〜4 から、実行する関数を引く表。
var armTable = buildARMTable()

func buildARMTable() [4096]func(*cpu, uint32) {
	var t [4096]func(*cpu, uint32)
	for i := range t {
		t[i] = decodeARM(uint32(i>>4), uint32(i&0xF))
	}
	return t
}

// decodeARM は、命令の bit 27〜20（hi）と bit 7〜4（lo）から実行する関数を決める。
// マスクは、docs/spec/gba/cpu-arm.md の「見分け方」の表のビットに対応する。
func decodeARM(hi, lo uint32) func(*cpu, uint32) {
	switch hi >> 5 {
	case 0b000:
		switch {
		case hi == 0x12 && lo == 1:
			return (*cpu).armBX
		case lo == 9:
			switch {
			case hi>>2 == 0:
				return (*cpu).armMultiply
			case hi>>3 == 1:
				return (*cpu).armMultiplyLong
			case hi&0xFB == 0x10:
				return (*cpu).armSwap
			}
			return (*cpu).undefined
		case lo&9 == 9:
			return (*cpu).armTransferHalf
		case hi&0xF9 == 0x10:
			return armPSR(hi)
		case lo&1 != 0:
			return (*cpu).armALUShiftRegister
		default:
			return (*cpu).armALUShiftImmediate
		}
	case 0b001:
		if hi&0xF9 == 0x30 {
			return armPSR(hi)
		}
		return (*cpu).armALUImmediate
	case 0b010:
		return (*cpu).armTransfer
	case 0b011:
		if lo&1 != 0 {
			return (*cpu).undefined
		}
		return (*cpu).armTransfer
	case 0b100:
		return (*cpu).armBlockTransfer
	case 0b101:
		return (*cpu).armBranch
	default:
		if hi>>4 == 0xF {
			return (*cpu).armSWI
		}
		return (*cpu).undefined // コプロセッサの命令。GBA にコプロセッサは無い
	}
}

func armPSR(hi uint32) func(*cpu, uint32) {
	if hi&2 != 0 {
		return (*cpu).armMSR
	}
	return (*cpu).armMRS
}

// undefined は未定義命令の例外に入る。
func (c *cpu) undefined(uint32) {
	c.idle(1)
	c.exception(vectorUndefined, modeUndefined, c.nextInstruction())
}

func (c *cpu) armSWI(uint32) {
	c.exception(vectorSWI, modeSupervisor, c.nextInstruction())
}

// nextInstruction は、実行中の命令の次の命令のアドレスを返す。
func (c *cpu) nextInstruction() uint32 {
	if c.thumb {
		return c.r[regPC] - 2
	}
	return c.r[regPC] - 4
}

func (c *cpu) armBX(op uint32) {
	c.branchExchange(c.r[op&0xF])
}

// branchExchange は addr へ飛び、bit 0 で ARM と Thumb を切り替える。
func (c *cpu) branchExchange(addr uint32) {
	c.thumb = addr&1 != 0
	c.jump(addr)
}

func (c *cpu) armBranch(op uint32) {
	target := c.r[regPC] + uint32(int32(op<<8)>>6)
	if op&(1<<24) != 0 {
		c.r[regLR] = c.nextInstruction()
	}
	c.jump(target)
}

func (c *cpu) armALUImmediate(op uint32) {
	v := op & 0xFF
	carry := c.c
	if rotate := op >> 7 & 0x1E; rotate != 0 {
		v = bits.RotateLeft32(v, -int(rotate))
		carry = v>>31 != 0
	}
	c.armALU(op, c.r[op>>16&0xF], v, carry)
}

func (c *cpu) armALUShiftImmediate(op uint32) {
	v, carry := c.shiftImmediate(op>>5&3, c.r[op&0xF], op>>7&0x1F)
	c.armALU(op, c.r[op>>16&0xF], v, carry)
}

// armALUShiftRegister は、シフト量がレジスタの演算。Rm と Rn の R15 は、実行中の命令 + 12 に見える。
func (c *cpu) armALUShiftRegister(op uint32) {
	c.idle(1)
	rm, rn := c.r[op&0xF], c.r[op>>16&0xF]
	if op&0xF == regPC {
		rm += 4
	}
	if op>>16&0xF == regPC {
		rn += 4
	}
	v, carry := c.shiftRegister(op>>5&3, rm, c.r[op>>8&0xF]&0xFF)
	c.armALU(op, rn, v, carry)
}

// armALU は、1 つ目の値 a と 2 つ目の値 b の演算をする。shiftCarry は b を作るときに外へ出たビット。
func (c *cpu) armALU(op, a, b uint32, shiftCarry bool) {
	code := op >> 21 & 0xF
	rd := op >> 12 & 0xF
	if op&(1<<20) == 0 {
		v := c.aluResult(code, a, b)
		if rd == regPC {
			c.jump(v)
			return
		}
		c.r[rd] = v
		return
	}

	var v uint32
	switch code {
	case 0x2, 0xA: // SUB・CMP
		v = c.sub(a, b)
	case 0x3: // RSB
		v = c.sub(b, a)
	case 0x4, 0xB: // ADD・CMN
		v = c.add(a, b, 0)
	case 0x5: // ADC
		v = c.add(a, b, c.carry())
	case 0x6: // SBC
		v = c.add(a, ^b, c.carry())
	case 0x7: // RSC
		v = c.add(b, ^a, c.carry())
	default:
		v = c.aluResult(code, a, b)
		c.setNZ(v)
		c.c = shiftCarry
	}
	if rd == regPC {
		c.restoreCPSR() // 例外から戻る。変えたばかりのフラグも、もとの CPSR のものに戻る
	}
	if code>>2 != 0b10 { // TST などは結果を書かない
		c.setLoaded(rd, v)
	}
}

// aluResult は演算の結果だけを返す（フラグは変えない）。
func (c *cpu) aluResult(code, a, b uint32) uint32 {
	switch code {
	case 0x0, 0x8: // AND・TST
		return a & b
	case 0x1, 0x9: // EOR・TEQ
		return a ^ b
	case 0x2, 0xA: // SUB・CMP
		return a - b
	case 0x3: // RSB
		return b - a
	case 0x4, 0xB: // ADD・CMN
		return a + b
	case 0x5: // ADC
		return a + b + c.carry()
	case 0x6: // SBC
		return a - b + c.carry() - 1
	case 0x7: // RSC
		return b - a + c.carry() - 1
	case 0xC: // ORR
		return a | b
	case 0xD: // MOV
		return b
	case 0xE: // BIC
		return a &^ b
	default: // MVN
		return ^b
	}
}

func (c *cpu) armMRS(op uint32) {
	v := c.cpsr()
	if op&(1<<22) != 0 && c.bank != bankUser {
		v = c.spsr[c.bank]
	}
	c.r[op>>12&0xF] = v
}

func (c *cpu) armMSR(op uint32) {
	v := c.r[op&0xF]
	if op&(1<<25) != 0 {
		v = bits.RotateLeft32(op&0xFF, -int(op>>7&0x1E))
	}
	var mask uint32
	for i := range 4 {
		if op&(1<<(16+i)) != 0 {
			mask |= 0xFF << (8 * i)
		}
	}
	if op&(1<<22) != 0 {
		if c.bank != bankUser {
			c.spsr[c.bank] = c.spsr[c.bank]&^mask | v&mask
		}
		return
	}
	if c.mode == modeUser {
		mask &= 0xFF000000
	}
	c.setCPSR(c.cpsr()&^mask | v&mask)
}

// armMultiply は MUL・MLA。C は壊れる決まりだが、値が決まっていないので変えない。
func (c *cpu) armMultiply(op uint32) {
	rs := c.r[op>>8&0xF]
	v := c.r[op&0xF] * rs
	c.idle(multiplyCycles(rs, true))
	if op&(1<<21) != 0 { // MLA
		v += c.r[op>>12&0xF]
		c.idle(1)
	}
	c.r[op>>16&0xF] = v
	if op&(1<<20) != 0 {
		c.setNZ(v)
	}
}

func (c *cpu) armMultiplyLong(op uint32) {
	rm, rs := c.r[op&0xF], c.r[op>>8&0xF]
	lo, hi := op>>12&0xF, op>>16&0xF
	signed := op&(1<<22) != 0
	var v uint64
	if signed {
		v = uint64(int64(int32(rm)) * int64(int32(rs)))
	} else {
		v = uint64(rm) * uint64(rs)
	}
	c.idle(multiplyCycles(rs, signed) + 1) // 64 ビットの形は 1I 多い
	if op&(1<<21) != 0 {                   // UMLAL・SMLAL
		v += uint64(c.r[hi])<<32 | uint64(c.r[lo])
		c.idle(1)
	}
	c.r[lo], c.r[hi] = uint32(v), uint32(v>>32)
	if op&(1<<20) != 0 {
		c.n = int64(v) < 0
		c.z = v == 0
	}
}

func (c *cpu) armSwap(op uint32) {
	addr, v := c.r[op>>16&0xF], c.storeValue(op&0xF)
	var old uint32
	if op&(1<<22) != 0 {
		old = c.load8(addr)
		c.store8(addr, v)
	} else {
		old = c.load32(addr)
		c.store32(addr, v)
	}
	c.idle(1)
	c.setLoaded(op>>12&0xF, old)
}

// storeValue は、書き出すレジスタの値を返す。R15 は実行中の命令 + 12 に見える。
func (c *cpu) storeValue(i uint32) uint32 {
	if i == regPC {
		return c.r[regPC] + 4
	}
	return c.r[i]
}

// setLoaded は読んだ値をレジスタに入れる。R15 なら飛ぶ（ARM と Thumb は変わらない）。
func (c *cpu) setLoaded(rd, v uint32) {
	if rd == regPC {
		c.jump(v)
		return
	}
	c.r[rd] = v
}

// indexed は、LDR・STR のアドレスと、ベースのレジスタに書き戻す値を返す（bit 24：先に足す、bit 23：足すか引くか）。
func indexed(op, base, offset uint32) (addr, next uint32) {
	next = base + offset
	if op&(1<<23) == 0 {
		next = base - offset
	}
	if op&(1<<24) != 0 {
		return next, next
	}
	return base, next
}

// writeBack は、書き戻しのある命令ならベースのレジスタに v を入れる。ポストインデックス（bit 24 = 0）はいつも書き戻す。
func (c *cpu) writeBack(op, v uint32) {
	if op&(1<<24) != 0 && op&(1<<21) == 0 {
		return
	}
	c.setLoaded(op>>16&0xF, v)
}

func (c *cpu) armTransfer(op uint32) {
	offset := op & 0xFFF
	if op&(1<<25) != 0 {
		offset, _ = c.shiftImmediate(op>>5&3, c.r[op&0xF], op>>7&0x1F)
	}
	rd := op >> 12 & 0xF
	addr, next := indexed(op, c.r[op>>16&0xF], offset)
	byteWide := op&(1<<22) != 0

	if op&(1<<20) == 0 {
		v := c.storeValue(rd)
		if byteWide {
			c.store8(addr, v)
		} else {
			c.store32(addr, v)
		}
		c.writeBack(op, next)
		return
	}
	var v uint32
	if byteWide {
		v = c.load8(addr)
	} else {
		v = c.load32(addr)
	}
	c.idle(1)
	c.loadWithWriteBack(op, rd, v, next)
}

// loadWithWriteBack は、読んだ値 v を rd に、next をベースのレジスタに入れる。同じレジスタなら読んだ値が残る。
func (c *cpu) loadWithWriteBack(op, rd, v, next uint32) {
	if op>>16&0xF != rd {
		c.writeBack(op, next)
	}
	c.setLoaded(rd, v)
}

// armTransferHalf は LDRH・STRH・LDRSB・LDRSH。
func (c *cpu) armTransferHalf(op uint32) {
	offset := c.r[op&0xF]
	if op&(1<<22) != 0 {
		offset = op>>4&0xF0 | op&0xF
	}
	rd := op >> 12 & 0xF
	addr, next := indexed(op, c.r[op>>16&0xF], offset)
	kind := op >> 5 & 3 // 1：LDRH・STRH、2：LDRSB、3：LDRSH

	if op&(1<<20) == 0 {
		if kind == 1 { // 2・3 は ARMv5 からの LDRD・STRD
			c.store16(addr, c.storeValue(rd))
		}
		c.writeBack(op, next)
		return
	}
	var v uint32
	switch kind {
	case 1:
		v = c.load16(addr)
	case 2:
		v = signExtend8(c.load8(addr))
	default:
		v = c.loadSigned16(addr)
	}
	c.idle(1)
	c.loadWithWriteBack(op, rd, v, next)
}

// armBlockTransfer は LDM・STM。
func (c *cpu) armBlockTransfer(op uint32) {
	list := op & 0xFFFF
	rn := op >> 16 & 0xF
	base := c.r[rn]
	size := uint32(bits.OnesCount32(list)) * 4
	if list == 0 {
		list, size = 1<<regPC, 0x40 // 一覧が空なら R15 だけを読み書きし、ベースは 16 個ぶん動く
	}
	before, up := op&(1<<24) != 0, op&(1<<23) != 0
	addr, next := base, base+size
	if !up {
		addr, next = base-size, base-size
	}
	if before == up { // IB と DA は 1 語ずれたところから
		addr += 4
	}
	writeBack := op&(1<<21) != 0
	sBit := op&(1<<22) != 0 // R15 も読む LDM なら CPSR を戻し、それ以外なら User の実体のレジスタを使う

	if op&(1<<20) == 0 {
		c.storeBlock(blockTransfer{list: list, addr: addr, rn: rn, next: next, writeBack: writeBack, user: sBit})
		return
	}
	restore := sBit && list&(1<<regPC) != 0
	c.loadBlock(blockTransfer{list: list, addr: addr, rn: rn, next: next, writeBack: writeBack, user: sBit && !restore, restore: restore})
}

// blockTransfer はまとめて読み書きする命令の内容。
type blockTransfer struct {
	// list は読み書きするレジスタ（bit i が R i）、addr はいちばん小さいアドレス
	list, addr uint32
	// rn はベースのレジスタ、next はそこへ書き戻す値
	rn, next  uint32
	writeBack bool
	// user は、今のモードではなく User の実体のレジスタを使うか
	user bool
	// restore は、R15 と一緒に SPSR を CPSR に戻すか
	restore bool
}

// storeBlock は b.list のレジスタを、番号の小さい順に書く。書き戻しは 1 つ目を書いたあとに起きるので、
// ベースのレジスタが 2 つ目以降にあれば、書き戻したあとの値が書かれる。
func (c *cpu) storeBlock(b blockTransfer) {
	addr := b.addr
	for list := b.list; list != 0; list &= list - 1 {
		i := bits.TrailingZeros32(list)
		v := c.r[i]
		if b.user {
			v = *c.userReg(i)
		}
		if i == regPC {
			v += c.instructionSize()
		}
		first := list == b.list
		c.blockCycles(addr, first)
		c.bus.write32(addr, v)
		addr += 4
		if first && b.writeBack {
			c.r[b.rn] = b.next
		}
	}
}

// loadBlock は b.list のレジスタに、番号の小さい順に読む。ベースのレジスタが一覧にあれば、読んだ値が残る。
func (c *cpu) loadBlock(b blockTransfer) {
	if b.writeBack {
		c.r[b.rn] = b.next
	}
	addr := b.addr
	var pc uint32
	for list := b.list; list != 0; list &= list - 1 {
		i := bits.TrailingZeros32(list)
		c.blockCycles(addr, list == b.list)
		v := c.bus.read32(addr)
		addr += 4
		switch {
		case i == regPC:
			pc = v
		case b.user:
			*c.userReg(i) = v
		default:
			c.r[i] = v
		}
	}
	c.idle(1)
	if b.list&(1<<regPC) == 0 {
		return
	}
	if b.restore {
		c.restoreCPSR()
	}
	c.jump(pc)
}

// instructionSize は、今の状態の命令の大きさ（バイト）を返す。
func (c *cpu) instructionSize() uint32 {
	if c.thumb {
		return 2
	}
	return 4
}
