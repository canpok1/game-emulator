package desktop

import (
	"log/slog"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// gamepadBinding は論理ボタン 1 つに割り当てる、標準配置のゲームパッドのボタン。
type gamepadBinding struct {
	button  machine.Button
	gamepad ebiten.StandardGamepadButton
}

// defaultGamepadBindings はゲームパッドの既定の割り当て（設定のファイルの gamepad_bindings に書いていない論理ボタンに使う。bindings.go）。右側の 4 つのボタンは、刻印ではなく位置で割り当てる
// （右＝A・下＝B・上＝X・左＝Y。SFC のコントローラと同じ並び）。Xbox 系のパッドでは刻印の A と B、X と Y がそれぞれ入れ替わる。
var defaultGamepadBindings = []gamepadBinding{
	// 十字は十字ボタンと左スティック
	{button: machine.ButtonUp, gamepad: ebiten.StandardGamepadButtonLeftTop},
	{button: machine.ButtonUp, gamepad: gamepadLeftStickUp},
	{button: machine.ButtonDown, gamepad: ebiten.StandardGamepadButtonLeftBottom},
	{button: machine.ButtonDown, gamepad: gamepadLeftStickDown},
	{button: machine.ButtonLeft, gamepad: ebiten.StandardGamepadButtonLeftLeft},
	{button: machine.ButtonLeft, gamepad: gamepadLeftStickLeft},
	{button: machine.ButtonRight, gamepad: ebiten.StandardGamepadButtonLeftRight},
	{button: machine.ButtonRight, gamepad: gamepadLeftStickRight},
	{button: machine.ButtonA, gamepad: ebiten.StandardGamepadButtonRightRight},
	{button: machine.ButtonB, gamepad: ebiten.StandardGamepadButtonRightBottom},
	{button: machine.ButtonX, gamepad: ebiten.StandardGamepadButtonRightTop},
	{button: machine.ButtonY, gamepad: ebiten.StandardGamepadButtonRightLeft},
	{button: machine.ButtonL, gamepad: ebiten.StandardGamepadButtonFrontTopLeft},
	{button: machine.ButtonR, gamepad: ebiten.StandardGamepadButtonFrontTopRight},
	{button: machine.ButtonStart, gamepad: ebiten.StandardGamepadButtonCenterRight},
	{button: machine.ButtonSelect, gamepad: ebiten.StandardGamepadButtonCenterLeft},
}

// スティックの向き。標準配置のボタン（ebiten.StandardGamepadButton）の続きの番号に置き、ボタンと同じように名前を付けて割り当てる。
// 倒した大きさが stickThreshold 以上なら押したとみなす。
const (
	gamepadLeftStickUp ebiten.StandardGamepadButton = ebiten.StandardGamepadButtonMax + 1 + iota
	gamepadLeftStickDown
	gamepadLeftStickLeft
	gamepadLeftStickRight
	gamepadRightStickUp
	gamepadRightStickDown
	gamepadRightStickLeft
	gamepadRightStickRight
	// gamepadInputMax は割り当てられるゲームパッドの入力（ボタンとスティックの向き）の最後の番号。
	gamepadInputMax = gamepadRightStickRight
)

// stickThreshold はスティックの向きを押したとみなす傾きの大きさ（-1.0〜1.0 のうち）。
const stickThreshold = 0.5

// stickDirection はスティックの向き 1 つが見る軸と、その向き（上・左が負）。
type stickDirection struct {
	axis     ebiten.StandardGamepadAxis
	negative bool
}

// stickDirections はスティックの向きごとの軸と向き。
var stickDirections = map[ebiten.StandardGamepadButton]stickDirection{
	gamepadLeftStickUp:     {axis: ebiten.StandardGamepadAxisLeftStickVertical, negative: true},
	gamepadLeftStickDown:   {axis: ebiten.StandardGamepadAxisLeftStickVertical},
	gamepadLeftStickLeft:   {axis: ebiten.StandardGamepadAxisLeftStickHorizontal, negative: true},
	gamepadLeftStickRight:  {axis: ebiten.StandardGamepadAxisLeftStickHorizontal},
	gamepadRightStickUp:    {axis: ebiten.StandardGamepadAxisRightStickVertical, negative: true},
	gamepadRightStickDown:  {axis: ebiten.StandardGamepadAxisRightStickVertical},
	gamepadRightStickLeft:  {axis: ebiten.StandardGamepadAxisRightStickHorizontal, negative: true},
	gamepadRightStickRight: {axis: ebiten.StandardGamepadAxisRightStickHorizontal},
}

// gamepadInputPressed は、ゲームパッドの入力 b（ボタンかスティックの向き）が押されているかを返す。pressed・axis は gamepadButtons と同じ。
func gamepadInputPressed(b ebiten.StandardGamepadButton, pressed func(ebiten.StandardGamepadButton) bool, axis func(ebiten.StandardGamepadAxis) float64) bool {
	d, ok := stickDirections[b]
	if !ok {
		return pressed(b)
	}
	v := axis(d.axis)
	if d.negative {
		return v <= -stickThreshold
	}
	return v >= stickThreshold
}

// gamepadButtons は 1 台のゲームパッドで押されているボタンとスティックの傾きから、割り当て bindings で論理ボタンの組を返す。
// pressed は ebiten.IsStandardGamepadButtonPressed、axis は ebiten.StandardGamepadAxisValue を 1 台ぶんに包んだもの。
// テストでは偽の関数を渡す。
func gamepadButtons(bindings []gamepadBinding, pressed func(ebiten.StandardGamepadButton) bool, axis func(ebiten.StandardGamepadAxis) float64) machine.Buttons {
	var bs machine.Buttons
	for _, b := range bindings {
		if gamepadInputPressed(b.gamepad, pressed, axis) {
			bs = bs.With(b.button)
		}
	}
	return bs
}

// gamepads はゲームパッドの一覧を毎ティック取り直すときに使い回す、ID の入れ物。
type gamepads struct {
	ids []ebiten.GamepadID
	// ignored は標準配置として認識できず、使わないことをログに出したゲームパッド。同じパッドで何度も出さない
	ignored map[ebiten.GamepadID]bool
	// sticks はゲームパッドごとの、スティックの向きそれぞれを倒し続けているティック数（倒していなければ 0。添字は stickIndex）。
	// 倒した瞬間と、倒し続けたときの繰り返し（メニュー）を見るのに使う
	sticks map[ebiten.GamepadID][stickDirectionCount]int
}

// stickDirectionCount はスティックの向きの数（左右のスティックの上下左右）。
const stickDirectionCount = int(gamepadInputMax-gamepadLeftStickUp) + 1

// stickIndex はスティックの向き b を、gamepads.sticks の添字にする。
func stickIndex(b ebiten.StandardGamepadButton) int {
	return int(b - gamepadLeftStickUp)
}

// pressedButtons は、つながっているゲームパッドすべてで押されている論理ボタンの組を、割り当て bindings で返す（どれで押しても 1P になる）。
// 標準配置として認識できないゲームパッドは使わない。
func (g *gamepads) pressedButtons(bindings []gamepadBinding) machine.Buttons {
	g.ids = ebiten.AppendGamepadIDs(g.ids[:0])
	var bs machine.Buttons
	for _, id := range g.ids {
		if !ebiten.IsStandardGamepadLayoutAvailable(id) {
			g.logIgnored(id)
			continue
		}
		pressed := func(b ebiten.StandardGamepadButton) bool { return ebiten.IsStandardGamepadButtonPressed(id, b) }
		axis := func(a ebiten.StandardGamepadAxis) float64 { return ebiten.StandardGamepadAxisValue(id, a) }
		bs |= gamepadButtons(bindings, pressed, axis)
		g.updateSticks(id, axis)
	}
	return bs
}

// updateSticks はゲームパッド id でスティックの向きそれぞれを倒し続けているティック数を数える（毎ティック呼ぶ）。
func (g *gamepads) updateSticks(id ebiten.GamepadID, axis func(ebiten.StandardGamepadAxis) float64) {
	if g.sticks == nil {
		g.sticks = map[ebiten.GamepadID][stickDirectionCount]int{}
	}
	d := g.sticks[id]
	for b := gamepadLeftStickUp; b <= gamepadInputMax; b++ {
		if gamepadInputPressed(b, nil, axis) {
			d[stickIndex(b)]++
		} else {
			d[stickIndex(b)] = 0
		}
	}
	g.sticks[id] = d
}

// stickDuration は、ゲームパッド id でスティックの向き b を倒し続けているティック数を返す（標準配置で読めないパッドは 0）。
func (g *gamepads) stickDuration(id ebiten.GamepadID, b ebiten.StandardGamepadButton) int {
	if !ebiten.IsStandardGamepadLayoutAvailable(id) {
		return 0
	}
	return g.sticks[id][stickIndex(b)]
}

// stickRepeated は、どれかのゲームパッドでスティックの向き b を倒した瞬間か、倒し続けたときの繰り返しかを返す（メニューで使う）。
func (g *gamepads) stickRepeated(b ebiten.StandardGamepadButton) bool {
	for _, id := range g.ids {
		if isRepeat(g.stickDuration(id, b)) {
			return true
		}
	}
	return false
}

// logIgnored は、標準配置として認識できないゲームパッドを使わないことを、パッドごとに 1 回だけログに出す。
func (g *gamepads) logIgnored(id ebiten.GamepadID) {
	if g.ignored[id] {
		return
	}
	if g.ignored == nil {
		g.ignored = map[ebiten.GamepadID]bool{}
	}
	g.ignored[id] = true
	slog.Info("gamepad is ignored, standard layout is not available", slog.String("name", ebiten.GamepadName(id)), slog.String("sdl_id", ebiten.GamepadSDLID(id)))
}

// メニューで使うゲームパッドのボタン。ゲームと同じく位置で決める（右＝決定、下＝戻る）。
const (
	menuEnterButton = ebiten.StandardGamepadButtonRightRight
	menuBackButton  = ebiten.StandardGamepadButtonRightBottom
)

// justPressed は、つながっている標準配置のゲームパッドのどれかで b を押した瞬間かを返す。
func (g *gamepads) justPressed(b ebiten.StandardGamepadButton) bool {
	for _, id := range g.ids {
		if ebiten.IsStandardGamepadLayoutAvailable(id) && inpututil.IsStandardGamepadButtonJustPressed(id, b) {
			return true
		}
	}
	return false
}

// repeated は、どれかのゲームパッドで b を押した瞬間か、押し続けたときの繰り返しかを返す。
func (g *gamepads) repeated(b ebiten.StandardGamepadButton) bool {
	for _, id := range g.ids {
		if ebiten.IsStandardGamepadLayoutAvailable(id) && isRepeat(inpututil.StandardGamepadButtonPressDuration(id, b)) {
			return true
		}
	}
	return false
}

// justPressedMenuButton は、どれかのゲームパッドでメニューを開く・閉じる操作をした瞬間かを返す。
// ホームボタンを押したときと、SELECT と START を両方押したとき（後から押したほうを押した瞬間）。
func (g *gamepads) justPressedMenuButton() bool {
	for _, id := range g.ids {
		if !ebiten.IsStandardGamepadLayoutAvailable(id) {
			continue
		}
		duration := func(b ebiten.StandardGamepadButton) int { return inpututil.StandardGamepadButtonPressDuration(id, b) }
		if isMenuCombo(duration(ebiten.StandardGamepadButtonCenterCenter), duration(ebiten.StandardGamepadButtonCenterLeft), duration(ebiten.StandardGamepadButtonCenterRight)) {
			return true
		}
	}
	return false
}

// isMenuCombo は、ホーム・SELECT・START を押してからのティック数（押していなければ 0）から、
// メニューを開く・閉じる操作をした瞬間かを返す。
func isMenuCombo(home, selectButton, start int) bool {
	if home == 1 {
		return true
	}
	return selectButton > 0 && start > 0 && (selectButton == 1 || start == 1)
}

// justPressedInput は、つながっている標準配置のゲームパッドのどれかで、入力 b（ボタンかスティックの向き）を押した（倒した）瞬間かを返す。
func (g *gamepads) justPressedInput(b ebiten.StandardGamepadButton) bool {
	if _, ok := stickDirections[b]; !ok {
		return g.justPressed(b)
	}
	for _, id := range g.ids {
		if g.stickDuration(id, b) == 1 {
			return true
		}
	}
	return false
}

// justPressedButtonName は、つながっている標準配置のゲームパッドのどれかで押した（倒した）瞬間の入力（ボタンかスティックの向き）の名前を返す
// （割り当てに使う）。エミュレータの操作に使うボタン（ホーム）は飛ばす。無ければ空。
func (g *gamepads) justPressedButtonName() string {
	for b := ebiten.StandardGamepadButton(0); b <= gamepadInputMax; b++ {
		if slices.Contains(reservedGamepadButtons, b) || !g.justPressedInput(b) {
			continue
		}
		return gamepadButtonNames[b]
	}
	return ""
}

// heldFor は、つながっている標準配置のゲームパッドのどれかで、b をちょうど ticks ティック押し続けたかを返す（押し続けても 1 回だけ true）。
func (g *gamepads) heldFor(b ebiten.StandardGamepadButton, ticks int) bool {
	for _, id := range g.ids {
		if ebiten.IsStandardGamepadLayoutAvailable(id) && inpututil.StandardGamepadButtonPressDuration(id, b) == ticks {
			return true
		}
	}
	return false
}
