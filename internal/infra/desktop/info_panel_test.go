package desktop

import (
	"cmp"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"time"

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

// fakeStorage は、どのファイルも空で読め、どのフォルダも空に見える（emulator.Storage の偽物）。
type fakeStorage struct{ emulator.Storage }

func (fakeStorage) ReadFile(string) ([]byte, error)             { return nil, nil }
func (fakeStorage) ReadDir(string) ([]emulator.DirEntry, error) { return nil, nil }
func (fakeStorage) IsDir(string) (bool, error)                  { return false, fs.ErrNotExist }
func (fakeStorage) MkdirAll(string) error                       { return nil }

// fakeVideo は何も書かない（emulator.VideoEncoder の偽物）。
type fakeVideo struct{}

func (fakeVideo) Start(string, emulator.VideoOptions) (emulator.VideoSink, error) {
	return fakeVideoSink{}, nil
}

// fakeVideoSink は、始めるだけでフレームを書かないテストに使う（emulator.VideoSink の偽物。メソッドは呼べない）。
type fakeVideoSink struct{ emulator.VideoSink }

// newPlayingApp は ROM を開いて遊んでいる App を作る。
func newPlayingApp(t *testing.T, clock emulator.Clock) *emulator.App {
	t.Helper()
	return openFakeROM(t, emulator.AppOptions{Clock: clock})
}

// newRecordableApp は、録画と常時録画ができる App で ROM を開く。always は常時録画をオンにするか。
func newRecordableApp(t *testing.T, always bool) *emulator.App {
	t.Helper()
	return openFakeROM(t, emulator.AppOptions{
		Clock: SystemClock{}, Video: fakeVideo{}, AlwaysRecordDir: "/always",
		AlwaysRecord: emulator.AlwaysRecordOverride{On: &always},
	})
}

// openFakeROM は opts で App を作り、ROM を開く。
func openFakeROM(t *testing.T, opts emulator.AppOptions) *emulator.App {
	t.Helper()

	app := emulator.NewApp(emulator.NewCatalog(fakeFactory{}), fakeStorage{}, opts)
	if err := app.Open("/roms/a.nes"); err != nil {
		t.Fatalf("failed to open: %v", err)
	}
	return app
}

// fakeClock は、進めるまで同じ時刻を返す時計（emulator.Clock の偽物）。
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

// pauseLongAgo は、AI がゲームを止めてから、止めていることを画面に出すだけの時間がたったことにする。
// Pause はゲームループに頼んで終わるまで待つので、別の goroutine から呼び、ここでゲームループの代わりに RunRemote を呼び続ける。
func pauseLongAgo(t *testing.T, app *emulator.App, clock *fakeClock) {
	t.Helper()

	done := make(chan error, 1)
	go func() { done <- app.Remote().Pause(t.Context()) }()
	for {
		select {
		case err := <-done:
			if err != nil {
				t.Fatalf("failed to pause: %v", err)
			}
			clock.now = clock.now.Add(time.Minute)
			return
		default:
			app.RunRemote()
		}
	}
}

func TestGameIndicators(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		showFPS bool
		speedUp bool
		always  bool // 常時録画をオンにする
		record  bool // 録画を始める
		want    []string
	}{
		{name: "when nothing to tell, show nothing"},
		// ゲームループを回していないので FPS は 0
		{name: "when FPS is on and speed is doubled, show FPS first", showFPS: true, speedUp: true, want: []string{"FPS 0.0", "▶▶ 2 倍速"}},
		{name: "when FPS is off, show speed only", speedUp: true, want: []string{"▶▶ 2 倍速"}},
		{name: "when always recording is on, show it", always: true, want: []string{"● 常時録画中"}},
		{name: "when both recordings are on, show both", always: true, record: true, want: []string{"● 常時録画中", "● 録画中 0:00"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := &game{app: newRecordableApp(t, tt.always), display: emulator.Display{ShowFPS: tt.showFPS}}
			if tt.record {
				g.app.ToggleRecording()
			}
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
		paused     bool // AI が止めてから、しばらくたっている
		menu       bool
		script     bool // 人が始めた自動操作スクリプトを再生している
		hintLeft   int
		notice     string // 空なら「録画を保存しました」
		noticeLeft int
		want       string
		wantNotice bool
	}{
		{name: "when nothing to tell, empty"},
		{name: "when power is just turned on, show how to open menu", hintLeft: 1, want: hintText},
		{name: "when notice and hint, show notice", hintLeft: 1, noticeLeft: 1, want: "録画を保存しました", wantNotice: true},
		{name: "when notice has line break, show it in one line", notice: "a\nb", noticeLeft: 1, want: "a?b", wantNotice: true},
		{name: "when script is playing, show it before hint", script: true, hintLeft: 1, want: playingText},
		{name: "when remote paused during script, show pause before script and hint", paused: true, script: true, hintLeft: 1, want: pausedText},
		{name: "when remote paused and notice, show notice", paused: true, noticeLeft: 1, want: "録画を保存しました", wantNotice: true},
		{name: "when menu is open over remote pause, empty", paused: true, menu: true},
		{name: "when menu is open, empty", menu: true, hintLeft: 1, noticeLeft: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			clock := &fakeClock{now: time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)}
			g := &game{app: newPlayingApp(t, clock), hintLeft: tt.hintLeft, notice: cmp.Or(tt.notice, "録画を保存しました"), noticeLeft: tt.noticeLeft}
			if tt.script {
				script, err := emulator.ParseScript(strings.NewReader("10 A\n"))
				if err != nil {
					t.Fatalf("failed to parse script: %v", err)
				}
				g.app.Session().PlayScript(script)
			}
			if tt.paused {
				pauseLongAgo(t, g.app, clock)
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
