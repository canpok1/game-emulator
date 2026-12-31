package gba

import "github.com/canpok1/game-emulator/internal/domain/machine"

// 仕様: docs/spec/gba/interrupt.md の「ボタン」

const (
	// keyMask はボタンのビット。KEYINPUT では、離しているボタンが 1
	keyMask = 0x3FF
	// keyIRQEnable・keyIRQAll は KEYCNT のビット
	keyIRQEnable   = 1 << 14
	keyIRQAll      = 1 << 15
	keyControlMask = keyMask | keyIRQEnable | keyIRQAll
)

// keyBits は、KEYINPUT の bit 0 からのボタン。
var keyBits = [...]machine.Button{
	machine.ButtonA, machine.ButtonB, machine.ButtonSelect, machine.ButtonStart,
	machine.ButtonRight, machine.ButtonLeft, machine.ButtonUp, machine.ButtonDown,
	machine.ButtonR, machine.ButtonL,
}

// keypad はボタン。
type keypad struct {
	// input は KEYINPUT、control は KEYCNT
	input, control uint16
	// matched は、KEYCNT の条件が成り立っているか（成り立ったときに 1 回だけ割り込みを要求する）
	matched bool
}

// setButtons は押しているボタンを変える。
func (b *bus) setButtons(pressed machine.Buttons) {
	b.keys.input = keyMask
	for i, button := range keyBits {
		if pressed.Has(button) {
			b.keys.input &^= 1 << i
		}
	}
	b.checkKeys()
}

// checkKeys は、KEYCNT の条件が成り立ったら割り込みを要求する。
func (b *bus) checkKeys() {
	matched := b.keys.match()
	if matched && !b.keys.matched {
		b.request(intKeypad)
	}
	b.keys.matched = matched
}

// match は、KEYCNT で選んだボタンの条件が成り立っているかを返す。
func (k *keypad) match() bool {
	if k.control&keyIRQEnable == 0 {
		return false
	}
	selected := k.control & keyMask
	pressed := ^k.input & selected
	if k.control&keyIRQAll != 0 {
		return pressed == selected
	}
	return pressed != 0
}
