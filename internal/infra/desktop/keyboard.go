package desktop

import (
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// keyBinding は論理ボタン 1 つに割り当てるキー。
type keyBinding struct {
	button machine.Button
	key    ebiten.Key
}

// defaultKeyBindings はキーボードの既定の割り当て（設定のファイルの key_bindings に書いていない論理ボタンに使う。bindings.go）。A・B・X・Y・L・R は同じ文字のキーにする（nes-go の A・B・Shift・Space・矢印を引き継ぐ）。
// ebiten のキーは US 配列での位置を表すので、AZERTY などの配列では刻印の文字と合わないことがある。
var defaultKeyBindings = []keyBinding{
	{button: machine.ButtonUp, key: ebiten.KeyArrowUp},
	{button: machine.ButtonDown, key: ebiten.KeyArrowDown},
	{button: machine.ButtonLeft, key: ebiten.KeyArrowLeft},
	{button: machine.ButtonRight, key: ebiten.KeyArrowRight},
	{button: machine.ButtonA, key: ebiten.KeyA},
	{button: machine.ButtonB, key: ebiten.KeyB},
	{button: machine.ButtonX, key: ebiten.KeyX},
	{button: machine.ButtonY, key: ebiten.KeyY},
	{button: machine.ButtonL, key: ebiten.KeyL},
	{button: machine.ButtonR, key: ebiten.KeyR},
	{button: machine.ButtonStart, key: ebiten.KeySpace},
	{button: machine.ButtonSelect, key: ebiten.KeyShift},
}

// pressedButtons は、押されているキー（pressed が true を返すキー）に割り当てた論理ボタンの組を返す。
// pressed は ebiten.IsKeyPressed。テストでは偽の関数を渡す。
func pressedButtons(bindings []keyBinding, pressed func(ebiten.Key) bool) machine.Buttons {
	var bs machine.Buttons
	for _, b := range bindings {
		if pressed(b.key) {
			bs = bs.With(b.button)
		}
	}
	return bs
}
