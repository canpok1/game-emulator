package emulator

import (
	"reflect"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// keysToInputCheck は「ボタンの割り当て」のページから「入力を確かめる...」を開くキー。
var keysToInputCheck = []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyEnter}

func TestAppInputCheckPage(t *testing.T) {
	t.Parallel()

	head := []string{"戻る", "パッドは下のボタンを 1 秒押し続けて戻る"}
	tests := []struct {
		name         string
		do           func(a *App)
		wantChecking bool
		wantTitle    string
		wantItems    []string // head のあとの項目。nil なら確かめない
	}{
		{
			name:         "when the page is opened, show nothing pressed and no gamepad",
			do:           func(a *App) { press(a, keysToInputCheck...) },
			wantChecking: true,
			wantTitle:    "入力を確かめる",
			wantItems:    []string{"ゲームに届く: なし", "キーボード: 押していません", "ゲームパッドはつながっていません"},
		},
		{
			name: "when inputs are shown, show each device and the buttons that reach the game",
			do: func(a *App) {
				press(a, keysToInputCheck...)
				a.ShowInputs(InputStatus{
					Keyboard: InputDevice{Pressed: []string{"Z", "左Shift"}, Buttons: machine.Buttons(0).With(machine.ButtonA).With(machine.ButtonSelect)},
					Gamepads: []InputDevice{
						{Name: "Pad One", Pressed: []string{"右", "十字↑"}, Buttons: machine.Buttons(0).With(machine.ButtonA).With(machine.ButtonUp)},
						{Name: "Pad Two"},
						{Name: "Odd Pad", Unusable: true, Pressed: []string{"ボタン 3"}, Buttons: machine.Buttons(0).With(machine.ButtonB)},
					},
				})
			},
			wantChecking: true,
			wantTitle:    "入力を確かめる",
			wantItems: []string{
				"ゲームに届く: UP A SELECT",
				"キーボード: Z 左Shift → A SELECT",
				"パッド 1: Pad One", "  右 十字↑ → UP A",
				"パッド 2: Pad Two", "  押していません",
				"パッド 3: Odd Pad", "  標準の配置で読めず使えません: ボタン 3",
			},
		},
		{
			name: "when an unusable gamepad has nothing pressed, still say it cannot be used",
			do: func(a *App) {
				press(a, keysToInputCheck...)
				a.ShowInputs(InputStatus{Gamepads: []InputDevice{{Name: "Odd Pad", Unusable: true}}})
			},
			wantChecking: true,
			wantTitle:    "入力を確かめる",
			wantItems:    []string{"ゲームに届く: なし", "キーボード: 押していません", "パッド 1: Odd Pad", "  標準の配置で読めず使えません: 押していません"},
		},
		{
			name: "when left and right are pressed together, neither reaches the game",
			do: func(a *App) {
				press(a, keysToInputCheck...)
				a.ShowInputs(InputStatus{
					Keyboard: InputDevice{Pressed: []string{"←", "→", "A"}, Buttons: machine.Buttons(0).With(machine.ButtonLeft).With(machine.ButtonRight).With(machine.ButtonA)},
				})
			},
			wantChecking: true,
			wantTitle:    "入力を確かめる",
			wantItems:    []string{"ゲームに届く: A", "キーボード: ← → A → LEFT RIGHT A", "ゲームパッドはつながっていません"},
		},
		{
			name: "when the menu button is pressed on the page, stop checking (without a ROM, go back to the first page)",
			do: func(a *App) {
				press(a, keysToInputCheck...)
				a.ToggleMenu()
			},
			wantTitle: "game-emulator",
		},
		{
			name: "when a pressed key is not bound, say so",
			do: func(a *App) {
				press(a, keysToInputCheck...)
				a.ShowInputs(InputStatus{Keyboard: InputDevice{Pressed: []string{"Q"}}})
			},
			wantChecking: true,
			wantTitle:    "入力を確かめる",
			wantItems:    []string{"ゲームに届く: なし", "キーボード: Q → 割り当てなし", "ゲームパッドはつながっていません"},
		},
		{
			name: "when back is pressed, leave the page",
			do: func(a *App) {
				press(a, keysToInputCheck...)
				press(a, MenuKeyBack)
			},
			wantTitle: "ボタンの割り当て",
		},
		{
			name: "when inputs are shown on another page, ignore them",
			do: func(a *App) {
				a.ShowInputs(InputStatus{Keyboard: InputDevice{Pressed: []string{"Z"}}})
				press(a, keysToInputCheck...)
			},
			wantChecking: true,
			wantTitle:    "入力を確かめる",
			wantItems:    []string{"ゲームに届く: なし", "キーボード: 押していません", "ゲームパッドはつながっていません"},
		},
		{
			name: "when the page is opened again, forget the last inputs",
			do: func(a *App) {
				press(a, keysToInputCheck...)
				a.ShowInputs(InputStatus{Keyboard: InputDevice{Pressed: []string{"Z"}}})
				press(a, MenuKeyBack)
				press(a, keysToInputCheck[2:]...)
			},
			wantChecking: true,
			wantTitle:    "入力を確かめる",
			wantItems:    []string{"ゲームに届く: なし", "キーボード: 押していません", "ゲームパッドはつながっていません"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newBindingsTestApp(newFakeStorage(nil))
			a.MenuView(40)
			press(a, keysToBindings...)
			tt.do(a)

			if got := a.CheckingInputs(); got != tt.wantChecking {
				t.Errorf("wrong checking\nwant:%v\ngot :%v", tt.wantChecking, got)
			}
			v := a.MenuView(40)
			if v.Title != tt.wantTitle {
				t.Errorf("wrong title\nwant:%q\ngot :%q", tt.wantTitle, v.Title)
			}
			if tt.wantItems != nil {
				want := append(append([]string{}, head...), tt.wantItems...)
				if !reflect.DeepEqual(v.Items, want) {
					t.Errorf("wrong items\nwant:%#v\ngot :%#v", want, v.Items)
				}
				if v.Keys[0] != "Esc" {
					t.Errorf("wrong key of back\nwant:%q\ngot :%q", "Esc", v.Keys[0])
				}
				if v.Cursor != 0 {
					t.Errorf("wrong cursor\nwant:0\ngot :%d", v.Cursor)
				}
			}
		})
	}
}
