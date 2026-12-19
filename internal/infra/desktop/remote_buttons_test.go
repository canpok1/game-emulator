package desktop

import (
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestRemoteButtonsUpdate(t *testing.T) {
	t.Parallel()

	a := machine.Buttons(machine.ButtonA)
	b := machine.Buttons(machine.ButtonB)
	up := machine.Buttons(machine.ButtonUp)
	// ticks はティックごとに AI が入れているボタンを並べる。n ティック同じボタンを入れるときは repeatButtons を使う
	tests := []struct {
		name      string
		ticks     []machine.Buttons
		want      machine.Buttons
		wantCount int
		wantHeld  bool
	}{
		{name: "when nothing is pressed, show nothing", ticks: []machine.Buttons{0, 0}, want: 0, wantCount: 0, wantHeld: false},
		{name: "when button is held, show it as held", ticks: []machine.Buttons{a, a}, want: a, wantCount: 1, wantHeld: true},
		{
			name:      "when button was released shortly before, keep showing it as released",
			ticks:     append(repeatButtons(a, 6), repeatButtons(0, remoteButtonsTicks-1)...),
			want:      a,
			wantCount: 1,
			wantHeld:  false,
		},
		{
			name:      "when button was released long enough ago, show nothing",
			ticks:     append(repeatButtons(a, 6), repeatButtons(0, remoteButtonsTicks)...),
			want:      0,
			wantCount: 0,
			wantHeld:  false,
		},
		{name: "when same button is pressed again while shown, count up", ticks: []machine.Buttons{a, 0, 0, a, 0, a}, want: a, wantCount: 3, wantHeld: true},
		{
			name:      "when same button is pressed again after it disappeared, count from one",
			ticks:     append(append([]machine.Buttons{a}, repeatButtons(0, remoteButtonsTicks)...), a),
			want:      a,
			wantCount: 1,
			wantHeld:  true,
		},
		{name: "when other button is pressed, replace and count from one", ticks: []machine.Buttons{a, 0, a, 0, b}, want: b, wantCount: 1, wantHeld: true},
		{name: "when button is added while holding, show both", ticks: []machine.Buttons{a, a | up}, want: a | up, wantCount: 1, wantHeld: true},
		{name: "when one of held buttons is released, show the rest", ticks: []machine.Buttons{a | up, a}, want: a, wantCount: 1, wantHeld: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var r remoteButtons
			for _, bs := range tt.ticks {
				r.update(bs)
			}
			if r.buttons != tt.want || r.count != tt.wantCount || r.held != tt.wantHeld {
				t.Errorf("wrong shown buttons\nwant:%#v, %v, %v\ngot :%#v, %v, %v", tt.want, tt.wantCount, tt.wantHeld, r.buttons, r.count, r.held)
			}
		})
	}
}

// repeatButtons は bs を n 個並べる。
func repeatButtons(bs machine.Buttons, n int) []machine.Buttons {
	s := make([]machine.Buttons, n)
	for i := range s {
		s[i] = bs
	}
	return s
}
