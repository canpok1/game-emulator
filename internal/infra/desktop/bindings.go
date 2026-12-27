package desktop

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 人の入力の割り当て（emulator.Bindings）を、Ebitengine のキーとゲームパッドのボタンに直す。
// 割り当ての名前は、キーボードは Ebitengine のキー名（ebiten.Key の String と同じ。大文字小文字は問わない）、
// ゲームパッドは gamepadButtonNames の名前にする。

// reservedKeys はメニューを開くなど、エミュレータの操作に使うキー。割り当てを間違えても操作できなくならないように、ゲームのボタンには割り当てない。
// game.Update・menuInput で使うキーを変えたら、ここも合わせる。
var reservedKeys = []ebiten.Key{ebiten.KeyEscape, ebiten.KeyF8, ebiten.KeyF9, ebiten.KeyF11}

// reservedGamepadButtons はメニューを開くのに使うゲームパッドのボタン（ホームボタン）。ゲームのボタンには割り当てない。
var reservedGamepadButtons = []ebiten.StandardGamepadButton{ebiten.StandardGamepadButtonCenterCenter}

// gamepadButtonNames は設定のファイルに書くゲームパッドのボタンの名前。標準配置のボタンの位置を表す（Ebitengine の StandardGamepadButton の名前から頭を除いたもの）。
var gamepadButtonNames = map[ebiten.StandardGamepadButton]string{
	ebiten.StandardGamepadButtonRightBottom:      "RightBottom",
	ebiten.StandardGamepadButtonRightRight:       "RightRight",
	ebiten.StandardGamepadButtonRightLeft:        "RightLeft",
	ebiten.StandardGamepadButtonRightTop:         "RightTop",
	ebiten.StandardGamepadButtonFrontTopLeft:     "FrontTopLeft",
	ebiten.StandardGamepadButtonFrontTopRight:    "FrontTopRight",
	ebiten.StandardGamepadButtonFrontBottomLeft:  "FrontBottomLeft",
	ebiten.StandardGamepadButtonFrontBottomRight: "FrontBottomRight",
	ebiten.StandardGamepadButtonCenterLeft:       "CenterLeft",
	ebiten.StandardGamepadButtonCenterRight:      "CenterRight",
	ebiten.StandardGamepadButtonLeftStick:        "LeftStick",
	ebiten.StandardGamepadButtonRightStick:       "RightStick",
	ebiten.StandardGamepadButtonLeftTop:          "LeftTop",
	ebiten.StandardGamepadButtonLeftBottom:       "LeftBottom",
	ebiten.StandardGamepadButtonLeftLeft:         "LeftLeft",
	ebiten.StandardGamepadButtonLeftRight:        "LeftRight",
	ebiten.StandardGamepadButtonCenterCenter:     "CenterCenter",
	gamepadLeftStickUp:                           "LeftStickUp",
	gamepadLeftStickDown:                         "LeftStickDown",
	gamepadLeftStickLeft:                         "LeftStickLeft",
	gamepadLeftStickRight:                        "LeftStickRight",
	gamepadRightStickUp:                          "RightStickUp",
	gamepadRightStickDown:                        "RightStickDown",
	gamepadRightStickLeft:                        "RightStickLeft",
	gamepadRightStickRight:                       "RightStickRight",
}

// DefaultBindings は既定の割り当て（defaultKeyBindings・defaultGamepadBindings）を名前にしたもの。emulator.NewApp に渡す。
func DefaultBindings() emulator.Bindings {
	b := emulator.Bindings{Keyboard: emulator.InputBindings{}, Gamepad: emulator.InputBindings{}}
	for _, kb := range defaultKeyBindings {
		b.Keyboard[kb.button] = append(b.Keyboard[kb.button], kb.key.String())
	}
	for _, gb := range defaultGamepadBindings {
		b.Gamepad[gb.button] = append(b.Gamepad[gb.button], gamepadButtonNames[gb.gamepad])
	}
	return b
}

// InputNames は割り当ての入力の名前をそろえるもの。emulator.NewApp に渡す。
func InputNames() emulator.InputNames {
	return emulator.InputNames{
		Keyboard: expandKeyName, Gamepad: expandGamepadButtonName,
		KeyboardLabel: keyLabel, GamepadLabel: gamepadLabel,
	}
}

// bothSideKeys は左右どちらを押しても押したことになるキーと、その左右のキー。
var bothSideKeys = map[ebiten.Key][]ebiten.Key{
	ebiten.KeyShift:   {ebiten.KeyShiftLeft, ebiten.KeyShiftRight},
	ebiten.KeyControl: {ebiten.KeyControlLeft, ebiten.KeyControlRight},
	ebiten.KeyAlt:     {ebiten.KeyAltLeft, ebiten.KeyAltRight},
	ebiten.KeyMeta:    {ebiten.KeyMetaLeft, ebiten.KeyMetaRight},
}

// expandKeyName はキーの名前を正式な名前にする（Up は ArrowUp に、0 は Digit0 に）。左右どちらでもよいキー（Shift など）は、
// 左と右のキーの 2 つにする（ShiftLeft を別のボタンに割り当てたときに、重なりに気づけるように）。読めない名前なら nil。
func expandKeyName(name string) []string {
	var k ebiten.Key
	if err := k.UnmarshalText([]byte(name)); err != nil {
		return nil
	}
	sides, ok := bothSideKeys[k]
	if !ok {
		return []string{k.String()}
	}
	names := make([]string, len(sides))
	for i, side := range sides {
		names[i] = side.String()
	}
	return names
}

// expandGamepadButtonName はゲームパッドのボタンの名前を、gamepadButtonNames の書き方にそろえる。読めない名前なら nil。
func expandGamepadButtonName(name string) []string {
	for _, n := range gamepadButtonNames {
		if strings.EqualFold(n, name) {
			return []string{n}
		}
	}
	return nil
}

// parseKey はキーの名前を Ebitengine のキーにする。
func parseKey(name string) (ebiten.Key, error) {
	var k ebiten.Key
	if err := k.UnmarshalText([]byte(name)); err != nil {
		return 0, fmt.Errorf("failed to parse key name, name is unknown; key: %v: %w", name, err)
	}
	if slices.Contains(reservedKeys, k) {
		return 0, fmt.Errorf("failed to parse key name, key is reserved for emulator; key: %v", name)
	}
	return k, nil
}

// parseGamepadButton はゲームパッドのボタンの名前を、標準配置のボタンにする。
func parseGamepadButton(name string) (ebiten.StandardGamepadButton, error) {
	for b, n := range gamepadButtonNames {
		if !strings.EqualFold(n, name) {
			continue
		}
		if slices.Contains(reservedGamepadButtons, b) {
			return 0, fmt.Errorf("failed to parse gamepad button name, button is reserved for emulator; button: %v", name)
		}
		return b, nil
	}
	return 0, fmt.Errorf("failed to parse gamepad button name, name is unknown; button: %v", name)
}

// keyBindingsFrom は割り当てを、キーボードの割り当ての表にする。読めない名前と、エミュレータの操作に使うキーは飛ばし、ほかを使ったうえでエラーを返す。
func keyBindingsFrom(ib emulator.InputBindings) ([]keyBinding, error) {
	var got []keyBinding
	var errs []error
	for _, b := range emulator.BindingButtons {
		for _, name := range ib[b] {
			k, err := parseKey(name)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			got = append(got, keyBinding{button: b, key: k})
		}
	}
	return got, errors.Join(errs...)
}

// gamepadBindingsFrom は割り当てを、ゲームパッドの割り当ての表にする。読めない名前と、エミュレータの操作に使うボタンは飛ばし、ほかを使ったうえでエラーを返す。
func gamepadBindingsFrom(ib emulator.InputBindings) ([]gamepadBinding, error) {
	var got []gamepadBinding
	var errs []error
	for _, b := range emulator.BindingButtons {
		for _, name := range ib[b] {
			gb, err := parseGamepadButton(name)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			got = append(got, gamepadBinding{button: b, gamepad: gb})
		}
	}
	return got, errors.Join(errs...)
}

// inputBindings は、いま使っている割り当て（App.Bindings を Ebitengine のキーとボタンに直したもの）。
type inputBindings struct {
	applied  bool              // 一度でも割り当てを映したか
	bindings emulator.Bindings // 映した割り当ての写し。App の割り当てと比べて、変わったら映し直す
	keys     []keyBinding
	gamepad  []gamepadBinding
}

// update は App の割り当て b が、映した割り当てと違えば映し直す。読めない名前があれば、ほかを映したうえでエラーを返す。
func (ib *inputBindings) update(b emulator.Bindings) error {
	if ib.applied && ib.bindings.Equal(b) {
		return nil
	}
	ib.applied = true
	ib.bindings = b.Clone()
	var errKeys, errPad error
	ib.keys, errKeys = keyBindingsFrom(b.Keyboard)
	ib.gamepad, errPad = gamepadBindingsFrom(b.Gamepad)
	if err := errors.Join(errKeys, errPad); err != nil {
		return fmt.Errorf("failed to apply bindings: %w", err)
	}
	return nil
}

// keyLabels はメニューの「操作方法」で、キーの名前の代わりに出す表記。無いキーは名前のまま出す。
var keyLabels = map[string]string{
	"ArrowUp": "↑", "ArrowDown": "↓", "ArrowLeft": "←", "ArrowRight": "→",
	"ShiftLeft": "左Shift", "ShiftRight": "右Shift", "ControlLeft": "左Control", "ControlRight": "右Control",
	"AltLeft": "左Alt", "AltRight": "右Alt", "MetaLeft": "左Meta", "MetaRight": "右Meta",
	"Escape": "Esc",
}

// gamepadLabels はメニューの「操作方法」に出すゲームパッドのボタンの表記。右側の 4 つは位置で呼ぶ。
var gamepadLabels = map[string]string{
	"RightBottom": "下", "RightRight": "右", "RightLeft": "左", "RightTop": "上",
	"FrontTopLeft": "LB", "FrontTopRight": "RB", "FrontBottomLeft": "LT", "FrontBottomRight": "RT",
	"CenterLeft": "セレクト", "CenterRight": "スタート", "LeftStick": "左スティック押し込み", "RightStick": "右スティック押し込み",
	"LeftTop": "十字↑", "LeftBottom": "十字↓", "LeftLeft": "十字←", "LeftRight": "十字→",
	"LeftStickUp": "左スティック↑", "LeftStickDown": "左スティック↓", "LeftStickLeft": "左スティック←", "LeftStickRight": "左スティック→",
	"RightStickUp": "右スティック↑", "RightStickDown": "右スティック↓", "RightStickLeft": "右スティック←", "RightStickRight": "右スティック→",
}

// bindingLabel は 1 つの論理ボタンに割り当てた入力を、label で表記に直して並べる。割り当てが無ければ「なし」。
func bindingLabel(names []string, label func(string) string) string {
	if len(names) == 0 {
		return "なし"
	}
	labels := make([]string, len(names))
	for i, n := range names {
		labels[i] = label(n)
	}
	return strings.Join(labels, "/")
}

// bindingLines は割り当てを、メニューの「操作方法」の行にする（十字の上下・左右、A〜R、START と SELECT の 4 行）。
func bindingLines(ib emulator.InputBindings, label func(string) string) []string {
	l := func(b machine.Button) string { return bindingLabel(ib[b], label) }
	return []string{
		// 十字は 1 つのボタンに十字ボタンとスティックの両方を割り当てると長くなるので、上下と左右の 2 行に分ける
		"十字の上下: " + l(machine.ButtonUp) + " " + l(machine.ButtonDown),
		"十字の左右: " + l(machine.ButtonLeft) + " " + l(machine.ButtonRight),
		fmt.Sprintf("A: %s  B: %s  X: %s  Y: %s  L: %s  R: %s",
			l(machine.ButtonA), l(machine.ButtonB), l(machine.ButtonX), l(machine.ButtonY), l(machine.ButtonL), l(machine.ButtonR)),
		fmt.Sprintf("START: %s  SELECT: %s", l(machine.ButtonStart), l(machine.ButtonSelect)),
	}
}

// keyLabel はキーの名前を、メニューに出す表記にする。
func keyLabel(name string) string {
	return labelOf(keyLabels, name)
}

// gamepadLabel はゲームパッドのボタンの名前を、メニューに出す表記にする。
func gamepadLabel(name string) string {
	return labelOf(gamepadLabels, name)
}

// labelOf は names にある表記を返す。無ければ name のまま返す（大文字小文字は問わない）。
func labelOf(names map[string]string, name string) string {
	for n, label := range names {
		if strings.EqualFold(n, name) {
			return label
		}
	}
	return name
}

// captureClearTicks は、入力を待っているあいだに Esc を押し続けると、割り当てなしにするまでのティック数（約 1 秒）。
const captureClearTicks = 60

// inputCapture は、割り当てる入力を待っているあいだ（App.Capturing）に押された入力を App に渡す。
type inputCapture struct {
	waiting  bool // 前のティックに入力を待っていたか（待ち始めを見分ける）
	ticks    int  // 最後に押してから（何も押していなければ待ち始めてから）のティック数
	escTicks int  // Esc を押し続けているティック数
	keys     []ebiten.Key
	sticks   map[string]bool // この待ちでもう向きを拾ったスティック（LeftStick・RightStick）
}

// update は 1 ティックぶん、割り当てる入力を待つ。待っていなければ false を返す（そのときはメニューの操作をする）。
// どちらの種類も Esc を短く押して離したときと、emulator.CaptureTimeoutTicks のあいだ何も押さなかったときに決定し、Esc を
// captureClearTicks 押し続けると割り当てなしにする。マウスの右ボタンで取り消し、左ボタンで一覧の項目（待っている行で決定・取り消す・空にする）を選ぶ。
// エミュレータの操作に使うキー・ボタンは飛ばす。
func (c *inputCapture) update(app *emulator.App, pads *gamepads, l menuLayout) bool {
	kind, ok := app.Capturing()
	if !ok {
		c.waiting = false
		return false
	}
	if !c.waiting {
		*c = inputCapture{waiting: true, keys: c.keys[:0], sticks: map[string]bool{}}
	}
	c.ticks++
	if ebiten.IsKeyPressed(ebiten.KeyEscape) {
		c.escTicks++
		c.ticks = 0 // 押し続けているあいだは時間切れにしない
		if c.escTicks == captureClearTicks {
			app.ClearCapture()
		}
		return true
	}
	escTicks := c.escTicks
	c.escTicks = 0
	switch {
	case escTicks > 0 && escTicks < captureClearTicks, c.ticks > emulator.CaptureTimeoutTicks:
		app.FinishCapture()
		return true
	case inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight):
		app.CancelCapture()
		return true
	case inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft):
		x, y := ebiten.CursorPosition()
		if r := l.row(float64(x), float64(y), app.MenuView(l.rows).Separated); r >= 0 {
			app.Click(r)
		}
		return true
	}
	var name string
	if kind == emulator.InputGamepad {
		name = c.oneDirectionPerStick(pads.justPressedButtonName())
	} else {
		c.keys = inpututil.AppendJustPressedKeys(c.keys[:0])
		name = capturedKeyName(c.keys)
	}
	if name != "" {
		app.Capture(name)
		c.ticks = 0
	}
	return true
}

// oneDirectionPerStick は、この待ちですでに向きを拾ったスティックの別の向き name を空にする（それ以外はそのまま返す）。
// 斜めに倒すと 2 つの向きが続けて入り、意図しない向きまで割り当てて、ほかのボタンから奪ってしまうため。
func (c *inputCapture) oneDirectionPerStick(name string) string {
	stick, ok := stickOf(name)
	if !ok {
		return name
	}
	if c.sticks[stick] {
		return ""
	}
	c.sticks[stick] = true
	return name
}

// stickOf はスティックの向きの名前（LeftStickUp など）から、スティックの名前（LeftStick・RightStick）を返す。スティックの向きでなければ false。
func stickOf(name string) (string, bool) {
	for b := gamepadLeftStickUp; b <= gamepadInputMax; b++ {
		if gamepadButtonNames[b] != name {
			continue
		}
		if b <= gamepadLeftStickRight {
			return "LeftStick", true
		}
		return "RightStick", true
	}
	return "", false
}

// capturedKeyName は押した瞬間のキーから、割り当てるキーの名前を選ぶ。エミュレータの操作に使うキーと、
// 左右どちらでもよいキー（Shift など。同時に左か右のキーも押されているので、そちらを使う）は飛ばす。無ければ空。
func capturedKeyName(keys []ebiten.Key) string {
	for _, k := range keys {
		if _, both := bothSideKeys[k]; both || slices.Contains(reservedKeys, k) {
			continue
		}
		return k.String()
	}
	return ""
}
