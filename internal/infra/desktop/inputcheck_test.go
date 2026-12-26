package desktop

import (
	"reflect"
	"slices"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestKeyboardDevice(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		keys []ebiten.Key
		want emulator.InputDevice
	}{
		{
			name: "when nothing is pressed, return no input",
			want: emulator.InputDevice{},
		},
		{
			name: "when bound and unbound keys are pressed, label all and return the bound buttons",
			keys: []ebiten.Key{ebiten.KeyArrowUp, ebiten.KeyQ, ebiten.KeyA},
			want: emulator.InputDevice{Pressed: []string{"↑", "Q", "A"}, Buttons: machine.Buttons(0).With(machine.ButtonUp).With(machine.ButtonA)},
		},
		{
			name: "when escape is pressed, show it as an unbound key",
			keys: []ebiten.Key{ebiten.KeyEscape},
			want: emulator.InputDevice{Pressed: []string{"Esc"}},
		},
		{
			name: "when left shift is pressed, show it once and return the button bound to shift",
			keys: []ebiten.Key{ebiten.KeyShift, ebiten.KeyShiftLeft},
			want: emulator.InputDevice{Pressed: []string{"左Shift"}, Buttons: machine.Buttons(0).With(machine.ButtonSelect)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := keyboardDevice(tt.keys, defaultKeyBindings); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong device\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestStandardGamepadDevice(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		pressed []ebiten.StandardGamepadButton
		stickX  float64
		stickY  float64
		want    emulator.InputDevice
	}{
		{
			name: "when nothing is pressed, return only the name",
			want: emulator.InputDevice{Name: "pad"},
		},
		{
			name:    "when buttons are pressed, label them by position and return the bound buttons",
			pressed: []ebiten.StandardGamepadButton{ebiten.StandardGamepadButtonRightRight, ebiten.StandardGamepadButtonFrontBottomLeft},
			want:    emulator.InputDevice{Name: "pad", Pressed: []string{"右", "LT"}, Buttons: machine.Buttons(0).With(machine.ButtonA)},
		},
		{
			name:   "when left stick is tilted down left, show its direction and return the d-pad button",
			stickX: -1,
			stickY: 1,
			want:   emulator.InputDevice{Name: "pad", Pressed: []string{"左スティック↓", "左スティック←"}, Buttons: machine.Buttons(0).With(machine.ButtonDown).With(machine.ButtonLeft)},
		},
		{
			name:   "when left stick is tilted up right, show its direction and return the d-pad button",
			stickX: 1,
			stickY: -1,
			want:   emulator.InputDevice{Name: "pad", Pressed: []string{"左スティック↑", "左スティック→"}, Buttons: machine.Buttons(0).With(machine.ButtonUp).With(machine.ButtonRight)},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pressed := func(b ebiten.StandardGamepadButton) bool { return slices.Contains(tt.pressed, b) }
			axis := func(a ebiten.StandardGamepadAxis) float64 {
				switch a {
				case ebiten.StandardGamepadAxisLeftStickHorizontal:
					return tt.stickX
				case ebiten.StandardGamepadAxisLeftStickVertical:
					return tt.stickY
				default:
					return 0
				}
			}
			if got := standardGamepadDevice("pad", defaultGamepadBindings, pressed, axis); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong device\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestRawGamepadDevice(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		pressed []ebiten.GamepadButton
		want    emulator.InputDevice
	}{
		{
			name: "when nothing is pressed, return the name as ignored",
			want: emulator.InputDevice{Name: "odd", Unusable: true},
		},
		{
			name:    "when buttons are pressed, label them by number",
			pressed: []ebiten.GamepadButton{0, 3},
			want:    emulator.InputDevice{Name: "odd", Unusable: true, Pressed: []string{"ボタン 0", "ボタン 3"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pressed := func(b ebiten.GamepadButton) bool { return slices.Contains(tt.pressed, b) }
			if got := rawGamepadDevice("odd", 4, pressed); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong device\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}
