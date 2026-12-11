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

func TestButtonsWith(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		buttons machine.Buttons
		button  machine.Button
		want    machine.Buttons
	}{
		{
			name:    "when a button is added to none, only it is pressed",
			buttons: 0,
			button:  machine.ButtonStart,
			want:    machine.Buttons(machine.ButtonStart),
		},
		{
			name:    "when a button is added, other buttons stay pressed",
			buttons: machine.Buttons(machine.ButtonA),
			button:  machine.ButtonLeft,
			want:    machine.Buttons(machine.ButtonA | machine.ButtonLeft),
		},
		{
			name:    "when the same button is added twice, the result is unchanged",
			buttons: machine.Buttons(machine.ButtonB),
			button:  machine.ButtonB,
			want:    machine.Buttons(machine.ButtonB),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			before := tt.buttons
			got := tt.buttons.With(tt.button)
			if got != tt.want {
				t.Errorf("wrong result\nwant:%#v\ngot :%#v", tt.want, got)
			}
			if tt.buttons != before {
				t.Errorf("receiver was changed\nwant:%#v\ngot :%#v", before, tt.buttons)
			}
		})
	}
}

func TestAddressRangeContains(t *testing.T) {
	t.Parallel()

	r := machine.AddressRange{First: 0x2000, Last: 0x401F}
	tests := []struct {
		name string
		addr uint32
		want bool
	}{
		{name: "when address is before first, return false", addr: 0x1FFF, want: false},
		{name: "when address is first, return true", addr: 0x2000, want: true},
		{name: "when address is last, return true", addr: 0x401F, want: true},
		{name: "when address is after last, return false", addr: 0x4020, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := r.Contains(tt.addr); got != tt.want {
				t.Errorf("wrong contains\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
