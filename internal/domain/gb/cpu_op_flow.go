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
func (c *cpu) ei() {
	// この命令の終わりで 1 減り、次の命令の終わりで 0 になって IME が 1 になる
	c.eiDelay = 2
}

// halt は HALT。CPU を止める。割り込みの要求で起きる処理（と HALT のバグ）は、割り込みを作るときに足す。
func (c *cpu) halt() {
	c.halted = true
}

// stop は STOP。2 バイト目を読み飛ばして CPU を止める。ジョイパッドのボタンで抜ける処理は、ジョイパッドを作るときに足す。
// 白黒の GB 用の市販ソフトは使わない（docs/spec/gb/cpu.md の STOP）。
func (c *cpu) stop() {
	c.fetch()
	c.stopped = true
}
