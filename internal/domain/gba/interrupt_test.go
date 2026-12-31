package gba

import (
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// TestInterruptLine は、IE・IF・IME から CPU に要求が届くかと、HALT・STOP から動きだすかを確かめる。
func TestInterruptLine(t *testing.T) {
	t.Parallel()

	const halt, stop = 0x00, 0x80
	type result struct{ line, halted, stopped bool }
	tests := []struct {
		name    string
		ie, ime uint32
		haltcnt uint32
		request uint16
		want    result
	}{
		{"when enabled, reach CPU and wake", intVBlank, 1, halt, intVBlank, result{line: true}},
		{"when IME is 0, only wake", intVBlank, 0, halt, intVBlank, result{}},
		{"when not in IE, stay halted", intVBlank, 1, halt, intHBlank, result{halted: true}},
		{"when stopped and VBlank, stay stopped", intVBlank, 1, stop, intVBlank, result{line: true, halted: true, stopped: true}},
		{"when stopped and keypad, wake", intKeypad, 1, stop, intKeypad, result{line: true}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			b.write16(0x04000200, tt.ie)
			b.write16(0x04000208, tt.ime)
			b.write8(0x04000301, tt.haltcnt)
			b.request(tt.request)
			got := result{b.cpu.irqLine, b.cpu.halted, b.stopped}
			if got != tt.want {
				t.Errorf("wrong state\nwant:%+v\ngot :%+v", tt.want, got)
			}
		})
	}
}

// TestInterruptAcknowledge は、IF に 1 を書いたビットだけが消えることを確かめる。
func TestInterruptAcknowledge(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		write func(*bus)
		want  uint32
	}{
		{"when write 16bit, clear written bits", func(b *bus) { b.write16(0x04000202, 0x0101) }, 0x0202},
		{"when write upper byte, keep lower byte", func(b *bus) { b.write8(0x04000203, 0xFF) }, 0x0003},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			b.request(0x0303)
			tt.write(b)
			if got := b.read16(0x04000202); got != tt.want {
				t.Errorf("wrong IF\nwant:%#x\ngot :%#x", tt.want, got)
			}
		})
	}
}

// TestKeypad は、KEYINPUT の値と KEYCNT の割り込みを確かめる。
func TestKeypad(t *testing.T) {
	t.Parallel()

	const aAndL = 1<<0 | 1<<9
	press := func(buttons ...machine.Button) machine.Buttons {
		var b machine.Buttons
		for _, button := range buttons {
			b = b.With(button)
		}
		return b
	}
	tests := []struct {
		name    string
		control uint32
		pressed machine.Buttons
		want    uint32
		wantIRQ bool
	}{
		{"when nothing is pressed, all 1", 0, 0, 0x3FF, false},
		{"when A is pressed, bit 0 is 0", 0, press(machine.ButtonA), 0x3FE, false},
		{"when directions are pressed, bits 4 to 7 are 0", 0, press(machine.ButtonRight, machine.ButtonLeft, machine.ButtonUp, machine.ButtonDown), 0x30F, false},
		{"when others are pressed, their bits are 0", 0, press(machine.ButtonB, machine.ButtonSelect, machine.ButtonStart, machine.ButtonR, machine.ButtonL), 0x0F1, false},
		{"when X and Y are pressed, ignore them", 0, press(machine.ButtonX, machine.ButtonY), 0x3FF, false},
		{"when any of selected is pressed, request", keyIRQEnable | aAndL, press(machine.ButtonA), 0x3FE, true},
		{"when all are required but one is pressed, no request", keyIRQEnable | keyIRQAll | aAndL, press(machine.ButtonA), 0x3FE, false},
		{"when all are required and pressed, request", keyIRQEnable | keyIRQAll | aAndL, press(machine.ButtonA, machine.ButtonL), 0x1FE, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			b.write16(0x04000132, tt.control)
			b.setButtons(tt.pressed)
			if got := b.read16(0x04000130); got != tt.want {
				t.Errorf("wrong KEYINPUT\nwant:%#x\ngot :%#x", tt.want, got)
			}
			if got := b.read16(0x04000202)&intKeypad != 0; got != tt.wantIRQ {
				t.Errorf("wrong keypad request\nwant:%v\ngot :%v", tt.wantIRQ, got)
			}
		})
	}
}

// TestKeypadRequestOnce は、ボタンの割り込みを、KEYCNT の条件が成り立った瞬間に 1 回だけ要求することを確かめる。
func TestKeypadRequestOnce(t *testing.T) {
	t.Parallel()

	a := machine.Buttons(0).With(machine.ButtonA)
	tests := []struct {
		name string
		then []machine.Buttons // A を押して IF を消したあとの、フレームごとのボタン
		want uint32
	}{
		{"when held, no more request", []machine.Buttons{a, a}, 0},
		{"when released and pressed again, request again", []machine.Buttons{0, a}, intKeypad},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			b.write16(0x04000132, keyIRQEnable|1)
			b.setButtons(a)
			b.write16(0x04000202, 0xFFFF)
			for _, pressed := range tt.then {
				b.setButtons(pressed)
			}
			if got := b.read16(0x04000202); got != tt.want {
				t.Errorf("wrong IF\nwant:%#x\ngot :%#x", tt.want, got)
			}
		})
	}
}
