package desktop

import (
	"reflect"
	"strings"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestStatusRowHeight(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		h    int
		want int
	}{
		{name: "when NES screen, round up to 12", h: 224, want: 12},
		{name: "when GB screen, round up to 8", h: 144, want: 8},
		{name: "when GBA screen, just 8", h: 160, want: 8},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := statusRowHeight(tt.h); got != tt.want {
				t.Errorf("wrong height\nwant:%d\ngot :%d", tt.want, got)
			}
		})
	}
}

// fakeFactory は、どのファイルも ROM として開く（machine.Factory の偽物）。
type fakeFactory struct{ machine.Factory }

func (fakeFactory) System() machine.System     { return machine.SystemNES }
func (fakeFactory) Extensions() []string       { return []string{".nes"} }
func (fakeFactory) Detect(string, []byte) bool { return true }
func (fakeFactory) New([]byte, machine.Options) (machine.Machine, error) {
	return fakeMachine{}, nil
}

// fakeMachine は何もしないハード（machine.Machine の偽物）。
type fakeMachine struct{ machine.Machine }

func (fakeMachine) Info() machine.Info { return machine.Info{System: machine.SystemNES, FPS: 60} }

// fakeStorage は、どのファイルも空で読める（emulator.Storage の偽物）。
type fakeStorage struct{ emulator.Storage }

func (fakeStorage) ReadFile(string) ([]byte, error) { return nil, nil }

// newPlayingApp は ROM を開いて遊んでいる App を作る。
func newPlayingApp(t *testing.T) *emulator.App {
	t.Helper()

	app := emulator.NewApp(emulator.NewCatalog(fakeFactory{}), fakeStorage{}, emulator.AppOptions{Clock: SystemClock{}})
	if err := app.Open("/roms/a.nes"); err != nil {
		t.Fatalf("failed to open: %v", err)
	}
	return app
}

func TestGameIndicators(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		showFPS bool
		speedUp bool
		want    []string
	}{
		{name: "when nothing to tell, show nothing"},
		// ゲームループを回していないので FPS は 0
		{name: "when FPS is on and speed is doubled, show FPS first", showFPS: true, speedUp: true, want: []string{"FPS 0.0", "▶▶ 2 倍速"}},
		{name: "when FPS is off, show speed only", speedUp: true, want: []string{"▶▶ 2 倍速"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := &game{app: newPlayingApp(t), display: emulator.Display{ShowFPS: tt.showFPS}}
			if tt.speedUp {
				g.app.CycleSpeed()
			}
			if got := indicatorTexts(g.indicators()); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong indicators\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}

func TestGameMessage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		menu       bool
		script     bool // 人が始めた自動操作スクリプトを再生している
		hintLeft   int
		noticeLeft int
		want       string
		wantNotice bool
	}{
		{name: "when nothing to tell, empty"},
		{name: "when power is just turned on, show how to open menu", hintLeft: 1, want: hintText},
		{name: "when notice and hint, show notice", hintLeft: 1, noticeLeft: 1, want: "録画を保存しました", wantNotice: true},
		{name: "when script is playing, show it before hint", script: true, hintLeft: 1, want: playingText},
		{name: "when menu is open, empty", menu: true, hintLeft: 1, noticeLeft: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := &game{app: newPlayingApp(t), hintLeft: tt.hintLeft, notice: "録画を保存しました", noticeLeft: tt.noticeLeft}
			if tt.script {
				script, err := emulator.ParseScript(strings.NewReader("10 A\n"))
				if err != nil {
					t.Fatalf("failed to parse script: %v", err)
				}
				g.app.Session().PlayScript(script)
			}
			if tt.menu {
				g.app.OpenMenu()
			}
			if got, notice := g.message(); got != tt.want || notice != tt.wantNotice {
				t.Errorf("wrong message\nwant:%q notice %v\ngot :%q notice %v", tt.want, tt.wantNotice, got, notice)
			}
		})
	}
}

func TestFitStatusRow(t *testing.T) {
	t.Parallel()

	face, err := newMenuFace()
	if err != nil {
		t.Fatalf("failed to load font: %v", err)
	}
	face.Size = 10 // 全角 1 文字の幅が 10
	tests := []struct {
		name      string
		s         string
		notice    bool
		parts     []string
		width     float64
		want      string
		wantParts []string
	}{
		{name: "when all fit, show all", s: "あいう", parts: []string{"かき", "くけ"}, width: 90, want: "あいう", wantParts: []string{"かき", "くけ"}},
		{name: "when message is long, cut it beside indicators", s: "あいうえお", parts: []string{"かき"}, width: 70, want: "あいう…", wantParts: []string{"かき"}},
		{name: "when notice fits, keep indicators", s: "あいう", notice: true, parts: []string{"かき"}, width: 60, want: "あいう", wantParts: []string{"かき"}},
		{name: "when notice is long, use whole row", s: "あいうえお", notice: true, parts: []string{"かき"}, width: 60, want: "あいうえお"},
		{name: "when notice is longer than row, cut it", s: "あいうえお", notice: true, parts: []string{"かき"}, width: 40, want: "あいう…"},
		{name: "when indicators do not fit, drop first ones", parts: []string{"かき", "くけ", "こさ"}, width: 50, wantParts: []string{"くけ", "こさ"}},
		{name: "when no room for message, show indicators only", s: "あいう", parts: []string{"かき"}, width: 25, wantParts: []string{"かき"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var parts []indicator
			for _, p := range tt.parts {
				parts = append(parts, indicator{p, menuTextColor})
			}
			f := *face
			got, gotParts := fitStatusRow(tt.s, tt.notice, parts, tt.width, &f)
			if got != tt.want || !reflect.DeepEqual(indicatorTexts(gotParts), tt.wantParts) {
				t.Errorf("wrong row\nwant:%q %q\ngot :%q %q", tt.want, tt.wantParts, got, indicatorTexts(gotParts))
			}
		})
	}
}

// indicatorTexts は印 parts の文だけを返す。
func indicatorTexts(parts []indicator) []string {
	var texts []string
	for _, p := range parts {
		texts = append(texts, p.text)
	}
	return texts
}
