package desktop

import "testing"

func TestMenuLayoutRow(t *testing.T) {
	t.Parallel()

	// 高さ 480 なら文字は 20、1 行は 30、余白は 20、項目は 65 から 13 行
	l := newMenuLayout(480)
	tests := []struct {
		name string
		y    float64
		want int
	}{
		{name: "when y is above items, return -1", y: 64, want: -1},
		{name: "when y is at top of first item, return 0", y: 65, want: 0},
		{name: "when y is in third item, return 2", y: 65 + 30*2 + 29, want: 2},
		{name: "when y is in last item, return last row", y: 65 + 30*12, want: 12},
		{name: "when y is below items, return -1", y: 65 + 30*13, want: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := l.row(tt.y); got != tt.want {
				t.Errorf("wrong row\nwant:%d\ngot :%d", tt.want, got)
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
