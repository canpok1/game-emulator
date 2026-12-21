package emulator

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 人の入力（キーボード・ゲームパッド）を論理ボタンに割り当てる設定（設定のファイルの key_bindings・gamepad_bindings）。
// 入力は名前で持つ。名前はインフラ層が決め（キーボードは Ebitengine のキー名など）、大文字小文字は区別しない。
// 1 つの論理ボタンにはいくつでも入力を割り当てられ、どれを押してもその論理ボタンを押したことになる。
// 1 つの入力は 1 つの論理ボタンにだけ割り当てる。同じ入力かは、名前を InputNames でそろえてから比べる。
// 論理ボタンの名前は自動操作スクリプトと同じ（scriptButtons）。

// InputBindings は 1 種類の入力（キーボードかゲームパッド）の割り当て。論理ボタンごとの入力の名前。
type InputBindings map[machine.Button][]string

// Bindings は人の入力の割り当て。
type Bindings struct {
	// Keyboard はキーボードのキーの割り当て。
	Keyboard InputBindings
	// Gamepad はゲームパッドのボタンの割り当て。つないでいるゲームパッドすべてに同じように効く。
	Gamepad InputBindings
}

// Equal は b と o が同じ割り当てかを返す。
func (b Bindings) Equal(o Bindings) bool {
	return b.Keyboard.equal(o.Keyboard) && b.Gamepad.equal(o.Gamepad)
}

// Clone は b の写しを返す。写しを書き換えても b は変わらない。
func (b Bindings) Clone() Bindings {
	return Bindings{Keyboard: b.Keyboard.clone(), Gamepad: b.Gamepad.clone()}
}

// equal は ib と o が同じ割り当てかを返す。割り当てが無い論理ボタンは、書いていなくても空のリストでも同じとみなす。
func (ib InputBindings) equal(o InputBindings) bool {
	for b, names := range ib {
		if !slices.Equal(names, o[b]) {
			return false
		}
	}
	for b, names := range o {
		if !slices.Equal(names, ib[b]) {
			return false
		}
	}
	return true
}

func (ib InputBindings) clone() InputBindings {
	if ib == nil {
		return nil
	}
	c := make(InputBindings, len(ib))
	for b, names := range ib {
		c[b] = slices.Clone(names)
	}
	return c
}

// BindingButtons は割り当てを決める論理ボタン。設定のファイルを読むときは、この順に入力を割り当てる
// （2 つの論理ボタンに同じ入力を書いたら、この順で先の論理ボタンに割り当てる。順を変えると結果が変わる）。
var BindingButtons = []machine.Button{
	machine.ButtonUp, machine.ButtonDown, machine.ButtonLeft, machine.ButtonRight,
	machine.ButtonA, machine.ButtonB, machine.ButtonX, machine.ButtonY, machine.ButtonL, machine.ButtonR,
	machine.ButtonStart, machine.ButtonSelect,
}

// InputNames は、インフラ層が決める入力の名前をそろえるもの。別名で書いた同じ入力を、同じ名前にするために使う。
type InputNames struct {
	// Keyboard はキーの名前を、そろえた名前のリストにする。別名は正式な名前に、左右どちらでもよいキー（Shift など）は左と右の 2 つにする。
	// 知らない名前なら空を返す（そのときは書いた名前のまま使い、インフラ層が読めない名前としてログに出す）。nil なら名前をそのまま使う。
	Keyboard func(string) []string
	// Gamepad はゲームパッドのボタンの名前を、そろえた名前のリストにする。Keyboard と同じ。
	Gamepad func(string) []string
	// KeyboardLabel はキーの名前を、メニューに出す表記にする（↑ など）。nil なら名前のまま出す。
	KeyboardLabel func(string) string
	// GamepadLabel はゲームパッドのボタンの名前を、メニューに出す表記にする。nil なら名前のまま出す。
	GamepadLabel func(string) string
}

// expandInput は入力の名前を expand でそろえる。expand が nil か、知らない名前なら、名前のまま返す。
func expandInput(expand func(string) []string, name string) []string {
	if expand == nil {
		return []string{name}
	}
	if names := expand(name); len(names) > 0 {
		return names
	}
	return []string{name}
}

// resolveBindings は設定のファイルの割り当て conf（論理ボタンの名前ごとの入力の名前）を、既定の割り当て def に重ねる。
// conf に書いた論理ボタンは書いた入力だけにし（空のリストなら割り当てない）、書いていない論理ボタンは既定のままにする。
// ただし既定の入力のうち、conf で別の論理ボタンに割り当てた入力は外す（1 つの入力は 1 つの論理ボタンにだけ割り当てる）。
// 入力の名前は expand でそろえてから割り当てる（InputNames）。同じ論理ボタンに同じ入力を 2 回書いたら 1 つにする。
// 読めない論理ボタンの名前と、conf で 2 つ目の論理ボタンに書いた入力は飛ばし、ほかを使ったうえでエラーを返す。
func resolveBindings(conf map[string][]string, def InputBindings, expand func(string) []string) (InputBindings, error) {
	var errs []error
	written := map[machine.Button][]string{}
	// 同じ論理ボタンを大文字小文字違いで 2 回書いたときに、どちらを使うかが変わらないように、名前の順に見る
	names := slices.Collect(maps.Keys(conf))
	slices.Sort(names)
	for _, name := range names {
		b, ok := scriptButtons[strings.ToUpper(name)]
		if !ok {
			errs = append(errs, fmt.Errorf("failed to read bindings, button name is unknown; button: %v", name))
			continue
		}
		if _, ok := written[b]; ok {
			errs = append(errs, fmt.Errorf("failed to read bindings, button is written twice; button: %v", name))
			continue
		}
		written[b] = conf[name]
	}

	got := InputBindings{}
	claimed := map[string]machine.Button{} // 割り当てた入力の名前（小文字にしたもの）と、割り当てた論理ボタン
	// claim は入力を論理ボタン b に割り当てる。別の論理ボタンに割り当て済みなら割り当てず false を返す
	claim := func(b machine.Button, input string) bool {
		ok := true
		for _, name := range expandInput(expand, input) {
			key := strings.ToLower(name)
			if owner, done := claimed[key]; done {
				ok = ok && owner == b
				continue
			}
			claimed[key] = b
			got[b] = append(got[b], name)
		}
		return ok
	}
	for _, b := range BindingButtons {
		inputs, ok := written[b]
		if !ok {
			continue
		}
		got[b] = []string{}
		for _, input := range inputs {
			if !claim(b, input) {
				errs = append(errs, fmt.Errorf("failed to read bindings, input is bound to another button; button: %v, input: %v", ButtonName(b), input))
			}
		}
	}
	for _, b := range BindingButtons {
		if _, ok := written[b]; ok {
			continue
		}
		for _, input := range def[b] {
			claim(b, input)
		}
	}
	return got, errors.Join(errs...)
}

// ButtonName は論理ボタンの名前（自動操作スクリプトや設定のファイルに書く名前。A・START など）を返す。知らないボタンなら空。
func ButtonName(b machine.Button) string {
	for name, sb := range scriptButtons {
		if sb == b {
			return name
		}
	}
	return ""
}

// bindingsFromConfig は設定から割り当てを作る。読めない部分は既定の割り当て（AppOptions.DefaultBindings）を使い、エラーをログ用に残す。
func (a *App) bindingsFromConfig(c *Config) Bindings {
	keyboard, err := resolveBindings(c.KeyBindings, a.opts.DefaultBindings.Keyboard, a.opts.InputNames.Keyboard)
	if err != nil {
		a.addErr(fmt.Errorf("failed to read key_bindings in config: %w", err))
	}
	gamepad, err := resolveBindings(c.GamepadBindings, a.opts.DefaultBindings.Gamepad, a.opts.InputNames.Gamepad)
	if err != nil {
		a.addErr(fmt.Errorf("failed to read gamepad_bindings in config: %w", err))
	}
	return Bindings{Keyboard: keyboard, Gamepad: gamepad}
}

// Bindings はいまの人の入力の割り当てを返す。割り当ては NewApp で設定のファイルから読み（起動中に設定のファイルを書き換えても変わらない）、
// 設定のページで変わる（app_bindings.go）。インフラ層は毎ティック見て、変わっていれば入力の読み方に映す。
// 返した map は App と共有しているので、呼ぶ側は書き換えない。
func (a *App) Bindings() Bindings {
	return a.bindings
}
