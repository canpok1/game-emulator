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
