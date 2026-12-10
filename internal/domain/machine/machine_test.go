package machine_test

import (
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestButtonsHas(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		buttons machine.Buttons
		button  machine.Button
		want    bool
	}{
		{
			name:    "when no button is pressed, report false",
			buttons: 0,
			button:  machine.ButtonA,
			want:    false,
		},
		{
			name:    "when the button is pressed, report true",
			buttons: machine.Buttons(0).With(machine.ButtonA).With(machine.ButtonRight),
			button:  machine.ButtonRight,
			want:    true,
		},
		{
			name:    "when other buttons are pressed, report false",
			buttons: machine.Buttons(0).With(machine.ButtonA).With(machine.ButtonRight),
			button:  machine.ButtonB,
			want:    false,
		},
		{
			name:    "when the last button is pressed, report true",
			buttons: machine.Buttons(0).With(machine.ButtonSelect),
			button:  machine.ButtonSelect,
			want:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := tt.buttons.Has(tt.button)
			if got != tt.want {
				t.Errorf("wrong result\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
