package emulator

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 人の入力（キーボード・ゲームパッド）を論理ボタンに割り当てる設定（設定のファイルの key_bindings・gamepad_bindings）。
// 入力は名前で持つ。名前はインフラ層が決め（キーボードは Ebitengine のキー名など）、大文字小文字は区別しない。
// 1 つの論理ボタンにはいくつでも入力を割り当てられ、どれを押してもその論理ボタンを押したことになる。
// 1 つの入力は 1 つの論理ボタンにだけ割り当てる。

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

func (ib InputBindings) equal(o InputBindings) bool {
	return maps.EqualFunc(ib, o, slices.Equal)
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

// BindingButtons は割り当てを決める論理ボタン。設定のファイルを読むときは、この順に入力を割り当てる。
var BindingButtons = []machine.Button{
	machine.ButtonUp, machine.ButtonDown, machine.ButtonLeft, machine.ButtonRight,
	machine.ButtonA, machine.ButtonB, machine.ButtonX, machine.ButtonY, machine.ButtonL, machine.ButtonR,
	machine.ButtonStart, machine.ButtonSelect,
}

// resolveBindings は設定のファイルの割り当て conf（論理ボタンの名前ごとの入力の名前）を、既定の割り当て def に重ねる。
// conf に書いた論理ボタンは書いた入力だけにし（空のリストなら割り当てない）、書いていない論理ボタンは既定のままにする。
// ただし既定の入力のうち、conf で別の論理ボタンに割り当てた入力は外す（1 つの入力は 1 つの論理ボタンにだけ割り当てる）。
// 読めない論理ボタンの名前と、conf で 2 つ目の論理ボタンに書いた入力は飛ばし、ほかを使ったうえでエラーを返す。
func resolveBindings(conf map[string][]string, def InputBindings) (InputBindings, error) {
	var errs []error
	written := map[machine.Button][]string{}
	// 同じ論理ボタンを大文字小文字違いで 2 回書いたときに、どちらを使うかが変わらないように、名前の順に見る
	names := slices.Collect(maps.Keys(conf))
	sort.Strings(names)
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
	claimed := map[string]bool{} // 割り当てた入力の名前（小文字にしたもの）
	claim := func(b machine.Button, input string) bool {
		key := strings.ToLower(input)
		if claimed[key] {
			return false
		}
		claimed[key] = true
		got[b] = append(got[b], input)
		return true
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
	keyboard, err := resolveBindings(c.KeyBindings, a.opts.DefaultBindings.Keyboard)
	if err != nil {
		a.addErr(fmt.Errorf("failed to read key_bindings in config: %w", err))
	}
	gamepad, err := resolveBindings(c.GamepadBindings, a.opts.DefaultBindings.Gamepad)
	if err != nil {
		a.addErr(fmt.Errorf("failed to read gamepad_bindings in config: %w", err))
	}
	return Bindings{Keyboard: keyboard, Gamepad: gamepad}
}

// Bindings はいまの人の入力の割り当てを返す。インフラ層は毎ティック見て、変わっていれば入力の読み方に映す。返した値は書き換えない。
func (a *App) Bindings() Bindings {
	return a.bindings
}
