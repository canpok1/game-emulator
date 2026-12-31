package gba

// 仕様: docs/spec/gba/interrupt.md

// 割り込みの種類（IE・IF のビット）。
const (
	intVBlank     = 1 << 0
	intHBlank     = 1 << 1
	intVCount     = 1 << 2
	intTimer0     = 1 << 3 // タイマー n は 3 + n ビット目
	intSerial     = 1 << 7
	intDMA0       = 1 << 8 // DMA n は 8 + n ビット目
	intKeypad     = 1 << 12
	intGamePak    = 1 << 13
	interruptMask = 1<<14 - 1

	// intWakeStop は STOP から動きだす割り込み
	intWakeStop = intSerial | intKeypad | intGamePak
)

// interrupts は割り込みのレジスタ。
type interrupts struct {
	// enable は IE、flag は IF、master は IME
	enable, flag, master uint16
}

// request は割り込み kind を要求する。
func (b *bus) request(kind uint16) {
	b.intr.flag |= kind
	b.updateInterrupt()
}

// requested は、CPU に割り込みの要求が届くかを返す。
func (i *interrupts) requested() bool {
	return i.enable&i.flag != 0 && i.master != 0
}

// updateInterrupt は、CPU に割り込みの要求が届くかを決め直し、受け付ける要求があれば HALT・STOP から動きだす。
func (b *bus) updateInterrupt() {
	pending := b.intr.enable & b.intr.flag
	b.cpu.irqLine = b.intr.requested()
	if b.stopped {
		if pending&intWakeStop == 0 {
			return
		}
		b.stopped = false
	}
	if pending != 0 {
		b.cpu.halted = false
	}
}

// halt は CPU を止める（HALT）。stop なら、ほかの部品も止める（STOP）。
func (b *bus) halt(stop bool) {
	b.cpu.halted = true
	b.stopped = stop
	b.updateInterrupt()
}
