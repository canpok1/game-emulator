package emulator

import (
	"reflect"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// keysToInputCheck は「ボタンの割り当て」から「入力を確かめる...」
var keysToInputCheck = []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyEnter}

func TestAppInputCheckPage(t *testing.T) {
	t.Parallel()

	head := []string{"戻る", "Esc か、パッドの下のボタンを長押しで戻ります"}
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
			wantItems:    []string{"キーボード: 押していません", "ゲームパッドはつながっていません", "ゲームに届く: なし"},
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
						{Name: "Odd Pad", Ignored: true, Pressed: []string{"ボタン 3"}, Buttons: machine.Buttons(0).With(machine.ButtonB)},
					},
				})
			},
			wantChecking: true,
			wantTitle:    "入力を確かめる",
			wantItems: []string{
				"キーボード: Z 左Shift → A SELECT",
				"パッド 1: Pad One", "  右 十字↑ → UP A",
				"パッド 2: Pad Two", "  押していません",
				"パッド 3: Odd Pad", "  標準の配置で読めないので使いません", "  押している: ボタン 3",
				"ゲームに届く: UP A SELECT",
			},
		},
		{
			name: "when a pressed key is not bound, say so",
			do: func(a *App) {
				press(a, keysToInputCheck...)
				a.ShowInputs(InputStatus{Keyboard: InputDevice{Pressed: []string{"Q"}}})
			},
			wantChecking: true,
			wantTitle:    "入力を確かめる",
			wantItems:    []string{"キーボード: Q → 割り当てなし", "ゲームパッドはつながっていません", "ゲームに届く: なし"},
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
			wantItems:    []string{"キーボード: 押していません", "ゲームパッドはつながっていません", "ゲームに届く: なし"},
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
			wantItems:    []string{"キーボード: 押していません", "ゲームパッドはつながっていません", "ゲームに届く: なし"},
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
				if v.Cursor != 0 {
					t.Errorf("wrong cursor\nwant:0\ngot :%d", v.Cursor)
				}
			}
		})
	}
}
