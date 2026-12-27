package desktop

import (
	"reflect"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestMenuLayoutRow(t *testing.T) {
	t.Parallel()

	// 高さ 480 なら文字は 20、1 行は 28、余白は 20、項目は 67 から 13 行（いちばん下の 1 行は知らせに空ける）。横は 100 から幅 480
	l := newMenuLayout(100, 480, 480)
	noSep := make([]bool, 13)
	// 2 番目と 4 番目の項目の上に区切りの線（半行 = 14）がある 5 項目
	sep := []bool{false, true, false, true, false}
	tests := []struct {
		name      string
		x, y      float64
		separated []bool
		want      int
	}{
		{name: "when y is above items, return -1", x: 300, y: 66, separated: noSep, want: -1},
		{name: "when y is at top of first item, return 0", x: 300, y: 67, separated: noSep, want: 0},
		{name: "when y is in third item, return 2", x: 300, y: 67 + 28*2 + 27, separated: noSep, want: 2},
		{name: "when y is in last item, return last row", x: 300, y: 67 + 28*12, separated: noSep, want: 12},
		{name: "when y is below items, return -1", x: 300, y: 67 + 28*13, separated: noSep, want: -1},
		{name: "when x is at left end of menu, return row", x: 100, y: 67, separated: noSep, want: 0},
		{name: "when x is in left margin, return -1", x: 99, y: 67, separated: noSep, want: -1},
		{name: "when x is in right margin, return -1", x: 580, y: 67, separated: noSep, want: -1},
		{name: "when y is on separator line, return -1", x: 300, y: 67 + 28 + 7, separated: sep, want: -1},
		{name: "when y is just below separator, return next item", x: 300, y: 67 + 28 + 14, separated: sep, want: 1},
		{name: "when y is in item after two separators, return it", x: 300, y: 67 + 28*3 + 14*2, separated: sep, want: 3},
		{name: "when y is in last item after separators, return it", x: 300, y: 67 + 28*4 + 14*2 + 27, separated: sep, want: 4},
		{name: "when y is below items after separators, return -1", x: 300, y: 67 + 28*5 + 14*2, separated: sep, want: -1},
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

func TestMenuLayoutItemColumns(t *testing.T) {
	t.Parallel()

	// 高さ 480 なら余白は 20。文言は 120 から、右端は 100+480-30 = 550
	l := newMenuLayout(100, 480, 480)
	tests := []struct {
		name                 string
		labelW, valueW, keyW float64
		want                 itemColumns
	}{
		{name: "when only label, use whole width", labelW: 100, want: itemColumns{maxLabelW: 430, keyX: 550, valueX: 550}},
		{name: "when key without value, put key at right end", labelW: 100, keyW: 30, want: itemColumns{maxLabelW: 380, keyX: 520, valueX: 550}},
		{name: "when value, put value at right end", labelW: 100, valueW: 40, want: itemColumns{maxLabelW: 370, keyX: 230, valueX: 510}},
		{name: "when value and key, put key next to label", labelW: 100, valueW: 40, keyW: 30, want: itemColumns{maxLabelW: 320, keyX: 230, valueX: 510}},
		{name: "when label is too long, put key after cut label without overlapping value", labelW: 900, valueW: 40, keyW: 30, want: itemColumns{maxLabelW: 320, keyX: 450, valueX: 510}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := l.itemColumns(tt.labelW, tt.valueW, tt.keyW); got != tt.want {
				t.Errorf("wrong columns\nwant:%+v\ngot :%+v", tt.want, got)
			}
		})
	}
}

func TestMenuLayoutMaxValueW(t *testing.T) {
	t.Parallel()

	// 高さ 480 なら余白は 20。1 行に使える幅は 480-50 = 430
	l := newMenuLayout(100, 480, 480)
	tests := []struct {
		name         string
		labelW, keyW float64
		want         float64
	}{
		{name: "when label is short, use rest of line", labelW: 100, want: 310},
		{name: "when key is shown, leave space for it", labelW: 100, keyW: 30, want: 260},
		{name: "when label is long, use half of line", labelW: 400, want: 215},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := l.maxValueW(tt.labelW, tt.keyW); got != tt.want {
				t.Errorf("wrong width\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestMenuLayoutMoreY(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		layout menuLayout
		want   float64
	}{
		{name: "when there is space below items, put it just below items", layout: menuLayout{height: 480, line: 28, itemsTop: 67, rows: 12}, want: 67 + 28*12},
		{name: "when it would overlap message line, put it above message line", layout: menuLayout{height: 480, line: 28, itemsTop: 67, rows: 13}, want: 480 - 28*2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.layout.moreY(); got != tt.want {
				t.Errorf("wrong y\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestMenuLayoutNoteSize(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		height float64
		want   float64
	}{
		{name: "when screen is large, smaller than items", height: 480, want: 16},
		{name: "when screen is small, keep minimum size", height: 144, want: menuMinFontSize},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := newMenuLayout(0, 480, tt.height).noteSize(); got != tt.want {
				t.Errorf("wrong size\nwant:%v\ngot :%v", tt.want, got)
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

func TestButtonsLabel(t *testing.T) {
	t.Parallel()

	aButton := machine.Buttons(machine.ButtonA)
	right := machine.Buttons(machine.ButtonRight)
	tests := []struct {
		name  string
		shown machine.Buttons
		held  machine.Buttons
		count int
		want  []buttonsPart
	}{
		{name: "when no button is shown, label is empty", want: nil},
		{
			name:  "when buttons are held, show them with arrows as held",
			shown: machine.Buttons(machine.ButtonRight | machine.ButtonUp | machine.ButtonA),
			held:  machine.Buttons(machine.ButtonRight | machine.ButtonUp | machine.ButtonA),
			count: 1,
			want:  []buttonsPart{{text: "↑", held: true}, {text: "→", held: true}, {text: "A", held: true}},
		},
		{
			name:  "when button is released, show it as released",
			shown: right | aButton,
			held:  right,
			count: 1,
			want:  []buttonsPart{{text: "→", held: true}, {text: "A", held: false}},
		},
		{
			name:  "when same button is pressed repeatedly and is held, show count as held",
			shown: aButton,
			held:  aButton,
			count: 3,
			want:  []buttonsPart{{text: "A", held: true}, {text: "×3", held: true}},
		},
		{
			name:  "when some shown button is released, show count as released",
			shown: right | aButton,
			held:  right,
			count: 3,
			want:  []buttonsPart{{text: "→", held: true}, {text: "A", held: false}, {text: "×3", held: false}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := buttonsLabel(tt.shown, tt.held, tt.count); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong label\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestFormatPlayTime(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		d    time.Duration
		want string
	}{
		{name: "when zero, show 0:00", d: 0, want: "0:00"},
		{name: "when under a minute, cut off fraction", d: 12*time.Second + 900*time.Millisecond, want: "0:12"},
		{name: "when over a minute, show minutes", d: 10*time.Minute + 5*time.Second, want: "10:05"},
		{name: "when over an hour, show hours", d: time.Hour + 2*time.Minute + 3*time.Second, want: "1:02:03"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := formatPlayTime(tt.d); got != tt.want {
				t.Errorf("wrong time\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}

func TestRemoteScriptText(t *testing.T) {
	t.Parallel()

	face, err := newMenuFace()
	if err != nil {
		t.Fatalf("failed to load font: %v", err)
	}
	face.Size = 20
	tests := []struct {
		name  string
		st    emulator.RemoteScriptStatus
		width float64
		want  string
	}{
		{
			name:  "when script file has length, show name and elapsed with total",
			st:    emulator.RemoteScriptStatus{Name: "fight.lua", Elapsed: 12 * time.Second, Total: 30 * time.Second},
			width: 1000,
			want:  "▶ スクリプト fight.lua 0:12 / 0:30",
		},
		{
			name:  "when script has no length, show elapsed only",
			st:    emulator.RemoteScriptStatus{Name: "fight.lua", Elapsed: 12 * time.Second},
			width: 1000,
			want:  "▶ スクリプト fight.lua 0:12",
		},
		{
			name:  "when script was given as text, show placeholder name",
			st:    emulator.RemoteScriptStatus{Elapsed: 12 * time.Second},
			width: 1000,
			want:  "▶ スクリプト （AI が書いたスクリプト） 0:12",
		},
		{
			name:  "when name does not fit, cut name and keep time",
			st:    emulator.RemoteScriptStatus{Name: "a-very-long-script-name.lua", Elapsed: 12 * time.Second},
			width: textWidth("▶ スクリプト a-ve… 0:12", face),
			want:  "▶ スクリプト a-ve… 0:12",
		},
		{
			name:  "when even ellipsis does not fit, drop name",
			st:    emulator.RemoteScriptStatus{Name: "fight.lua", Elapsed: 12 * time.Second},
			width: textWidth("▶ スクリプト 0:12", face),
			want:  "▶ スクリプト 0:12",
		},
		{
			name:  "when even label and time do not fit, cut end",
			st:    emulator.RemoteScriptStatus{Name: "fight.lua", Elapsed: 12 * time.Second},
			width: textWidth("▶ スク…", face),
			want:  "▶ スク…",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := remoteScriptText(tt.st, tt.width, face); got != tt.want {
				t.Errorf("wrong text\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}
