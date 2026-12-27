package desktop

import (
	"math"
	"slices"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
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
		{name: "when large title does not fit, shrink it to fit", s: "あいうえ", width: width * 1.2, want: base * 1.18},
		{name: "when title does not fit at item size, return item size", s: "あいうえおかきく", width: width, want: base},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := titleSize(tt.s, tt.width, base, face)
			// 縮めるときは 2% 刻みなので、そのぶんの差を許す
			if math.Abs(got-tt.want) > base*0.03 {
				t.Errorf("wrong size\nwant:%v\ngot :%v", tt.want, got)
			}
			if w := textWidth(tt.s, &text.GoTextFace{Source: face.Source, Size: got}); got > base && w > tt.width {
				t.Errorf("wrong width\nwant:<= %v\ngot :%v", tt.width, w)
			}
		})
	}
}

func TestTextTop(t *testing.T) {
	t.Parallel()

	face, err := newMenuFace()
	if err != nil {
		t.Fatalf("failed to load font: %v", err)
	}
	tests := []struct {
		name string
		size float64
	}{
		{name: "when text is lower than line, center it", size: 10},
		{name: "when text is higher than line, center it", size: 40},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			f := &text.GoTextFace{Source: face.Source, Size: tt.size}
			m := f.Metrics()
			top := textTop(100, 30, f)
			// 行の真ん中（100 + 30/2）と、文字の真ん中が同じ高さになる
			if got := top + (m.HAscent+m.HDescent)/2; math.Abs(got-115) > 0.01 {
				t.Errorf("wrong center\nwant:115\ngot :%v", got)
			}
		})
	}
}

func TestBreadcrumbs(t *testing.T) {
	t.Parallel()

	face, err := newMenuFace()
	if err != nil {
		t.Fatalf("failed to load font: %v", err)
	}
	face.Size = 20
	parents := []string{"メニュー", "設定", "ボタンの割り当て"}
	tests := []struct {
		name    string
		parents []string
		width   float64
		want    string
	}{
		{name: "when there is one parent, show it", parents: parents[:1], width: 1000, want: "メニュー ›"},
		{name: "when all parents fit, show all", parents: parents, width: 1000, want: "メニュー › 設定 › ボタンの割り当て ›"},
		{name: "when parents do not fit, drop upper one", parents: parents, width: textWidth("… › 設定 › ボタンの割り当て ›", face), want: "… › 設定 › ボタンの割り当て ›"},
		{name: "when only nearest parent fits, show it", parents: parents, width: textWidth("… › ボタンの割り当て ›", face), want: "… › ボタンの割り当て ›"},
		{name: "when even nearest parent does not fit, cut right", parents: parents, width: textWidth("… › ボタン…", face), want: "… › ボタン…"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := breadcrumbs(tt.parents, tt.width, face); got != tt.want {
				t.Errorf("wrong breadcrumbs\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}

func TestTruncateLeft(t *testing.T) {
	t.Parallel()

	face, err := newMenuFace()
	if err != nil {
		t.Fatalf("failed to load font: %v", err)
	}
	face.Size = 20
	tests := []struct {
		name  string
		width float64
		want  string
	}{
		{name: "when text fits, return it", width: textWidth("あいうえお", face), want: "あいうえお"},
		{name: "when text does not fit, keep its end", width: textWidth("…えお", face), want: "…えお"},
		{name: "when nothing fits, return ellipsis", width: 1, want: "…"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := truncateLeft("あいうえお", tt.width, face); got != tt.want {
				t.Errorf("wrong text\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}
