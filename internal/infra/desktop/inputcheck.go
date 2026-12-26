package desktop

import (
	"slices"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

// inputCheckBackTicks は「入力を確かめる」のページで、Esc・Backspace かゲームパッドの下のボタン（メニューで戻るボタン）を押し続けて
// 戻るまでのティック数（約 1 秒）。押した瞬間に戻ると、そのキーやボタンを試せないため（短く押すと、押した入力として出す）。
const inputCheckBackTicks = 60

// inputCheck は「入力を確かめる」のページ（App.CheckingInputs）を出しているあいだ、押している入力を集めて App に渡す。
type inputCheck struct {
	keys []ebiten.Key
}

// update は 1 ティックぶん、入力の様子を App に渡す。ページを出していなければ false を返す（そのときはメニューの操作をする）。
// 出しているあいだは押した入力をメニューの操作に使わず、戻るのは Esc・Backspace・ゲームパッドの下のボタンの長押しと、マウスの右ボタン・
// 「戻る」のクリックだけ。メニューを開く・閉じる操作（ホームボタン・SELECT と START）はいつもどおり効く。
func (c *inputCheck) update(app *emulator.App, pads *gamepads, ib *inputBindings, l menuLayout) bool {
	if !app.CheckingInputs() {
		return false
	}
	switch {
	case pads.justPressedMenuButton():
		app.ToggleMenu()
		return true
	case inpututil.KeyPressDuration(ebiten.KeyEscape) == inputCheckBackTicks, inpututil.KeyPressDuration(ebiten.KeyBackspace) == inputCheckBackTicks,
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight), pads.heldFor(menuBackButton, inputCheckBackTicks):
		app.Press(emulator.MenuKeyBack)
		return true
	case inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft):
		x, y := ebiten.CursorPosition()
		if r := l.row(float64(x), float64(y), app.MenuView(l.rows).Separated); r >= 0 {
			app.Click(r)
		}
		if !app.CheckingInputs() {
			return true
		}
	}
	c.keys = inpututil.AppendPressedKeys(c.keys[:0])
	status := emulator.InputStatus{Keyboard: keyboardDevice(c.keys, ib.keys)}
	for _, id := range pads.ids {
		status.Gamepads = append(status.Gamepads, gamepadDevice(id, ib.gamepad))
	}
	app.ShowInputs(status)
	return true
}

// keyboardDevice は押しているキー keys と、それを割り当て bindings で論理ボタンにしたものを返す。
// 左右どちらでもよいキー（Shift など）は、左か右のキーと重なるので表記には出さない。
func keyboardDevice(keys []ebiten.Key, bindings []keyBinding) emulator.InputDevice {
	var d emulator.InputDevice
	for _, k := range keys {
		if _, both := bothSideKeys[k]; both {
			continue
		}
		d.Pressed = append(d.Pressed, keyLabel(k.String()))
	}
	d.Buttons = pressedButtons(bindings, func(k ebiten.Key) bool {
		if sides, both := bothSideKeys[k]; both {
			return slices.ContainsFunc(sides, func(s ebiten.Key) bool { return slices.Contains(keys, s) })
		}
		return slices.Contains(keys, k)
	})
	return d
}

// gamepadDevice はゲームパッド id の名前・使えるか・押しているボタンを返す。
func gamepadDevice(id ebiten.GamepadID, bindings []gamepadBinding) emulator.InputDevice {
	name := ebiten.GamepadName(id)
	if !ebiten.IsStandardGamepadLayoutAvailable(id) {
		return rawGamepadDevice(name, ebiten.GamepadButtonCount(id), func(b ebiten.GamepadButton) bool { return ebiten.IsGamepadButtonPressed(id, b) })
	}
	pressed := func(b ebiten.StandardGamepadButton) bool { return ebiten.IsStandardGamepadButtonPressed(id, b) }
	axis := func(a ebiten.StandardGamepadAxis) float64 { return ebiten.StandardGamepadAxisValue(id, a) }
	return standardGamepadDevice(name, bindings, pressed, axis)
}

// standardGamepadDevice は標準の配置で読めるゲームパッドで押しているボタン（位置の表記）と左スティックの向き、
// それを割り当て bindings で論理ボタンにしたものを返す。pressed・axis は gamepadButtons と同じ。
func standardGamepadDevice(name string, bindings []gamepadBinding, pressed func(ebiten.StandardGamepadButton) bool, axis func(ebiten.StandardGamepadAxis) float64) emulator.InputDevice {
	d := emulator.InputDevice{Name: name}
	for b := ebiten.StandardGamepadButton(0); b <= ebiten.StandardGamepadButtonMax; b++ {
		if pressed(b) {
			d.Pressed = append(d.Pressed, gamepadLabel(gamepadButtonNames[b]))
		}
	}
	x, y := axis(ebiten.StandardGamepadAxisLeftStickHorizontal), axis(ebiten.StandardGamepadAxisLeftStickVertical)
	switch {
	case x <= -stickThreshold:
		d.Pressed = append(d.Pressed, "スティック←")
	case x >= stickThreshold:
		d.Pressed = append(d.Pressed, "スティック→")
	}
	switch {
	case y <= -stickThreshold:
		d.Pressed = append(d.Pressed, "スティック↑")
	case y >= stickThreshold:
		d.Pressed = append(d.Pressed, "スティック↓")
	}
	d.Buttons = gamepadButtons(bindings, pressed, axis)
	return d
}

// rawGamepadDevice は標準の配置で読めないゲームパッド（使わない）で押しているボタンを、ライブラリが付けた番号で返す。
// 割り当てには使えないが、OS には見えていることが分かる。count はボタンの数、pressed は ebiten.IsGamepadButtonPressed。
func rawGamepadDevice(name string, count int, pressed func(ebiten.GamepadButton) bool) emulator.InputDevice {
	d := emulator.InputDevice{Name: name, Unusable: true}
	for b := range count {
		if pressed(ebiten.GamepadButton(b)) {
			d.Pressed = append(d.Pressed, "ボタン "+strconv.Itoa(b))
		}
	}
	return d
}
