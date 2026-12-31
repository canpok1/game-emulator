package gba

import "math/bits"

// 仕様: docs/spec/gba/cpu-arm.md の「演算」「掛け算」。ARM と Thumb の命令が共に使う計算。

// シフトの種類（ARM 命令の bit 6〜5）。
const (
	shiftLSL = iota
	shiftLSR
	shiftASR
	shiftROR
)

// setNZ は結果で N と Z を変える。
func (c *cpu) setNZ(v uint32) {
	c.n = int32(v) < 0
	c.z = v == 0
}

// add は a + b + carry を返し、N・Z・C・V を変える。
func (c *cpu) add(a, b, carry uint32) uint32 {
	v, out := bits.Add32(a, b, carry)
	c.setNZ(v)
	c.c = out != 0
	c.v = int32((a^v)&(b^v)) < 0
	return v
}

// sub は a − b を返し、N・Z・C・V を変える。C は借りが無いとき 1。
func (c *cpu) sub(a, b uint32) uint32 {
	return c.add(a, ^b, 1)
}

// carry は C を 0 か 1 で返す。
func (c *cpu) carry() uint32 {
	if c.c {
		return 1
	}
	return 0
}

// shiftImmediate は、量が命令に書かれたシフトをして、値と新しい C を返す。量 0 には特別な意味がある。
func (c *cpu) shiftImmediate(kind, v, amount uint32) (uint32, bool) {
	if amount != 0 {
		return shift(kind, v, amount)
	}
	switch kind {
	case shiftLSL:
		return v, c.c
	case shiftLSR, shiftASR:
		return shift(kind, v, 32)
	default: // RRX
		return v>>1 | c.carry()<<31, v&1 != 0
	}
}

// shiftRegister は、量がレジスタにあるシフトをして、値と新しい C を返す。量 0 ではどの種類も何もしない。
func (c *cpu) shiftRegister(kind, v, amount uint32) (uint32, bool) {
	if amount == 0 {
		return v, c.c
	}
	return shift(kind, v, amount)
}

// shift は v を amount（1〜255）だけシフトして、値と、最後に外へ出たビットを返す。
func shift(kind, v, amount uint32) (uint32, bool) {
	// Go のシフトは 32 以上で 0（符号付きの右シフトは全ビットが符号）になる
	switch kind {
	case shiftLSL:
		return v << amount, v<<(amount-1)>>31 != 0
	case shiftLSR:
		return v >> amount, v>>(amount-1)&1 != 0
	case shiftASR:
		return uint32(int32(v) >> amount), int32(v)>>(amount-1)&1 != 0
	default:
		v = bits.RotateLeft32(v, -int(amount&31))
		return v, v>>31 != 0
	}
}

// multiplyCycles は掛け算の内部サイクル数 m（1〜4）を返す。rs は掛ける数。signed なら、上位がすべて 1 のときも短くなる（MUL・MLA と、符号付きの 64 ビットの形）。
func multiplyCycles(rs uint32, signed bool) int64 {
	if signed && int32(rs) < 0 {
		rs = ^rs
	}
	switch {
	case rs < 1<<8:
		return 1
	case rs < 1<<16:
		return 2
	case rs < 1<<24:
		return 3
	default:
		return 4
	}
}
