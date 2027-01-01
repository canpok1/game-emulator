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
	keysToBindings = []MenuKey{MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter}
	// keysToKeyboardA は「ボタンの割り当て」から「キーボード...」→「A」（入力を待ち始める）
	keysToKeyboardA = []MenuKey{MenuKeyEnter, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter}
	// keysToGamepadA は「ボタンの割り当て」から「ゲームパッド...」→「A」（入力を待ち始める）
	keysToGamepadA = []MenuKey{MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter}
	// keysBackToSave は、割り当ての一覧から設定のページへ戻り、「保存する」を選ぶ（カーソルは「ボタンの割り当て...」に残っている）
	keysBackToSave = []MenuKey{MenuKeyBack, MenuKeyBack, MenuKeyDown, MenuKeyEnter}
)

// newBindingsTestApp は割り当てを試す App を作る。キーボードの既定は testDefaultBindings、ゲームパッドの既定は A だけ。
func newBindingsTestApp(st *fakeStorage) *App {
	return NewApp(NewCatalog(badROMFactory{}), st, AppOptions{
		ConfigPath: testConfigPath, ROMChooser: &fakeChooser{}, Clock: testClock(), Keys: ShortcutKeys{Back: "Esc"},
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
		wantRow     string   // 操作のあとのページの A の行（5 番目の項目）。空なら確かめない
		wantCursor  int      // 操作のあとのカーソルの位置。wantItems を確かめるときだけ見る
		wantTitle   string   // 操作のあとのページの見出し。空なら確かめない
		wantUnsaved bool
		wantConfig  string // 操作のあとの設定のファイル。空なら元のまま
	}{
		{
			name:      "when a button is chosen, wait for keys on its row and show how to finish below the list",
			do:        func(a *App) { press(a, keysToBindings...); press(a, keysToKeyboardA...) },
			wantKind:  InputKeyboard,
			want:      Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
			wantTitle: "キーボードの割り当て",
			wantItems: []string{
				"UP: ↑", "DOWN: なし", "LEFT: なし", "RIGHT: なし", "A ◀ 入力待ち: 押してください", "B: B", "X: なし", "Y: なし",
				"L: なし", "R: なし", "START: Space", "SELECT: なし",
				"取り消す（今の割り当てのまま）", "空にする（割り当てなし）",
			},
			wantCursor: 4,
			wantMsg:    captureHint,
		},
		{
			name: "when keys are pressed, list them in order once each",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				a.Capture("Z")
				a.Capture("Up")
				a.Capture("Z")
			},
			wantKind: InputKeyboard,
			want:     Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
			wantRow:  "A ◀ 入力待ち: Z/↑",
			wantMsg:  captureHint,
		},
		{
			name: "when finished, replace the button's keys and move keys bound to other buttons",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				a.Capture("Z")
				a.Capture("Up")
				a.FinishCapture()
			},
			want: Bindings{
				Keyboard: InputBindings{
					machine.ButtonUp: {}, machine.ButtonA: {"Z", "ArrowUp"}, machine.ButtonB: {"B"}, machine.ButtonStart: {"Space"},
				},
				Gamepad: InputBindings{machine.ButtonA: {"RightRight"}},
			},
			wantMsg:   "A を Z/↑ にしました（↑ を UP から移しました）",
			wantTitle: "キーボードの割り当て",
			wantItems: []string{
				"UP: なし", "DOWN: なし", "LEFT: なし", "RIGHT: なし", "A: Z/↑", "B: B", "X: なし", "Y: なし",
				"L: なし", "R: なし", "START: Space", "SELECT: なし", "既定に戻す", "戻る",
			},
			wantCursor:  4,
			wantUnsaved: true,
		},
		{
			name: "when finished without pressing anything, keep the bindings",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				a.FinishCapture()
			},
			want:      Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
			wantMsg:   "A の割り当てはそのままです",
			wantTitle: "キーボードの割り当て",
		},
		{
			name: "when canceled after pressing keys, keep the bindings",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				a.Capture("Z")
				a.CancelCapture()
			},
			want:      Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
			wantMsg:   "A の割り当てはそのままです",
			wantTitle: "キーボードの割り当て",
		},
		{
			name: "when cancel is clicked, keep the bindings",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				a.Capture("Z")
				a.Click(12)
			},
			want:      Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
			wantMsg:   "A の割り当てはそのままです",
			wantTitle: "キーボードの割り当て",
		},
		{
			name: "when the waiting row is clicked, replace the button's keys",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				a.Capture("Z")
				a.Click(4) // 待っている A の行
			},
			want: Bindings{
				Keyboard: InputBindings{
					machine.ButtonUp: {"ArrowUp"}, machine.ButtonA: {"Z"}, machine.ButtonB: {"B"}, machine.ButtonStart: {"Space"},
				},
				Gamepad: InputBindings{machine.ButtonA: {"RightRight"}},
			},
			wantMsg:     "A を Z にしました",
			wantTitle:   "キーボードの割り当て",
			wantUnsaved: true,
		},
		{
			name: "when clear is clicked, unbind all keys of the button",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				a.Capture("Z")
				a.Click(13)
			},
			want: Bindings{
				Keyboard: InputBindings{
					machine.ButtonUp: {"ArrowUp"}, machine.ButtonA: {}, machine.ButtonB: {"B"}, machine.ButtonStart: {"Space"},
				},
				Gamepad: InputBindings{machine.ButtonA: {"RightRight"}},
			},
			wantMsg:     "A の割り当てを空にしました",
			wantTitle:   "キーボードの割り当て",
			wantUnsaved: true,
		},
		{
			name: "when cleared by holding escape, unbind all keys of the button",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				a.ClearCapture()
			},
			want: Bindings{
				Keyboard: InputBindings{
					machine.ButtonUp: {"ArrowUp"}, machine.ButtonA: {}, machine.ButtonB: {"B"}, machine.ButtonStart: {"Space"},
				},
				Gamepad: InputBindings{machine.ButtonA: {"RightRight"}},
			},
			wantMsg:     "A の割り当てを空にしました",
			wantTitle:   "キーボードの割り当て",
			wantUnsaved: true,
		},
		{
			name: "when the same keys are set again, it is not unsaved",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				a.Capture("A")
				a.FinishCapture()
			},
			want:      Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
			wantMsg:   "A を A にしました",
			wantTitle: "キーボードの割り当て",
		},
		{
			name: "when the page is left while waiting, stop waiting",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToKeyboardA...)
				a.ToggleMenu()
				a.Capture("Z")
				a.FinishCapture()
			},
			want:      Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
			wantTitle: "game-emulator",
		},
		{
			name: "when not waiting, ignore captured input",
			do: func(a *App) {
				press(a, keysToBindings...)
				a.Capture("Z")
				a.FinishCapture()
				a.CancelCapture()
			},
			want:      Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
			wantTitle: "ボタンの割り当て",
		},
		{
			name: "when gamepad buttons are pressed and finished, replace the gamepad bindings",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToGamepadA...)
				a.Capture("RightBottom")
				a.Capture("LeftStickUp")
				a.FinishCapture()
			},
			want: Bindings{
				Keyboard: testDefaultBindings,
				Gamepad:  InputBindings{machine.ButtonA: {"RightBottom", "LeftStickUp"}},
			},
			wantMsg:     "A を RightBottom/LeftStickUp にしました",
			wantTitle:   "ゲームパッドの割り当て",
			wantUnsaved: true,
		},
		{
			name: "when gamepad is changed and saved, write only gamepad bindings",
			do: func(a *App) {
				press(a, keysToBindings...)
				press(a, keysToGamepadA...)
				a.Capture("RightRight")
				a.Capture("RightBottom")
				a.FinishCapture()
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
				a.Capture("A")
				a.Capture("Z")
				a.FinishCapture()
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
			if tt.wantItems != nil && !reflect.DeepEqual(itemTexts(v), tt.wantItems) {
				t.Errorf("wrong items\nwant:%#v\ngot :%#v", tt.wantItems, itemTexts(v))
			}
			if tt.wantItems != nil && v.Cursor != tt.wantCursor {
				t.Errorf("wrong cursor\nwant:%d\ngot :%d", tt.wantCursor, v.Cursor)
			}
			if tt.wantRow != "" && (len(v.Items) < 5 || itemTexts(v)[4] != tt.wantRow) {
				t.Errorf("wrong row of A\nwant:%q\ngot :%#v", tt.wantRow, itemTexts(v))
			}
			if tt.wantTitle != "" && v.Title != tt.wantTitle {
				t.Errorf("wrong title\nwant:%q\ngot :%q", tt.wantTitle, v.Title)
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
	press(a, MenuKeyDown, MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter)
	want := "{\n  \"window_scale\": 2,\n  \"show_fps\": true,\n  \"always_record_minutes\": 5,\n  \"always_record_keep\": 3,\n" +
		"  \"key_bindings\": {\n    \"A\": [\n      \"K\"\n    ]\n  }\n}\n"
	if got := string(st.files[testConfigPath]); got != want {
		t.Errorf("wrong config\nwant:%q\ngot :%q", want, got)
	}
}

func TestAppKindBindingsPage(t *testing.T) {
	t.Parallel()

	rest := []string{"B", "X", "Y", "L", "R", "START", "SELECT"}
	restValues := []string{"B", "なし", "なし", "なし", "なし", "Space", "なし", "", ""}
	tests := []struct {
		name       string
		keys       []MenuKey // キーボードの割り当てのページを開いたあとに押すキー
		wantItems  []string
		wantValues []string
	}{
		{
			name:       "when page is opened, show inputs as values",
			wantItems:  append(append([]string{"UP", "DOWN", "LEFT", "RIGHT", "A"}, rest...), "既定に戻す", "戻る"),
			wantValues: append([]string{"↑", "なし", "なし", "なし", "Z/K"}, restValues...),
		},
		{
			name:       "when waiting for input, mark button and show guide as value",
			keys:       []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter},
			wantItems:  append(append([]string{"UP", "DOWN", "LEFT", "RIGHT", "A ◀ 入力待ち"}, rest...), "取り消す（今の割り当てのまま）", "空にする（割り当てなし）"),
			wantValues: append([]string{"↑", "なし", "なし", "なし", "押してください"}, restValues...),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := newFakeStorage(map[string]string{testConfigPath: `{"key_bindings":{"A":["Z","K"]}}`})
			a := newBindingsTestApp(st)
			a.MenuView(40)
			press(a, keysToBindings...)
			press(a, MenuKeyEnter)
			press(a, tt.keys...)

			v := a.MenuView(40)
			if !reflect.DeepEqual(v.Items, tt.wantItems) {
				t.Errorf("wrong items\nwant:%#v\ngot :%#v", tt.wantItems, v.Items)
			}
			if !reflect.DeepEqual(v.Values, tt.wantValues) {
				t.Errorf("wrong values\nwant:%#v\ngot :%#v", tt.wantValues, v.Values)
			}
		})
	}
}
