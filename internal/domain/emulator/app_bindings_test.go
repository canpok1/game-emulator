package emulator

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 割り当てのページへ動かすキー（ROM を選ぶ画面から。常時録画の項目は出さない）。
var (
	// keysToBindings は「設定...」→「ボタンの割り当て...」
	keysToBindings = []MenuKey{MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter}
	// keysToKeyboardA は「ボタンの割り当て」から「キーボード...」→「A」
	keysToKeyboardA = []MenuKey{MenuKeyEnter, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter}
	// keysToGamepadA は「ボタンの割り当て」から「ゲームパッド...」→「A」
	keysToGamepadA = []MenuKey{MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter}
	// keysBackToSave は、ボタンのページから設定のページへ戻り、「保存する」を選ぶ（カーソルは「ボタンの割り当て...」に残っている）
	keysBackToSave = []MenuKey{MenuKeyBack, MenuKeyBack, MenuKeyBack, MenuKeyDown, MenuKeyEnter}
)

// newBindingsTestApp は割り当てを試す App を作る。キーボードの既定は testDefaultBindings、ゲームパッドの既定は A だけ。
func newBindingsTestApp(st *fakeStorage) *App {
	return NewApp(NewCatalog(badROMFactory{}), st, AppOptions{
		ConfigPath: testConfigPath, Clock: testClock(), Keys: ShortcutKeys{Back: "Esc"},
		DefaultBindings: Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
		InputNames: InputNames{
			Keyboard:      testExpandInput,
			KeyboardLabel: func(n string) string { return strings.ReplaceAll(n, "ArrowUp", "↑") },
		},
	})
}

func TestAppBindingsPage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		config      string
		do          func(a *App)
		wantKind    InputKind // 操作のあとで、入力を待っている種類。0 なら待っていない
		want        Bindings
		wantMsg     string
		wantItems   []string // 操作のあとのページの項目。nil なら確かめない
		wantUnsaved bool
		wantConfig  string // 操作のあとの設定のファイル。空なら元のまま
	}{
		{
			name: "when add is chosen, wait for a key",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				press(a, MenuKeyEnter)
			},
			wantKind: InputKeyboard,
			want:     Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
			wantMsg:  "割り当てるキーを押してください（Esc で取り消し）",
		},
		{
			name: "when a key is captured, add it to the button",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				press(a, MenuKeyEnter)
				a.Capture("Z")
			},
			want: Bindings{
				Keyboard: InputBindings{
					machine.ButtonUp: {"ArrowUp"}, machine.ButtonA: {"A", "Z"}, machine.ButtonB: {"B"}, machine.ButtonStart: {"Space"},
				},
				Gamepad: InputBindings{machine.ButtonA: {"RightRight"}},
			},
			wantMsg:     "Z を A に割り当てました",
			wantItems:   []string{"足す...", "外す: A", "外す: Z", "全部外す", "戻る"},
			wantUnsaved: true,
		},
		{
			name: "when an alias of a key bound to another button is captured, move it",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				press(a, MenuKeyEnter)
				a.Capture("Up")
			},
			want: Bindings{
				Keyboard: InputBindings{
					machine.ButtonUp: {}, machine.ButtonA: {"A", "ArrowUp"}, machine.ButtonB: {"B"}, machine.ButtonStart: {"Space"},
				},
				Gamepad: InputBindings{machine.ButtonA: {"RightRight"}},
			},
			wantMsg:     "↑ を UP から A に移しました",
			wantUnsaved: true,
		},
		{
			name: "when capture is canceled, keep bindings",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				press(a, MenuKeyEnter)
				a.CancelCapture()
			},
			want:    Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
			wantMsg: "割り当てを取り消しました",
		},
		{
			name: "when the page is left while waiting, stop waiting",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				press(a, MenuKeyEnter, MenuKeyBack)
				a.Capture("Z")
			},
			want:    Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
			wantMsg: "",
		},
		{
			name: "when not waiting, ignore captured input",
			do: func(a *App) {
				press(a, keysToBindings...)
				a.Capture("Z")
				a.CancelCapture()
			},
			want: Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
		},
		{
			name: "when remove all is chosen, unbind all inputs of the button",
			// 「足す...」「外す: Z」「外す: K」「全部外す」の順
			config: `{"key_bindings":{"A":["Z","K"]}}`,
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				press(a, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter)
			},
			want: Bindings{
				Keyboard: InputBindings{
					machine.ButtonUp: {"ArrowUp"}, machine.ButtonB: {"B"}, machine.ButtonStart: {"Space"},
				},
				Gamepad: InputBindings{machine.ButtonA: {"RightRight"}},
			},
			wantItems:   []string{"足す...", "戻る"},
			wantUnsaved: true,
		},
		{
			name: "when an input is removed and added back, it is not unsaved",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				press(a, MenuKeyDown, MenuKeyEnter, MenuKeyUp, MenuKeyEnter)
				a.Capture("A")
			},
			want:    Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
			wantMsg: "A を A に割り当てました",
		},
		{
			name: "when waiting for a gamepad button, tell how to cancel",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToGamepadA...)
				press(a, MenuKeyEnter)
			},
			wantKind: InputGamepad,
			want:     Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
			wantMsg:  "割り当てるゲームパッドのボタンを押してください（Esc か 5 秒で取り消し）",
		},
		{
			name: "when gamepad is changed and saved, write only gamepad bindings",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToGamepadA...)
				press(a, MenuKeyEnter)
				a.Capture("RightBottom")
				press(a, keysBackToSave...)
			},
			want: Bindings{
				Keyboard: testDefaultBindings,
				Gamepad:  InputBindings{machine.ButtonA: {"RightRight", "RightBottom"}},
			},
			wantMsg: "設定を保存しました",
			wantConfig: "{\n  \"window_scale\": 2,\n  \"always_record_minutes\": 5,\n  \"always_record_keep\": 3,\n  \"gamepad_bindings\": {\n" +
				"    \"A\": [\n      \"RightRight\",\n      \"RightBottom\"\n    ],\n    \"B\": [],\n    \"DOWN\": [],\n    \"L\": [],\n" +
				"    \"LEFT\": [],\n    \"R\": [],\n    \"RIGHT\": [],\n    \"SELECT\": [],\n    \"START\": [],\n    \"UP\": [],\n" +
				"    \"X\": [],\n    \"Y\": []\n  }\n}\n",
		},
		{
			name: "when a gamepad button is captured, add it to the gamepad bindings",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToGamepadA...)
				press(a, MenuKeyEnter)
				a.Capture("RightBottom")
			},
			want: Bindings{
				Keyboard: testDefaultBindings,
				Gamepad:  InputBindings{machine.ButtonA: {"RightRight", "RightBottom"}},
			},
			wantMsg:     "RightBottom を A に割り当てました",
			wantUnsaved: true,
		},
		{
			name: "when remove is chosen, unbind the input",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				press(a, MenuKeyDown, MenuKeyEnter)
			},
			want: Bindings{
				Keyboard: InputBindings{
					machine.ButtonUp: {"ArrowUp"}, machine.ButtonA: {}, machine.ButtonB: {"B"}, machine.ButtonStart: {"Space"},
				},
				Gamepad: InputBindings{machine.ButtonA: {"RightRight"}},
			},
			wantItems:   []string{"足す...", "戻る"},
			wantUnsaved: true,
		},
		{
			name: "when reset is chosen, go back to defaults",
			// 設定のファイルで A を Z にしてから、キーボードの割り当てを既定に戻す（一覧の 12 個のボタンの次が「既定に戻す」）
			config: `{"key_bindings":{"A":["Z"]}}`,
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, MenuKeyEnter)
				press(a, slices.Repeat([]MenuKey{MenuKeyDown}, 12)...)
				press(a, MenuKeyEnter)
			},
			want:        Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
			wantMsg:     "キーボードの割り当てを既定に戻しました",
			wantUnsaved: true,
		},
		{
			name: "when changed and saved, write all buttons of the changed kind",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				press(a, MenuKeyEnter)
				a.Capture("Z")
				press(a, keysBackToSave...)
			},
			want: Bindings{
				Keyboard: InputBindings{
					machine.ButtonUp: {"ArrowUp"}, machine.ButtonA: {"A", "Z"}, machine.ButtonB: {"B"}, machine.ButtonStart: {"Space"},
				},
				Gamepad: InputBindings{machine.ButtonA: {"RightRight"}},
			},
			wantMsg: "設定を保存しました",
			wantConfig: "{\n  \"window_scale\": 2,\n  \"always_record_minutes\": 5,\n  \"always_record_keep\": 3,\n  \"key_bindings\": {\n    \"A\": [\n      \"A\",\n      \"Z\"\n    ],\n" +
				"    \"B\": [\n      \"B\"\n    ],\n    \"DOWN\": [],\n    \"L\": [],\n    \"LEFT\": [],\n    \"R\": [],\n    \"RIGHT\": [],\n" +
				"    \"SELECT\": [],\n    \"START\": [\n      \"Space\"\n    ],\n    \"UP\": [\n      \"ArrowUp\"\n    ],\n    \"X\": [],\n    \"Y\": []\n  }\n}\n",
		},
		{
			name:   "when reset to defaults and saved, remove bindings from config",
			config: `{"key_bindings":{"A":["Z"]}}`,
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, MenuKeyEnter)
				press(a, slices.Repeat([]MenuKey{MenuKeyDown}, 12)...)
				press(a, MenuKeyEnter)
				press(a, MenuKeyBack, MenuKeyBack, MenuKeyDown, MenuKeyEnter)
			},
			want:       Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
			wantMsg:    "設定を保存しました",
			wantConfig: "{\n  \"window_scale\": 2,\n  \"always_record_minutes\": 5,\n  \"always_record_keep\": 3\n}\n",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := map[string]string{}
			if tt.config != "" {
				files[testConfigPath] = tt.config
			}
			st := newFakeStorage(files)
			a := newBindingsTestApp(st)
			a.MenuView(40)
			tt.do(a)

			kind, ok := a.Capturing()
			if !ok {
				kind = 0
			}
			if kind != tt.wantKind {
				t.Errorf("wrong capturing kind\nwant:%v\ngot :%v", tt.wantKind, kind)
			}
			if got := a.Bindings(); !got.Equal(tt.want) {
				t.Errorf("wrong bindings\nwant:%#v\ngot :%#v", tt.want, got)
			}
			v := a.MenuView(40)
			if v.Message != tt.wantMsg {
				t.Errorf("wrong message\nwant:%q\ngot :%q", tt.wantMsg, v.Message)
			}
			if tt.wantItems != nil && !reflect.DeepEqual(v.Items, tt.wantItems) {
				t.Errorf("wrong items\nwant:%#v\ngot :%#v", tt.wantItems, v.Items)
			}
			if got := a.SettingsUnsaved(); got != tt.wantUnsaved {
				t.Errorf("wrong unsaved\nwant:%v\ngot :%v", tt.wantUnsaved, got)
			}
			got := string(st.files[testConfigPath])
			want := tt.wantConfig
			if want == "" {
				want = tt.config
			}
			if got != want {
				t.Errorf("wrong config\nwant:%q\ngot :%q", want, got)
			}
			if err := a.TakeError(); err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		})
	}
}

func TestAppSaveSettingsKeepsUnchangedBindings(t *testing.T) {
	t.Parallel()

	st := newFakeStorage(map[string]string{testConfigPath: `{"key_bindings":{"A":["Z"]}}`})
	a := newBindingsTestApp(st)
	a.MenuView(40)
	// 起動中に設定のファイルの割り当てを手で書き換えてから、FPS の表示だけを変えて保存する
	st.files[testConfigPath] = []byte(`{"key_bindings":{"A":["K"]}}`)
	press(a, keysToSettings...)
	press(a, MenuKeyDown, MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyDown, MenuKeyEnter)
	want := "{\n  \"window_scale\": 2,\n  \"show_fps\": true,\n  \"always_record_minutes\": 5,\n  \"always_record_keep\": 3,\n" +
		"  \"key_bindings\": {\n    \"A\": [\n      \"K\"\n    ]\n  }\n}\n"
	if got := string(st.files[testConfigPath]); got != want {
		t.Errorf("wrong config\nwant:%q\ngot :%q", want, got)
	}
}

func TestAppKindBindingsPage(t *testing.T) {
	t.Parallel()

	st := newFakeStorage(map[string]string{testConfigPath: `{"key_bindings":{"A":["Z","K"]}}`})
	a := newBindingsTestApp(st)
	a.MenuView(40)
	press(a, keysToBindings...)
	press(a, MenuKeyEnter)
	want := []string{
		"UP: ↑", "DOWN: なし", "LEFT: なし", "RIGHT: なし", "A: Z/K", "B: B", "X: なし", "Y: なし", "L: なし", "R: なし",
		"START: Space", "SELECT: なし", "既定に戻す", "戻る",
	}
	if got := a.MenuView(40).Items; !reflect.DeepEqual(got, want) {
		t.Errorf("wrong items\nwant:%#v\ngot :%#v", want, got)
	}
}
