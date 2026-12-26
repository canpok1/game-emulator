package desktop

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestGamepadButtons(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		pressed []ebiten.StandardGamepadButton
		stickX  float64
		stickY  float64
		want    machine.Buttons
	}{
		{
			name: "when nothing is pressed, return no button",
			want: 0,
		},
		{
			name:    "when right face buttons are pressed, return A, B, X and Y by position",
			pressed: []ebiten.StandardGamepadButton{ebiten.StandardGamepadButtonRightRight, ebiten.StandardGamepadButtonRightBottom, ebiten.StandardGamepadButtonRightTop, ebiten.StandardGamepadButtonRightLeft},
			want:    machine.Buttons(0).With(machine.ButtonA).With(machine.ButtonB).With(machine.ButtonX).With(machine.ButtonY),
		},
		{
			name:    "when d-pad, shoulders, start and select are pressed, return them",
			pressed: []ebiten.StandardGamepadButton{ebiten.StandardGamepadButtonLeftTop, ebiten.StandardGamepadButtonLeftRight, ebiten.StandardGamepadButtonFrontTopLeft, ebiten.StandardGamepadButtonFrontTopRight, ebiten.StandardGamepadButtonCenterRight, ebiten.StandardGamepadButtonCenterLeft},
			want:    machine.Buttons(0).With(machine.ButtonUp).With(machine.ButtonRight).With(machine.ButtonL).With(machine.ButtonR).With(machine.ButtonStart).With(machine.ButtonSelect),
		},
		{
			name:    "when d-pad down and left are pressed, return down and left",
			pressed: []ebiten.StandardGamepadButton{ebiten.StandardGamepadButtonLeftBottom, ebiten.StandardGamepadButtonLeftLeft},
			want:    machine.Buttons(0).With(machine.ButtonDown).With(machine.ButtonLeft),
		},
		{
			name:   "when left stick is tilted up left over threshold, return up and left",
			stickX: -stickThreshold,
			stickY: -0.9,
			want:   machine.Buttons(0).With(machine.ButtonUp).With(machine.ButtonLeft),
		},
		{
			name:   "when left stick is tilted down right over threshold, return down and right",
			stickX: 1,
			stickY: stickThreshold,
			want:   machine.Buttons(0).With(machine.ButtonDown).With(machine.ButtonRight),
		},
		{
			name:   "when left stick is tilted under threshold, ignore it",
			stickX: 0.49,
			stickY: -0.49,
			want:   0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pressed := func(b ebiten.StandardGamepadButton) bool {
				for _, p := range tt.pressed {
					if p == b {
						return true
					}
				}
				return false
			}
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
			got := gamepadButtons(defaultGamepadBindings, pressed, axis)
			if got != tt.want {
				t.Errorf("wrong buttons\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestGamepadInputPressed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input ebiten.StandardGamepadButton
		axes  map[ebiten.StandardGamepadAxis]float64
		want  bool
	}{
		{
			name:  "when right stick is tilted left over threshold, right stick left is pressed",
			input: gamepadRightStickLeft,
			axes:  map[ebiten.StandardGamepadAxis]float64{ebiten.StandardGamepadAxisRightStickHorizontal: -stickThreshold},
			want:  true,
		},
		{
			name:  "when right stick is tilted left under threshold, right stick left is not pressed",
			input: gamepadRightStickLeft,
			axes:  map[ebiten.StandardGamepadAxis]float64{ebiten.StandardGamepadAxisRightStickHorizontal: -0.49},
			want:  false,
		},
		{
			name:  "when right stick is tilted down, right stick up is not pressed",
			input: gamepadRightStickUp,
			axes:  map[ebiten.StandardGamepadAxis]float64{ebiten.StandardGamepadAxisRightStickVertical: 1},
			want:  false,
		},
		{
			name:  "when only left stick is tilted down, right stick down is not pressed",
			input: gamepadRightStickDown,
			axes:  map[ebiten.StandardGamepadAxis]float64{ebiten.StandardGamepadAxisLeftStickVertical: 1},
			want:  false,
		},
		{
			name:  "when a button is pressed, the button is pressed",
			input: ebiten.StandardGamepadButtonRightRight,
			want:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pressed := func(b ebiten.StandardGamepadButton) bool { return b == ebiten.StandardGamepadButtonRightRight }
			axis := func(a ebiten.StandardGamepadAxis) float64 { return tt.axes[a] }
			if got := gamepadInputPressed(tt.input, pressed, axis); got != tt.want {
				t.Errorf("wrong pressed\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestGamepadsUpdateSticks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		axes []map[ebiten.StandardGamepadAxis]float64 // ティックごとの軸の値
		want map[ebiten.StandardGamepadButton]int     // 最後のティックのあと、倒し続けているティック数（書いていない向きは 0）
	}{
		{
			name: "when right stick is tilted up after nothing, count one tick",
			axes: []map[ebiten.StandardGamepadAxis]float64{{}, {ebiten.StandardGamepadAxisRightStickVertical: -1}},
			want: map[ebiten.StandardGamepadButton]int{gamepadRightStickUp: 1},
		},
		{
			name: "when left stick is kept tilted right, count the ticks",
			axes: []map[ebiten.StandardGamepadAxis]float64{
				{ebiten.StandardGamepadAxisLeftStickHorizontal: 1}, {ebiten.StandardGamepadAxisLeftStickHorizontal: 1},
			},
			want: map[ebiten.StandardGamepadButton]int{gamepadLeftStickRight: 2},
		},
		{
			name: "when left stick is released, reset the count",
			axes: []map[ebiten.StandardGamepadAxis]float64{{ebiten.StandardGamepadAxisLeftStickHorizontal: 1}, {}},
			want: map[ebiten.StandardGamepadButton]int{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var g gamepads
			for _, axes := range tt.axes {
				g.updateSticks(0, func(a ebiten.StandardGamepadAxis) float64 { return axes[a] })
			}
			var want [stickDirectionCount]int
			for b, n := range tt.want {
				want[stickIndex(b)] = n
			}
			if got := g.sticks[0]; got != want {
				t.Errorf("wrong sticks\nwant:%v\ngot :%v", want, got)
			}
		})
	}
}
