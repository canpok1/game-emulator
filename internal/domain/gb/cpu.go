package gb

import "math/bits"

// 仕様: docs/spec/gb/cpu.md
//
// 命令の本体は種類ごとに cpu_op_<種類>.go に置く（load・alu・bit・flow）。

// フラグ（F の上位 4 ビット）。下位 4 ビットはいつも 0。
const (
	flagZ byte = 0x80 // 結果が 0
	flagN byte = 0x40 // 引き算だった
	flagH byte = 0x20 // 下位 4 ビットからの桁上がり（引き算では借り）
	flagC byte = 0x10 // 桁上がり（引き算では借り）、ローテート・シフトで外へ出たビット
)

// cpuBus は CPU から見たバス。read・write・idle の 1 回が 1 M サイクル。
// CPU は M サイクルごとに必ずどれか 1 つを呼ぶので、呼ぶ側はそのたびに PPU・タイマーなどを 1 M サイクル進められる。
type cpuBus interface {
	// read は addr を読む（1 M サイクル）。
	read(addr uint16) byte
	// write は addr に書く（1 M サイクル）。
	write(addr uint16, data byte)
	// idle はバスを使わない 1 M サイクル。
	idle()
	// pendingInterrupts は、許可されていて要求の出ている割り込み（IE & IF の bit 0〜4）を返す。M サイクルは進めない。
	pendingInterrupts() byte
	// acknowledgeInterrupt は割り込み kind（intVBlank など）の要求（IF のビット）を消す。M サイクルは進めない。
	acknowledgeInterrupt(kind byte)
	// buttonHeld は、JOYP で選んでいるボタンのどれかが押されているかを返す（STOP の動きが変わる）。M サイクルは進めない。
	buttonHeld() bool
	// stop は STOP でハードを止める（DIV を 0 にして止め、ボタンが押されるのを待つ。GBC で準備していれば代わりに速さを切り替える）。
	// pending は割り込みが待っているか（速さを切り替えたあと CPU を止めるかが変わる）。M サイクルは進めない。
	stop(pending bool)
	// stopped は、STOP で止まったままか（ボタンがまだ押されていない、または GBC で速さを切り替えたあとの待ちの途中）を返す。M サイクルは進めない。
	stopped() bool
}

// cpu は SM83。1 命令ずつ進める。
type cpu struct {
	a, f, b, c, d, e, h, l byte
	sp, pc                 uint16

	ime bool // 割り込みのマスター許可
	// eiDelay は、IME を 1 にするまでに終える残りの命令の数（EI の効果は 1 命令遅れる）。EI が 2 にし、step が命令を終えるたびに 1 減らして、
	// 0 になったら IME を 1 にする（EI 自身の終わりで 1、次の命令の終わりで 0）。0 なら予定は無い
	eiDelay int
	halted  bool // HALT で止まっている
	// haltBug は、IME = 0 で割り込みの要求があるときに HALT を実行したこと（HALT のバグ）。次の取り出しで PC を進めない
	haltBug bool
	stopped bool // STOP で止まっている
	locked  bool // 無効な命令を実行して止まった（電源を切るまで戻らない）

	bus cpuBus
}

// newCPU は起動 ROM が終わった直後（PC = $0100）の状態の CPU を作る。m は動かすハードの種類で、レジスタの値が違う。
// 白黒の GB の F の H・C は、ヘッダのチェックサム checksum（$014D の値）が $00 なら 0、それ以外なら 1（docs/spec/gb/cpu.md の「電源投入」）。
// GBC（CGB モード）は A が $11 で、GBC で動いているかをソフトが見分けるのに使う（docs/spec/gb/cgb.md の「電源投入」）。
func newCPU(bus cpuBus, checksum byte, m model) *cpu {
	if m == modelCGB {
		return &cpu{
			a: 0x11, f: flagZ,
			b: 0x00, c: 0x00,
			d: 0xFF, e: 0x56,
			h: 0x00, l: 0x0D,
			sp: 0xFFFE, pc: 0x0100,
			bus: bus,
		}
	}
	f := flagZ
	if checksum != 0 {
		f |= flagH | flagC
	}
	return &cpu{
		a: 0x01, f: f,
		b: 0x00, c: 0x13,
		d: 0x00, e: 0xD8,
		h: 0x01, l: 0x4D,
		sp: 0xFFFE, pc: 0x0100,
		bus: bus,
	}
}

// step は 1 命令を実行するか、割り込みを 1 つ受け付ける。止まっている（HALT・STOP・無効な命令）ときは何もしない 1 M サイクルを進める。
//
// HALT は割り込みの要求が来ると起きる。STOP はジョイパッドのボタンが押されると起きる。
func (c *cpu) step() {
	if c.halted && c.bus.pendingInterrupts() != 0 {
		c.halted = false
	}
	if c.stopped && !c.bus.stopped() {
		c.stopped = false
	}
	if c.locked || c.halted || c.stopped {
		c.bus.idle()
		return
	}
	// 割り込みを受け付けるかは、命令を取り出す M サイクルで決める（その M サイクルに立った要求も間に合う。docs/spec/gb/cpu.md の「受け付けの流れ」）
	op := c.bus.read(c.pc)
	if c.ime && c.bus.pendingInterrupts() != 0 {
		c.dispatch()
		return
	}
	// HALT のバグのあとの 1 回だけは PC を進めない（同じバイトがもう一度読まれる）
	if c.haltBug {
		c.haltBug = false
	} else {
		c.pc++
	}
	c.execute(op)
	if c.eiDelay > 0 {
		c.eiDelay--
		if c.eiDelay == 0 {
			c.ime = true
		}
	}
}

// fetch は PC の 1 バイトを読み、PC を進める（1 M サイクル）。オペランドの読み出しに使う（命令の取り出しは step）。
func (c *cpu) fetch() byte {
	v := c.bus.read(c.pc)
	c.pc++
	return v
}

// dispatch は割り込みを 1 つ受け付ける（5 M サイクル）。step が取り出した命令のバイトは捨てる（それが 1 M サイクル目）。
// IME を 0 にし、1 M サイクル何もせず、PC を積んで（2 M サイクル）、割り込みの飛び先へ飛ぶ（1 M サイクル）。
//
// どの割り込みを受け付けるか（優先度のいちばん高い、bit の小さいもの）は、PC の上位バイトを積んだあとで決め、その要求（IF のビット）を消す。
// 上位バイトを積む先が IE（$FFFF）で、書いたことで受け付ける割り込みが無くなったときは、PC を $0000 にする（docs/spec/gb/cpu.md の「受け付けの流れ」）。
//
// HALT のバグが起きたまま（haltBug）割り込みを受け付けるのは、EI の直後の HALT のとき（HALT を終えたところで IME が 1 になる）。
// このときは戻り先を HALT 自身にする（戻ったあと HALT をもう一度実行する）。
func (c *cpu) dispatch() {
	c.ime = false
	c.eiDelay = 0
	ret := c.pc
	if c.haltBug {
		c.haltBug = false
		ret--
	}
	c.bus.idle()
	c.sp--
	c.bus.write(c.sp, byte(ret>>8))
	pending := c.bus.pendingInterrupts()
	kind := pending & -pending // いちばん下の立っているビット（優先度のいちばん高い割り込み）
	c.sp--
	c.bus.write(c.sp, byte(ret))
	c.pc = 0x0000
	if kind != 0 {
		c.bus.acknowledgeInterrupt(kind)
		c.pc = intVectorBase + intVectorStep*uint16(bits.TrailingZeros8(kind))
	}
	c.bus.idle()
}

// fetch16 は PC から 16 ビット（下位バイトが先）を読む（2 M サイクル）。
func (c *cpu) fetch16() uint16 {
	lo := c.fetch()
	hi := c.fetch()
	return uint16(hi)<<8 | uint16(lo)
}

// push は v をスタックに積む（上位バイトを先に、2 M サイクル）。
func (c *cpu) push(v uint16) {
	c.sp--
	c.bus.write(c.sp, byte(v>>8))
	c.sp--
	c.bus.write(c.sp, byte(v))
}

// pop はスタックから 16 ビットを取り出す（下位バイトが先、2 M サイクル）。
func (c *cpu) pop() uint16 {
	lo := c.bus.read(c.sp)
	c.sp++
	hi := c.bus.read(c.sp)
	c.sp++
	return uint16(hi)<<8 | uint16(lo)
}

// r8 はオペランドの番号 i（0〜7 が B・C・D・E・H・L・[HL]・A）の値を返す。[HL] はメモリを読む（1 M サイクル）。
func (c *cpu) r8(i byte) byte {
	switch i & 7 {
	case 0:
		return c.b
	case 1:
		return c.c
	case 2:
		return c.d
	case 3:
		return c.e
	case 4:
		return c.h
	case 5:
		return c.l
	case 6:
		return c.bus.read(c.hl())
	default:
		return c.a
	}
}

// setR8 はオペランドの番号 i に v を入れる。[HL] はメモリに書く（1 M サイクル）。
func (c *cpu) setR8(i, v byte) {
	switch i & 7 {
	case 0:
		c.b = v
	case 1:
		c.c = v
	case 2:
		c.d = v
	case 3:
		c.e = v
	case 4:
		c.h = v
	case 5:
		c.l = v
	case 6:
		c.bus.write(c.hl(), v)
	default:
		c.a = v
	}
}

// r16 は 16 ビットのオペランドの番号 i（0〜3 が BC・DE・HL・SP）の値を返す。
func (c *cpu) r16(i byte) uint16 {
	switch i & 3 {
	case 0:
		return c.bc()
	case 1:
		return c.de()
	case 2:
		return c.hl()
	default:
		return c.sp
	}
}

// setR16 は 16 ビットのオペランドの番号 i（0〜3 が BC・DE・HL・SP）に v を入れる。
func (c *cpu) setR16(i byte, v uint16) {
	switch i & 3 {
	case 0:
		c.b, c.c = byte(v>>8), byte(v)
	case 1:
		c.d, c.e = byte(v>>8), byte(v)
	case 2:
		c.setHL(v)
	default:
		c.sp = v
	}
}

func (c *cpu) bc() uint16 { return uint16(c.b)<<8 | uint16(c.c) }
func (c *cpu) de() uint16 { return uint16(c.d)<<8 | uint16(c.e) }
func (c *cpu) hl() uint16 { return uint16(c.h)<<8 | uint16(c.l) }
func (c *cpu) af() uint16 { return uint16(c.a)<<8 | uint16(c.f) }

func (c *cpu) setHL(v uint16) { c.h, c.l = byte(v>>8), byte(v) }

// setAF は AF に v を入れる。F の下位 4 ビットは 0 のまま（POP AF）。
func (c *cpu) setAF(v uint16) { c.a, c.f = byte(v>>8), byte(v)&0xF0 }

// flag はフラグ m が立っているかを返す。
func (c *cpu) flag(m byte) bool { return c.f&m != 0 }

// setFlags はフラグを z・n・h・cy の値にする。
func (c *cpu) setFlags(z, n, h, cy bool) {
	c.f = 0
	if z {
		c.f |= flagZ
	}
	if n {
		c.f |= flagN
	}
	if h {
		c.f |= flagH
	}
	if cy {
		c.f |= flagC
	}
}

// cond は条件の番号 i（0〜3 が NZ・Z・NC・C）が成り立つかを返す。
func (c *cpu) cond(i byte) bool {
	switch i & 3 {
	case 0:
		return !c.flag(flagZ)
	case 1:
		return c.flag(flagZ)
	case 2:
		return !c.flag(flagC)
	default:
		return c.flag(flagC)
	}
}

// execute は取り出したオペコード op の命令を実行する。オペコードの上位 2 ビットのブロックで振り分ける。
func (c *cpu) execute(op byte) {
	switch op >> 6 {
	case 0:
		c.executeBlock0(op)
	case 1:
		if op == 0x76 {
			c.halt()
			return
		}
		c.ldR8R8(op)
	case 2:
		c.alu(op>>3&7, c.r8(op))
	default:
		c.executeBlock3(op)
	}
}

// executeBlock0 はブロック 0（00xxxxxx）の命令を実行する。
func (c *cpu) executeBlock0(op byte) {
	y := op >> 3 & 7 // bit 5〜3
	p := op >> 4 & 3 // bit 5〜4（16 ビットのオペランド）
	switch op & 7 {
	case 0:
		switch op {
		case 0x00: // NOP
		case 0x08:
			c.ldA16SP()
		case 0x10:
			c.stop()
		case 0x18:
			c.jr(true)
		default: // JR cc,e8（$20・$28・$30・$38）。y は 4〜7 で、y − 4 が条件の番号（0〜3 が NZ・Z・NC・C）
			c.jr(c.cond(y - 4))
		}
	case 1:
		if op&0x08 == 0 {
			c.setR16(p, c.fetch16()) // LD r16,n16
		} else {
			c.addHL(c.r16(p)) // ADD HL,r16
		}
	case 2:
		c.ldIndirectA(op)
	case 3:
		c.incDecR16(op)
	case 4:
		c.setR8(y, c.inc8(c.r8(y)))
	case 5:
		c.setR8(y, c.dec8(c.r8(y)))
	case 6:
		c.setR8(y, c.fetch()) // LD r8,n8
	default:
		c.accumulatorOp(y)
	}
}

// executeBlock3 はブロック 3（11xxxxxx）の命令を実行する。
func (c *cpu) executeBlock3(op byte) {
	y := op >> 3 & 7
	switch op {
	case 0xC9:
		c.ret()
	case 0xD9:
		c.reti()
	case 0xC3:
		c.jp(true)
	case 0xE9:
		c.pc = c.hl() // JP HL
	case 0xCD:
		c.call(true)
	case 0xCB:
		c.executeCB(c.fetch())
	case 0xE0, 0xF0, 0xE2, 0xF2, 0xEA, 0xFA:
		c.ldHigh(op)
	case 0xE8:
		c.addSPE8()
	case 0xF8:
		c.ldHLSPE8()
	case 0xF9:
		c.bus.idle()
		c.sp = c.hl() // LD SP,HL
	case 0xF3:
		c.di()
	case 0xFB:
		c.ei()
	case 0xD3, 0xDB, 0xDD, 0xE3, 0xE4, 0xEB, 0xEC, 0xED, 0xF4, 0xFC, 0xFD:
		c.locked = true // 無効な命令
	default:
		switch op & 7 {
		case 0:
			c.retCond(c.cond(y))
		case 1:
			c.popR16(op >> 4 & 3)
		case 2:
			c.jp(c.cond(y))
		case 4:
			c.call(c.cond(y))
		case 5:
			c.pushR16(op >> 4 & 3)
		case 6:
			c.alu(y, c.fetch()) // A と即値の演算
		default:
			c.rst(uint16(y) * 8)
		}
	}
}
