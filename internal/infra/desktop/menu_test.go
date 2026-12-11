package desktop

import "testing"

func TestMenuLayoutRow(t *testing.T) {
	t.Parallel()

	// 高さ 360 なら文字は 20、1 行は 30、余白は 20、項目は 65 から 9 行
	l := newMenuLayout(360)
	tests := []struct {
		name string
		y    float64
		want int
	}{
		{name: "when y is above items, return -1", y: 64, want: -1},
		{name: "when y is at top of first item, return 0", y: 65, want: 0},
		{name: "when y is in third item, return 2", y: 65 + 30*2 + 29, want: 2},
		{name: "when y is in last item, return last row", y: 65 + 30*8, want: 8},
		{name: "when y is below items, return -1", y: 65 + 30*9, want: -1},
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

func TestFitRect(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name                    string
		w, h, outW, outH        int
		wantScale, wantX, wantY float64
	}{
		{name: "when window is exactly double, fill it", w: 256, h: 240, outW: 512, outH: 480, wantScale: 2},
		{name: "when window is wide, center horizontally", w: 256, h: 240, outW: 800, outH: 480, wantScale: 2, wantX: 144},
		{name: "when window is tall, center vertically", w: 256, h: 240, outW: 512, outH: 600, wantScale: 2, wantY: 60},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			scale, x, y := fitRect(tt.w, tt.h, tt.outW, tt.outH)
			if scale != tt.wantScale || x != tt.wantX || y != tt.wantY {
				t.Errorf("wrong rect\nwant:%v,%v,%v\ngot :%v,%v,%v", tt.wantScale, tt.wantX, tt.wantY, scale, x, y)
			}
		})
	}
}
