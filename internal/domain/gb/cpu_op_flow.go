package gb

// jr は JR e8・JR cc,e8。e8 は次の命令の先頭からの符号付きの距離。飛ぶときだけ 1 M サイクル多い。
func (c *cpu) jr(taken bool) {
	e := int8(c.fetch())
	if !taken {
		return
	}
	c.bus.idle()
	c.pc += uint16(e)
}

// jp は JP a16・JP cc,a16。飛ぶときだけ 1 M サイクル多い。
func (c *cpu) jp(taken bool) {
	addr := c.fetch16()
	if !taken {
		return
	}
	c.bus.idle()
	c.pc = addr
}

// call は CALL a16・CALL cc,a16。呼ぶときは何もしない 1 M サイクルのあと、戻り先を積む。
func (c *cpu) call(taken bool) {
	addr := c.fetch16()
	if !taken {
		return
	}
	c.bus.idle()
	c.push(c.pc)
	c.pc = addr
}

// ret は RET。戻り先を取り出したあと、何もしない 1 M サイクルがある。
func (c *cpu) ret() {
	c.pc = c.pop()
	c.bus.idle()
}

// retCond は RET cc。条件を見る 1 M サイクルのあと、成り立てば RET と同じ。
func (c *cpu) retCond(taken bool) {
	c.bus.idle()
	if taken {
		c.ret()
	}
}

// reti は RETI。RET と同じで、IME を遅れなしで 1 にする。
func (c *cpu) reti() {
	c.ret()
	c.ime = true
	c.eiDelay = 0
}

// rst は RST vec。何もしない 1 M サイクルのあと、戻り先を積んで vec へ飛ぶ。
func (c *cpu) rst(vec uint16) {
	c.bus.idle()
	c.push(c.pc)
	c.pc = vec
}

// di は DI。IME を 0 にし、直前の EI で 1 にする予定も取り消す。
func (c *cpu) di() {
	c.ime = false
	c.eiDelay = 0
}

// ei は EI。IME を、次の命令を実行し終えたときに 1 にする（すでに 1 でも同じように予定する）。
// 直前の EI の予定が残っているとき（EI を続けたとき）は、その予定のまま（2 つ目の EI を終えたときに 1 になる）。
func (c *cpu) ei() {
	if c.eiDelay == 0 {
		// step がこの命令の終わりで 1 減らし、次の命令の終わりで 0 にして IME を 1 にする
		c.eiDelay = 2
	}
}

// halt は HALT。割り込みの要求が来るまで CPU を止める（起きるのは step）。
// IME = 0 で要求がすでにあるときは止まらず、次の取り出しで PC が進まない（HALT のバグ。docs/spec/gb/cpu.md の HALT）。
func (c *cpu) halt() {
	if !c.ime && c.bus.pendingInterrupts() != 0 {
		c.haltBug = true
		return
	}
	c.halted = true
}

// stop は STOP。ボタンと割り込みの状態で動きが変わる（docs/spec/gb/cpu.md の STOP）。
//   - 選んでいるボタンが押されている: 止まらず DIV も 0 にしない。割り込みが待っていれば 1 バイトの命令（何もしない）、
//     待っていなければ 2 バイト目を読み飛ばして HALT になる
//   - 押されていない: バスに止めさせる（bus.stop。DIV を 0 にし、GBC で準備していれば速さを切り替える）。
//     割り込みが待っていれば 1 バイトの命令（2 バイト目は動き出してから実行する）、待っていなければ 2 バイト目を読み飛ばす
//
// 止まったら、バスが止まっていると答えるあいだ step は何もしない（ボタンが押されるか、速さの切り替えの待ちが終わるまで）。
func (c *cpu) stop() {
	pending := c.bus.pendingInterrupts() != 0
	if c.bus.buttonHeld() {
		if !pending {
			c.fetch()
			c.halted = true
		}
		return
	}
	if !pending {
		c.fetch()
	}
	c.stopped = true
	c.bus.stop(pending)
}
