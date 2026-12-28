package desktop

import (
	"reflect"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestDefaultBindings(t *testing.T) {
	t.Parallel()

	// 既定の割り当てを名前にして読み直すと、元の表に戻る
	b := DefaultBindings()
	keys, err := keyBindingsFrom(b.Keyboard)
	if err != nil {
		t.Fatalf("failed to read default key bindings: %v", err)
	}
	if !reflect.DeepEqual(keys, defaultKeyBindings) {
		t.Errorf("wrong key bindings\nwant:%#v\ngot :%#v", defaultKeyBindings, keys)
	}
	pads, err := gamepadBindingsFrom(b.Gamepad)
	if err != nil {
		t.Fatalf("failed to read default gamepad bindings: %v", err)
	}
	if !reflect.DeepEqual(pads, defaultGamepadBindings) {
		t.Errorf("wrong gamepad bindings\nwant:%#v\ngot :%#v", defaultGamepadBindings, pads)
	}
}

func TestKeyBindingsFrom(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      emulator.InputBindings
		want    []keyBinding
		wantErr bool
	}{
		{
			name: "when several keys are bound to a button, return all of them",
			in:   emulator.InputBindings{machine.ButtonUp: {"ArrowUp", "W"}},
			want: []keyBinding{{button: machine.ButtonUp, key: ebiten.KeyArrowUp}, {button: machine.ButtonUp, key: ebiten.KeyW}},
		},
		{
			name: "when key name is lower case, read it",
			in:   emulator.InputBindings{machine.ButtonA: {"z"}},
			want: []keyBinding{{button: machine.ButtonA, key: ebiten.KeyZ}},
		},
		{
			name:    "when key name is unknown, skip it and return error",
			in:      emulator.InputBindings{machine.ButtonA: {"NoSuchKey", "Z"}},
			want:    []keyBinding{{button: machine.ButtonA, key: ebiten.KeyZ}},
			wantErr: true,
		},
		{
			name:    "when key is used by emulator, skip it and return error",
			in:      emulator.InputBindings{machine.ButtonStart: {"Escape", "F8", "F9", "F11", "Enter"}},
			want:    []keyBinding{{button: machine.ButtonStart, key: ebiten.KeyEnter}},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := keyBindingsFrom(tt.in)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong bindings\nwant:%#v\ngot :%#v", tt.want, got)
			}
			if (err != nil) != tt.wantErr {
				t.Errorf("wrong error\nwant error:%v\ngot :%v", tt.wantErr, err)
			}
		})
	}
}

func TestGamepadBindingsFrom(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		in      emulator.InputBindings
		want    []gamepadBinding
		wantErr bool
	}{
		{
			name: "when several buttons are bound to a button, return all of them",
			in:   emulator.InputBindings{machine.ButtonA: {"RightRight", "FrontBottomRight"}},
			want: []gamepadBinding{
				{button: machine.ButtonA, gamepad: ebiten.StandardGamepadButtonRightRight},
				{button: machine.ButtonA, gamepad: ebiten.StandardGamepadButtonFrontBottomRight},
			},
		},
		{
			name: "when stick directions are bound, read them",
			in:   emulator.InputBindings{machine.ButtonA: {"RightStickRight"}, machine.ButtonB: {"leftstickdown"}},
			want: []gamepadBinding{
				{button: machine.ButtonA, gamepad: gamepadRightStickRight},
				{button: machine.ButtonB, gamepad: gamepadLeftStickDown},
			},
		},
		{
			name: "when button name is lower case, read it",
			in:   emulator.InputBindings{machine.ButtonB: {"rightleft"}},
			want: []gamepadBinding{{button: machine.ButtonB, gamepad: ebiten.StandardGamepadButtonRightLeft}},
		},
		{
			name:    "when button name is unknown, skip it and return error",
			in:      emulator.InputBindings{machine.ButtonB: {"Turbo"}},
			want:    nil,
			wantErr: true,
		},
		{
			name:    "when home button is bound, skip it and return error",
			in:      emulator.InputBindings{machine.ButtonSelect: {"CenterCenter", "CenterLeft"}},
			want:    []gamepadBinding{{button: machine.ButtonSelect, gamepad: ebiten.StandardGamepadButtonCenterLeft}},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := gamepadBindingsFrom(tt.in)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong bindings\nwant:%#v\ngot :%#v", tt.want, got)
			}
			if (err != nil) != tt.wantErr {
				t.Errorf("wrong error\nwant error:%v\ngot :%v", tt.wantErr, err)
			}
		})
	}
}

func TestInputBindingsUpdate(t *testing.T) {
	t.Parallel()

	var ib inputBindings
	first := emulator.Bindings{Keyboard: emulator.InputBindings{machine.ButtonA: {"Z"}}}
	if err := ib.update(first); err != nil {
		t.Fatalf("failed to update: %v", err)
	}
	want := []keyBinding{{button: machine.ButtonA, key: ebiten.KeyZ}}
	if !reflect.DeepEqual(ib.keys, want) {
		t.Errorf("wrong keys after first update\nwant:%#v\ngot :%#v", want, ib.keys)
	}

	// 割り当てが変わったら映し直す。読めない名前はエラーを返し、ほかを映す
	second := emulator.Bindings{Keyboard: emulator.InputBindings{machine.ButtonA: {"K", "NoSuchKey"}}}
	if err := ib.update(second); err == nil {
		t.Errorf("no error for unknown key")
	}
	want = []keyBinding{{button: machine.ButtonA, key: ebiten.KeyK}}
	if !reflect.DeepEqual(ib.keys, want) {
		t.Errorf("wrong keys after second update\nwant:%#v\ngot :%#v", want, ib.keys)
	}

	// 変わっていなければ映し直さず、同じエラーを何度も返さない
	if err := ib.update(second.Clone()); err != nil {
		t.Errorf("error for unchanged bindings: %v", err)
	}
}

func TestExpandKeyName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want []string
	}{
		{name: "when name is formal, return it", in: "ArrowUp", want: []string{"ArrowUp"}},
		{name: "when name is alias or lower case, return formal name", in: "up", want: []string{"ArrowUp"}},
		{name: "when name is digit alias, return formal name", in: "0", want: []string{"Digit0"}},
		{name: "when key covers both sides, return left and right keys", in: "Shift", want: []string{"ShiftLeft", "ShiftRight"}},
		{name: "when name is unknown, return nil", in: "NoSuchKey", want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := expandKeyName(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong names\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestExpandGamepadButtonName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want []string
	}{
		{name: "when name is lower case, return formal name", in: "rightright", want: []string{"RightRight"}},
		{name: "when name is unknown, return nil", in: "Turbo", want: nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := expandGamepadButtonName(tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong names\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestControls(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		bindings emulator.Bindings
		want     []string
	}{
		{
			name:     "when default bindings, show keys and gamepad buttons",
			bindings: DefaultBindings(),
			want: []string{
				"■ キーボード",
				"十字の上下: ↑ ↓", "十字の左右: ← →",
				"A: A  B: B  X: X  Y: Y  L: L  R: R",
				"START: Space  SELECT: Shift",
				"メニュー: Esc（決定 Enter・戻る Esc）",
				"フルスクリーン: F11（macOS は fn+F11）",
				"録画: F9（もう一度押すと止めて保存。macOS は fn+F9）",
				"速さ: F8（等速 → 2 倍 → 4 倍 → 8 倍 → 20 倍。macOS は fn+F8）",
				"■ ゲームパッド",
				"十字の上下: 十字↑/左スティック↑ 十字↓/左スティック↓", "十字の左右: 十字←/左スティック← 十字→/左スティック→",
				"A: 右  B: 下  X: 上  Y: 左  L: LB  R: RB",
				"START: スタート  SELECT: セレクト",
				"メニュー: ホーム・SELECT+START",
				"メニューの中: 十字ボタン・左スティック・決定 右・戻る 下",
				"■ マウス（メニュー）",
				"左クリック: 決定　右クリック: 戻る",
			},
		},
		{
			name: "when several inputs or none are bound, join them or show none",
			bindings: emulator.Bindings{
				Keyboard: emulator.InputBindings{machine.ButtonA: {"Z", "K"}, machine.ButtonSelect: {"ShiftLeft", "ShiftRight"}},
				Gamepad:  emulator.InputBindings{machine.ButtonStart: {"CenterRight", "FrontBottomRight"}},
			},
			want: []string{
				"■ キーボード",
				"十字の上下: なし なし", "十字の左右: なし なし",
				"A: Z/K  B: なし  X: なし  Y: なし  L: なし  R: なし",
				"START: なし  SELECT: 左Shift/右Shift",
				"メニュー: Esc（決定 Enter・戻る Esc）",
				"フルスクリーン: F11（macOS は fn+F11）",
				"録画: F9（もう一度押すと止めて保存。macOS は fn+F9）",
				"速さ: F8（等速 → 2 倍 → 4 倍 → 8 倍 → 20 倍。macOS は fn+F8）",
				"■ ゲームパッド",
				"十字の上下: なし なし", "十字の左右: なし なし",
				"A: なし  B: なし  X: なし  Y: なし  L: なし  R: なし",
				"START: スタート/RT  SELECT: なし",
				"メニュー: ホーム・SELECT+START",
				"メニューの中: 十字ボタン・左スティック・決定 右・戻る 下",
				"■ マウス（メニュー）",
				"左クリック: 決定　右クリック: 戻る",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := Controls(tt.bindings); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong lines\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestCapturedKeyName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		keys []ebiten.Key
		want string
	}{
		{name: "when no key is pressed, return empty", keys: nil, want: ""},
		{name: "when a key is pressed, return its name", keys: []ebiten.Key{ebiten.KeyZ}, want: "Z"},
		{name: "when shift is pressed, return the side key", keys: []ebiten.Key{ebiten.KeyShift, ebiten.KeyShiftLeft}, want: "ShiftLeft"},
		{name: "when only keys used by emulator are pressed, return empty", keys: []ebiten.Key{ebiten.KeyF8, ebiten.KeyF9, ebiten.KeyF11}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := capturedKeyName(tt.keys); got != tt.want {
				t.Errorf("wrong name\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}

func TestInputCaptureOneDirectionPerStick(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		names []string // 続けて拾った入力の名前
		want  []string // それぞれを通したあとの名前
	}{
		{
			name:  "when a stick is tilted diagonally, keep only the first direction",
			names: []string{"LeftStickUp", "LeftStickRight"},
			want:  []string{"LeftStickUp", ""},
		},
		{
			name:  "when both sticks are tilted, keep one direction of each",
			names: []string{"LeftStickUp", "RightStickLeft", "RightStickDown"},
			want:  []string{"LeftStickUp", "RightStickLeft", ""},
		},
		{
			name:  "when buttons are pressed, keep all of them",
			names: []string{"RightRight", "LeftTop", "RightRight"},
			want:  []string{"RightRight", "LeftTop", "RightRight"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := inputCapture{sticks: map[string]bool{}}
			var got []string
			for _, n := range tt.names {
				got = append(got, c.oneDirectionPerStick(n))
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong names\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}
