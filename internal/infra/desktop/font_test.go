package desktop

import (
	"math"
	"slices"
	"testing"
)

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

func TestWrapText(t *testing.T) {
	t.Parallel()

	face, err := newMenuFace()
	if err != nil {
		t.Fatalf("failed to load font: %v", err)
	}
	face.Size = 20
	// 1 行に「あいう」の 3 文字が入る幅
	width := textWidth("あいう", face)
	tests := []struct {
		name     string
		s        string
		width    float64
		maxLines int
		want     []string
	}{
		{name: "when text is empty, return no lines", s: "", width: width, maxLines: 3, want: nil},
		{name: "when text fits in one line, return it", s: "あい", width: width, maxLines: 3, want: []string{"あい"}},
		{name: "when text is longer than a line, wrap it", s: "あいうえおか", width: width, maxLines: 3, want: []string{"あいう", "えおか"}},
		{name: "when text is longer than max lines, cut last line with ellipsis", s: "あいうえおかきくけこさし", width: width, maxLines: 3, want: []string{"あいう", "えおか", "きく…"}},
		{name: "when width is too small for one character, put one character per line", s: "あいう", width: 1, maxLines: 4, want: []string{"あ", "い", "う"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := wrapText(tt.s, tt.width, face, tt.maxLines)
			if !slices.Equal(got, tt.want) {
				t.Errorf("wrong lines\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}

func TestTitleSize(t *testing.T) {
	t.Parallel()

	face, err := newMenuFace()
	if err != nil {
		t.Fatalf("failed to load font: %v", err)
	}
	const base = 20.0
	face.Size = base
	// 項目の大きさの「あいうえ」がちょうど入る幅
	width := textWidth("あいうえ", face)
	tests := []struct {
		name  string
		s     string
		width float64
		want  float64
	}{
		{name: "when title is short, return large size", s: "あ", width: width, want: base * menuTitleRatio},
		{name: "when large title does not fit, shrink it to fit", s: "あいうえ", width: width * 1.2, want: base * 1.2},
		{name: "when title does not fit at item size, return item size", s: "あいうえおかきく", width: width, want: base},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := titleSize(tt.s, tt.width, base, face); math.Abs(got-tt.want) > 0.1 {
				t.Errorf("wrong size\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
