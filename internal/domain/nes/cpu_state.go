package nes

// cpuState は CPU の状態。nestest の自動実行用の開始アドレスと実行ログは含めない。
type cpuState struct {
	Registers   cpuRegistersState `json:"registers"`
	ShouldReset bool              `json:"reset_pending"`
	ShouldNMI   bool              `json:"nmi_pending"`
	IRQLine     bool              `json:"irq_line"`
	NMILine     bool              `json:"nmi_line"`
	// IRQPollI は前の版が CLI・SEI・PLP の直後に書いた、次の命令の前の IRQ の判定で使う I（$04 か 0）。読むだけで書かない。
	IRQPollI *byte `json:"irq_poll_i,omitempty"`
	Jammed   bool  `json:"jammed,omitempty"`
	// InterruptPoll は前の命令の中で割り込みを判定した結果（次の命令の前に受け付けるもの）。
	// 無ければ、前の版と同じく読み込んだ時点の線と I から決める（legacyPoll）。そうして決まる値と同じなら書かない。
	// そのため nes-go と前の版のファイルは、irq_poll_i が無ければ、読み込んで保存し直しても同じ形になる
	// （irq_poll_i は書かないので、あるファイルは interrupt_poll に置き換わることがある）。
	InterruptPoll *interruptPollState `json:"interrupt_poll,omitempty"`
}

// interruptPollState は割り込みを判定した結果。
type interruptPollState struct {
	NMI bool `json:"nmi"`
	IRQ bool `json:"irq"`
}

// cpuRegistersState は CPU のレジスタ。
type cpuRegistersState struct {
	A  byte   `json:"a"`
	X  byte   `json:"x"`
	Y  byte   `json:"y"`
	S  byte   `json:"s"`
	P  byte   `json:"p"` // bit 7 から N V R B D I Z C
	PC uint16 `json:"pc"`
}

func (c *cpu) state() cpuState {
	st := cpuState{
		Registers:   cpuRegistersState{A: c.a, X: c.x, Y: c.y, S: c.s, P: c.p, PC: c.pc},
		ShouldReset: c.shouldReset,
		ShouldNMI:   c.shouldNMI,
		IRQLine:     c.irqLine,
		NMILine:     c.nmiLine,
		Jammed:      c.jammed,
	}
	if c.pending != c.legacyPoll(nil) {
		st.InterruptPoll = &interruptPollState{NMI: c.pending.nmi, IRQ: c.pending.irq}
	}
	return st
}

func (c *cpu) setState(s cpuState) {
	r := s.Registers
	c.a, c.x, c.y, c.s, c.p, c.pc = r.A, r.X, r.Y, r.S, r.P, r.PC
	c.shouldReset = s.ShouldReset
	c.shouldNMI = s.ShouldNMI
	c.irqLine = s.IRQLine
	c.nmiLine = s.NMILine
	c.nmiLevel = s.NMILine
	c.jammed = s.Jammed
	if s.InterruptPoll != nil {
		c.pending = interruptPoll{nmi: s.InterruptPoll.NMI, irq: s.InterruptPoll.IRQ}
		return
	}
	c.pending = c.legacyPoll(s.IRQPollI)
}

// legacyPoll は前の版と nes-go の割り込みの判定。次の命令の前に、その時点の NMI の検出と IRQ の線・I で受け付けていた。
// irqPollI があれば（前の版の CLI・SEI・PLP の直後）、I の代わりに使う。
func (c *cpu) legacyPoll(irqPollI *byte) interruptPoll {
	i := c.p & flagI
	if irqPollI != nil {
		i = *irqPollI
	}
	return interruptPoll{nmi: c.shouldNMI, irq: c.irqLine && i == 0}
}
