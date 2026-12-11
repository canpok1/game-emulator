package desktop

import "testing"

func TestPrintable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "when text is normal, keep it", in: "ゲーム.nes", want: "ゲーム.nes"},
		{name: "when text has tab and newline, replace them", in: "a\tb\nc", want: "a?b?c"},
		{name: "when text has line and paragraph separators, replace them", in: "a\u2028b\u2029c", want: "a?b?c"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := printable(tt.in); got != tt.want {
				t.Errorf("wrong text\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}

func TestTruncateRight(t *testing.T) {
	t.Parallel()

	face, err := newMenuFace()
	if err != nil {
		t.Fatalf("failed to load font: %v", err)
	}
	face.Size = 20
	full := "あいうえおかきくけこ"
	tests := []struct {
		name  string
		width float64
		want  string
	}{
		{name: "when text fits, keep it", width: textWidth(full, face), want: full},
		{name: "when text does not fit, cut end and add ellipsis", width: textWidth("あいう…", face), want: "あいう…"},
		{name: "when width is too small, return only ellipsis", width: 1, want: "…"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := truncateRight(full, tt.width, face); got != tt.want {
				t.Errorf("wrong text\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}
