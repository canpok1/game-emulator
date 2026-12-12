package desktop

import (
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestMenuLayoutRow(t *testing.T) {
	t.Parallel()

	// 高さ 480 なら文字は 20、1 行は 30、余白は 20、項目は 65 から 12 行（いちばん下の 1 行は知らせに空ける）。横は 100 から幅 480
	l := newMenuLayout(100, 480, 480)
	noSep := make([]bool, 12)
	// 2 番目と 4 番目の項目の上に区切りの線（半行 = 15）がある 5 項目
	sep := []bool{false, true, false, true, false}
	tests := []struct {
		name      string
		x, y      float64
		separated []bool
		want      int
	}{
		{name: "when y is above items, return -1", x: 300, y: 64, separated: noSep, want: -1},
		{name: "when y is at top of first item, return 0", x: 300, y: 65, separated: noSep, want: 0},
		{name: "when y is in third item, return 2", x: 300, y: 65 + 30*2 + 29, separated: noSep, want: 2},
		{name: "when y is in last item, return last row", x: 300, y: 65 + 30*11, separated: noSep, want: 11},
		{name: "when y is below items, return -1", x: 300, y: 65 + 30*12, separated: noSep, want: -1},
		{name: "when x is at left end of menu, return row", x: 100, y: 65, separated: noSep, want: 0},
		{name: "when x is in left margin, return -1", x: 99, y: 65, separated: noSep, want: -1},
		{name: "when x is in right margin, return -1", x: 580, y: 65, separated: noSep, want: -1},
		{name: "when y is on separator line, return -1", x: 300, y: 65 + 30 + 7, separated: sep, want: -1},
		{name: "when y is just below separator, return next item", x: 300, y: 65 + 30 + 15, separated: sep, want: 1},
		{name: "when y is in item after two separators, return it", x: 300, y: 65 + 30*3 + 15*2, separated: sep, want: 3},
		{name: "when y is in last item after separators, return it", x: 300, y: 65 + 30*4 + 15*2 + 29, separated: sep, want: 4},
		{name: "when y is below items after separators, return -1", x: 300, y: 65 + 30*5 + 15*2, separated: sep, want: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := l.row(tt.x, tt.y, tt.separated); got != tt.want {
				t.Errorf("wrong row\nwant:%d\ngot :%d", tt.want, got)
			}
		})
	}
}

func TestMenuInputFollowMouse(t *testing.T) {
	t.Parallel()

	type step struct {
		x, y    int
		focused bool
		want    bool
	}
	tests := []struct {
		name  string
		steps []step
	}{
		{name: "when mouse moves in focused window, follow it", steps: []step{{x: 10, y: 20, focused: true, want: true}}},
		{name: "when mouse stays, do not follow", steps: []step{
			{x: 10, y: 20, focused: true, want: true},
			{x: 10, y: 20, focused: true, want: false},
		}},
		{name: "when window is not focused, do not follow", steps: []step{{x: 10, y: 20, focused: false, want: false}}},
		{name: "when focus returns without moving, do not follow", steps: []step{
			{x: 10, y: 20, focused: false, want: false},
			{x: 10, y: 20, focused: true, want: false},
		}},
		{name: "when mouse moves after focus returns, follow it", steps: []step{
			{x: 10, y: 20, focused: false, want: false},
			{x: 11, y: 20, focused: true, want: true},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var in menuInput
			for i, s := range tt.steps {
				if got := in.followMouse(s.x, s.y, s.focused); got != s.want {
					t.Errorf("wrong follow at step %d\nwant:%v\ngot :%v", i, s.want, got)
				}
			}
		})
	}
}

func TestIsMenuCombo(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                      string
		home, selectButton, start int
		want                      bool
	}{
		{name: "when nothing is pressed, return false", want: false},
		{name: "when home is just pressed, return true", home: 1, want: true},
		{name: "when home is held, return false", home: 2, want: false},
		{name: "when start is just pressed while select is held, return true", selectButton: 10, start: 1, want: true},
		{name: "when select is just pressed while start is held, return true", selectButton: 1, start: 10, want: true},
		{name: "when both are held, return false", selectButton: 10, start: 10, want: false},
		{name: "when only start is just pressed, return false", start: 1, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := isMenuCombo(tt.home, tt.selectButton, tt.start); got != tt.want {
				t.Errorf("wrong combo\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestIsRepeat(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		d    int
		want bool
	}{
		{name: "when not pressed, return false", d: 0, want: false},
		{name: "when just pressed, return true", d: 1, want: true},
		{name: "when held before delay, return false", d: repeatDelay - 1, want: false},
		{name: "when held to delay, return true", d: repeatDelay, want: true},
		{name: "when held between repeats, return false", d: repeatDelay + 1, want: false},
		{name: "when held to next repeat, return true", d: repeatDelay + repeatInterval, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := isRepeat(tt.d); got != tt.want {
				t.Errorf("wrong repeat\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestRemoteLabel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		buttons machine.Buttons
		want    string
	}{
		{name: "when no button is pressed, show label only", buttons: 0, want: "AI 操作中"},
		{
			name:    "when buttons are pressed, show them with arrows",
			buttons: machine.Buttons(machine.ButtonRight | machine.ButtonUp | machine.ButtonA),
			want:    "AI 操作中 ↑ → A",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := remoteLabel(tt.buttons); got != tt.want {
				t.Errorf("wrong label\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}
