package nes

// cpuState は CPU の状態。nestest の自動実行用の開始アドレスと実行ログは含めない。
type cpuState struct {
	Registers   cpuRegistersState `json:"registers"`
	ShouldReset bool              `json:"reset_pending"`
	ShouldNMI   bool              `json:"nmi_pending"`
	IRQLine     bool              `json:"irq_line"`
	NMILine     bool              `json:"nmi_line"`
	Jammed      bool              `json:"jammed"`
	// InterruptPoll は前の命令の中で割り込みを判定した結果（次の命令の前に受け付けるもの）
	InterruptPoll interruptPollState `json:"interrupt_poll"`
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
	return cpuState{
		Registers:   cpuRegistersState{A: c.a, X: c.x, Y: c.y, S: c.s, P: c.p, PC: c.pc},
		ShouldReset: c.shouldReset,
		ShouldNMI:   c.shouldNMI,
		IRQLine:     c.irqLine,
		NMILine:     c.nmiLine,
		Jammed:      c.jammed,

		InterruptPoll: interruptPollState{NMI: c.pending.nmi, IRQ: c.pending.irq},
	}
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
	c.pending = interruptPoll{nmi: s.InterruptPoll.NMI, irq: s.InterruptPoll.IRQ}
}
