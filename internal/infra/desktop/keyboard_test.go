package desktop

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestPressedButtons(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		pressed []ebiten.Key
		want    machine.Buttons
	}{
		{
			name:    "when no key is pressed, return no button",
			pressed: nil,
			want:    0,
		},
		{
			name:    "when arrow keys are pressed, return directions",
			pressed: []ebiten.Key{ebiten.KeyArrowUp, ebiten.KeyArrowLeft},
			want:    machine.Buttons(0).With(machine.ButtonUp).With(machine.ButtonLeft),
		},
		{
			name:    "when A, B, space and shift are pressed, return A, B, START and SELECT",
			pressed: []ebiten.Key{ebiten.KeyA, ebiten.KeyB, ebiten.KeySpace, ebiten.KeyShift},
			want:    machine.Buttons(0).With(machine.ButtonA).With(machine.ButtonB).With(machine.ButtonStart).With(machine.ButtonSelect),
		},
		{
			name:    "when X, Y, L and R are pressed, return X, Y, L and R",
			pressed: []ebiten.Key{ebiten.KeyX, ebiten.KeyY, ebiten.KeyL, ebiten.KeyR},
			want:    machine.Buttons(0).With(machine.ButtonX).With(machine.ButtonY).With(machine.ButtonL).With(machine.ButtonR),
		},
		{
			name:    "when unbound key is pressed, ignore it",
			pressed: []ebiten.Key{ebiten.KeyZ},
			want:    0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pressed := func(k ebiten.Key) bool {
				for _, p := range tt.pressed {
					if p == k {
						return true
					}
				}
				return false
			}
			got := pressedButtons(defaultKeyBindings, pressed)
			if got != tt.want {
				t.Errorf("wrong buttons\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}
