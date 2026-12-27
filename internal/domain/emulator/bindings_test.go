package emulator

import (
	"reflect"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// testDefaultBindings は既定の割り当て（テスト用）。
var testDefaultBindings = InputBindings{
	machine.ButtonUp:    {"ArrowUp"},
	machine.ButtonA:     {"A"},
	machine.ButtonB:     {"B"},
	machine.ButtonStart: {"Space"},
}

// testExpandInput は入力の名前をそろえる（テスト用）。Up は ArrowUp の別名、Shift は左右の 2 つ。
func testExpandInput(name string) []string {
	switch name {
	case "Up", "ArrowUp":
		return []string{"ArrowUp"}
	case "Shift":
		return []string{"ShiftLeft", "ShiftRight"}
	case "ShiftLeft", "B", "Space", "Z":
		return []string{name}
	}
	return nil
}

func TestResolveBindings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		conf    map[string][]string
		expand  func(string) []string
		want    InputBindings
		wantErr bool
	}{
		{
			name: "when nothing is written, use defaults",
			conf: nil,
			want: testDefaultBindings,
		},
		{
			name: "when a button is written, replace only that button",
			conf: map[string][]string{"A": {"Z"}},
			want: InputBindings{
				machine.ButtonUp:    {"ArrowUp"},
				machine.ButtonA:     {"Z"},
				machine.ButtonB:     {"B"},
				machine.ButtonStart: {"Space"},
			},
		},
		{
			name: "when several inputs are written, bind all of them",
			conf: map[string][]string{"UP": {"ArrowUp", "W"}},
			want: InputBindings{
				machine.ButtonUp:    {"ArrowUp", "W"},
				machine.ButtonA:     {"A"},
				machine.ButtonB:     {"B"},
				machine.ButtonStart: {"Space"},
			},
		},
		{
			name: "when an empty list is written, bind nothing to the button",
			conf: map[string][]string{"START": {}},
			want: InputBindings{
				machine.ButtonUp:    {"ArrowUp"},
				machine.ButtonA:     {"A"},
				machine.ButtonB:     {"B"},
				machine.ButtonStart: {},
			},
		},
		{
			name: "when a default input is written to another button, move it",
			conf: map[string][]string{"A": {"b"}},
			want: InputBindings{
				machine.ButtonUp:    {"ArrowUp"},
				machine.ButtonA:     {"b"},
				machine.ButtonStart: {"Space"},
			},
		},
		{
			name: "when button names are lower case, read them",
			conf: map[string][]string{"start": {"Enter"}},
			want: InputBindings{
				machine.ButtonUp:    {"ArrowUp"},
				machine.ButtonA:     {"A"},
				machine.ButtonB:     {"B"},
				machine.ButtonStart: {"Enter"},
			},
		},
		{
			name: "when a button name is unknown, skip it and return error",
			conf: map[string][]string{"TURBO": {"Z"}, "A": {"K"}},
			want: InputBindings{
				machine.ButtonUp:    {"ArrowUp"},
				machine.ButtonA:     {"K"},
				machine.ButtonB:     {"B"},
				machine.ButtonStart: {"Space"},
			},
			wantErr: true,
		},
		{
			name: "when an input is written to two buttons, keep the first button in order and return error",
			conf: map[string][]string{"B": {"Z"}, "A": {"z", "K"}},
			want: InputBindings{
				machine.ButtonUp:    {"ArrowUp"},
				machine.ButtonA:     {"z", "K"},
				machine.ButtonB:     {},
				machine.ButtonStart: {"Space"},
			},
			wantErr: true,
		},
		{
			name: "when a button is written twice in different cases, use the first name in order and return error",
			conf: map[string][]string{"a": {"K"}, "A": {"Z"}},
			want: InputBindings{
				machine.ButtonUp:    {"ArrowUp"},
				machine.ButtonA:     {"Z"},
				machine.ButtonB:     {"B"},
				machine.ButtonStart: {"Space"},
			},
			wantErr: true,
		},
		{
			name: "when the same input is written twice for a button, bind it once without error",
			conf: map[string][]string{"A": {"Z", "z"}},
			want: InputBindings{
				machine.ButtonUp:    {"ArrowUp"},
				machine.ButtonA:     {"Z"},
				machine.ButtonB:     {"B"},
				machine.ButtonStart: {"Space"},
			},
		},
		{
			name:   "when an alias of a default input is written to another button, move the input",
			conf:   map[string][]string{"A": {"Up"}},
			expand: testExpandInput,
			want: InputBindings{
				machine.ButtonA:     {"ArrowUp"},
				machine.ButtonB:     {"B"},
				machine.ButtonStart: {"Space"},
			},
		},
		{
			name:   "when an input covering both sides overlaps another button, keep the overlap on the first button and return error",
			conf:   map[string][]string{"A": {"ShiftLeft"}, "START": {"Shift"}},
			expand: testExpandInput,
			want: InputBindings{
				machine.ButtonUp:    {"ArrowUp"},
				machine.ButtonA:     {"ShiftLeft"},
				machine.ButtonB:     {"B"},
				machine.ButtonStart: {"ShiftRight"},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := resolveBindings(tt.conf, testDefaultBindings, tt.expand)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong bindings\nwant:%#v\ngot :%#v", tt.want, got)
			}
			if (err != nil) != tt.wantErr {
				t.Errorf("wrong error\nwant error:%v\ngot :%v", tt.wantErr, err)
			}
		})
	}
}

func TestBindingsEqual(t *testing.T) {
	t.Parallel()

	base := Bindings{Keyboard: InputBindings{machine.ButtonA: {"A"}}, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}}
	tests := []struct {
		name  string
		other Bindings
		want  bool
	}{
		{
			name:  "when same bindings, return true",
			other: base.Clone(),
			want:  true,
		},
		{
			name:  "when keyboard input differs, return false",
			other: Bindings{Keyboard: InputBindings{machine.ButtonA: {"Z"}}, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
			want:  false,
		},
		{
			name:  "when gamepad has another input, return false",
			other: Bindings{Keyboard: InputBindings{machine.ButtonA: {"A"}}, Gamepad: InputBindings{machine.ButtonA: {"RightRight", "RightBottom"}}},
			want:  false,
		},
		{
			name: "when a button has empty list instead of no entry, return true",
			other: Bindings{
				Keyboard: InputBindings{machine.ButtonA: {"A"}, machine.ButtonB: {}},
				Gamepad:  InputBindings{machine.ButtonA: {"RightRight"}},
			},
			want: true,
		},
		{
			name:  "when a button is missing, return false",
			other: Bindings{Keyboard: InputBindings{machine.ButtonA: {"A"}}},
			want:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := base.Equal(tt.other); got != tt.want {
				t.Errorf("wrong result\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestBindingsClone(t *testing.T) {
	t.Parallel()

	b := Bindings{Keyboard: InputBindings{machine.ButtonA: {"A"}}}
	c := b.Clone()
	c.Keyboard[machine.ButtonA][0] = "Z"
	if got := b.Keyboard[machine.ButtonA][0]; got != "A" {
		t.Errorf("original is changed\nwant:%q\ngot :%q", "A", got)
	}
}

func TestAppBindings(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		config  string
		want    Bindings
		wantErr bool
	}{
		{
			name:   "when config has no bindings, use defaults",
			config: `{}`,
			want:   Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
		},
		{
			name:   "when config has bindings, apply them over defaults",
			config: `{"key_bindings":{"A":["Z"]},"gamepad_bindings":{"A":["RightBottom","RightRight"]}}`,
			want: Bindings{
				Keyboard: InputBindings{
					machine.ButtonUp:    {"ArrowUp"},
					machine.ButtonA:     {"Z"},
					machine.ButtonB:     {"B"},
					machine.ButtonStart: {"Space"},
				},
				Gamepad: InputBindings{machine.ButtonA: {"RightBottom", "RightRight"}},
			},
		},
		{
			name:    "when config has unknown button, use the rest and return error",
			config:  `{"gamepad_bindings":{"TURBO":["RightTop"]}}`,
			want:    Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := newFakeStorage(map[string]string{testConfigPath: tt.config})
			var shown Bindings
			a := NewApp(NewCatalog(badROMFactory{}), st, AppOptions{
				ConfigPath: testConfigPath, ROMChooser: &fakeChooser{}, Clock: testClock(),
				DefaultBindings: Bindings{Keyboard: testDefaultBindings, Gamepad: InputBindings{machine.ButtonA: {"RightRight"}}},
				Controls: func(b Bindings) []string {
					shown = b
					return []string{"■ キーボード"}
				},
			})
			if got := a.Bindings(); !got.Equal(tt.want) {
				t.Errorf("wrong bindings\nwant:%#v\ngot :%#v", tt.want, got)
			}
			if err := a.TakeError(); (err != nil) != tt.wantErr {
				t.Errorf("wrong error\nwant error:%v\ngot :%v", tt.wantErr, err)
			}
			// 操作方法のページには、いまの割り当てから作った行を出す
			a.controlsPage().build(&menuPage{})
			if !shown.Equal(tt.want) {
				t.Errorf("wrong bindings for controls\nwant:%#v\ngot :%#v", tt.want, shown)
			}
		})
	}
}
