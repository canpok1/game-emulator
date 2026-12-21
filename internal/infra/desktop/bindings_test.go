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
			in:      emulator.InputBindings{machine.ButtonStart: {"Escape", "F9", "F11", "Enter"}},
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

func TestControls(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		bindings  emulator.Bindings
		wantLines map[int]string // 行の位置と、その行の文
	}{
		{
			name:     "when default bindings, show keys and gamepad buttons",
			bindings: DefaultBindings(),
			wantLines: map[int]string{
				1:  "十字: ↑ ↓ ← →",
				2:  "A: A  B: B  X: X  Y: Y  L: L  R: R",
				3:  "START: Space  SELECT: Shift",
				8:  "十字: 十字↑ 十字↓ 十字← 十字→",
				9:  "A: 右  B: 下  X: 上  Y: 左  L: LB  R: RB",
				10: "START: スタート  SELECT: セレクト",
			},
		},
		{
			name: "when several inputs or none are bound, join them or show none",
			bindings: emulator.Bindings{
				Keyboard: emulator.InputBindings{machine.ButtonA: {"Z", "K"}},
			},
			wantLines: map[int]string{
				2:  "A: Z/K  B: なし  X: なし  Y: なし  L: なし  R: なし",
				10: "START: なし  SELECT: なし",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := Controls(tt.bindings)
			for i, want := range tt.wantLines {
				if i >= len(got) || got[i] != want {
					t.Errorf("wrong line %d\nwant:%q\ngot :%q", i, want, got)
				}
			}
		})
	}
}
