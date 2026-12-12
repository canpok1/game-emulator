package gb

import "github.com/canpok1/game-emulator/internal/domain/machine"

// 仕様: docs/spec/gb/joypad.md

const (
	// joypAddr は JOYP のアドレス。
	joypAddr = 0xFF00
	// joypSelectButtons・joypSelectDpad は JOYP の選ぶビット（0 で選ぶ）。
	joypSelectButtons = 0x20
	joypSelectDpad    = 0x10
	joypSelectMask    = joypSelectButtons | joypSelectDpad
	// joypLines は読む 4 本の線（bit 0〜3。押されていると 0）。
	joypLines = 0x0F
	// joypUnused は使われていないビット（読むと 1）。
	joypUnused = 0xC0
	// powerOnJOYPSelect は電源投入時の JOYP（$CF）の選ぶビット（両方を選んでいる）。
	powerOnJOYPSelect = 0x00
)

// joypad は JOYP。押されているボタンと、どちらの 4 つを読むかを持つ。
type joypad struct {
	sel     byte // JOYP の bit 4・5（0 で選ぶ）
	buttons byte // ボタン（bit 0〜3 = A・B・SELECT・START。押されていると 1）
	dpad    byte // 十字キー（bit 0〜3 = 右・左・上・下。押されていると 1）
	intr    *interrupts
}

// lines は JOYP の bit 0〜3（選んでいる側で押されているボタンのビットが 0）。両方を選んでいれば、どちらかで押されていれば 0。
func (j *joypad) lines() byte {
	var pressed byte
	if j.sel&joypSelectButtons == 0 {
		pressed |= j.buttons
	}
	if j.sel&joypSelectDpad == 0 {
		pressed |= j.dpad
	}
	return joypLines &^ pressed
}

// read は JOYP を読む。
func (j *joypad) read() byte {
	return joypUnused | j.sel | j.lines()
}

// write は JOYP に書く。書けるのは選ぶビット（bit 4・5）だけ。
func (j *joypad) write(v byte) {
	j.update(func() { j.sel = v & joypSelectMask })
}

// setButtons はフレームの頭で押されているボタンを入れる。
func (j *joypad) setButtons(in machine.Buttons) {
	j.update(func() {
		j.buttons = buttonBits(in, machine.ButtonA, machine.ButtonB, machine.ButtonSelect, machine.ButtonStart)
		j.dpad = buttonBits(in, machine.ButtonRight, machine.ButtonLeft, machine.ButtonUp, machine.ButtonDown)
	})
}

// update は change を行い、JOYP の bit 0〜3 のどれかが 1 から 0 に変わったらジョイパッド割り込みを要求する。
func (j *joypad) update(change func()) {
	before := j.lines()
	change()
	if before&^j.lines() != 0 {
		j.intr.request(intJoypad)
	}
}

// pressed は、選んでいる側のボタンのどれかが押されている（JOYP の bit 0〜3 のどれかが 0）とき true を返す（STOP から起きる条件）。
func (j *joypad) pressed() bool {
	return j.lines() != joypLines
}

// buttonBits は、bs のうち order の順に押されているものを bit 0 から並べる。
func buttonBits(bs machine.Buttons, order ...machine.Button) byte {
	var v byte
	for i, b := range order {
		if bs.Has(b) {
			v |= 1 << i
		}
	}
	return v
}
