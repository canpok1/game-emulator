package emulator

import (
	"errors"
	"io/fs"
	"reflect"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 開いた ROM のメニューで、「自動操作スクリプトを再生...」へ動かすキー。
var keysToScripts = []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter}

func TestAppPlayScript(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"/r/a.txt":      "2 A\n1 -\n",
		"/r/broken.txt": "x A\n",
		"/r/c.TXT":      "1 A\n",
		"/r/empty.txt":  "# memo\n",
		"/r/note.md":    "",
		"/r/sub/b.txt":  "1 A\n",
	}
	listItems := []string{"a.txt", "broken.txt", "c.TXT", "empty.txt", "戻る"}
	startItems := []string{"電源を入れてから再生する", "いまから再生する", "やめる"}

	tests := []struct {
		name        string
		files       map[string]string
		readDirErr  error
		keys        []MenuKey // 一覧を開いたあとに押すキー
		wantItems   []string
		wantMessage string
		wantPlaying bool
		wantFrames  int // ハードの RunFrame の回数（電源を入れ直すと 0 から）
		wantErr     bool
	}{
		{
			name:       "when scripts exist, list .txt files next to ROM",
			files:      files,
			wantItems:  listItems,
			wantFrames: 3,
		},
		{
			name:       "when no script exists, show it",
			wantItems:  []string{"ROM と同じフォルダに .txt・.lua がありません", "戻る"},
			wantFrames: 3,
		},
		{
			name:       "when folder cannot be listed, show it",
			files:      files,
			readDirErr: fs.ErrPermission,
			wantItems:  []string{"フォルダを開けません", "戻る"},
			wantFrames: 3,
			wantErr:    true,
		},
		{
			name:       "when script is chosen, ask where to start",
			files:      files,
			keys:       []MenuKey{MenuKeyEnter},
			wantItems:  startItems,
			wantFrames: 3,
		},
		{
			name:        "when played from power on, restart machine and play",
			files:       files,
			keys:        []MenuKey{MenuKeyEnter, MenuKeyEnter},
			wantPlaying: true,
			wantFrames:  0,
		},
		{
			name:        "when played from now, keep machine and play",
			files:       files,
			keys:        []MenuKey{MenuKeyEnter, MenuKeyDown, MenuKeyEnter},
			wantPlaying: true,
			wantFrames:  3,
		},
		{
			name:       "when cancelled, go back to list",
			files:      files,
			keys:       []MenuKey{MenuKeyEnter, MenuKeyDown, MenuKeyDown, MenuKeyEnter},
			wantItems:  listItems,
			wantFrames: 3,
		},
		{
			name:        "when script is broken, show reason and keep game",
			files:       files,
			keys:        []MenuKey{MenuKeyDown, MenuKeyEnter, MenuKeyEnter},
			wantItems:   startItems,
			wantMessage: "broken.txt を再生できません: 書き方が正しくありません",
			wantFrames:  3,
			wantErr:     true,
		},
		{
			name:        "when script has no frame, show reason and do not restart",
			files:       files,
			keys:        []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter, MenuKeyEnter},
			wantItems:   startItems,
			wantMessage: "empty.txt を再生できません: 操作が書かれていません",
			wantFrames:  3,
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a, st := openStateApp(t, tt.files)
			st.readDirErr = tt.readDirErr
			press(a, keysToScripts...)
			press(a, tt.keys...)
			v := a.MenuView(20)
			if !reflect.DeepEqual(v.Items, tt.wantItems) {
				t.Errorf("wrong items\nwant:%#v\ngot :%#v", tt.wantItems, v.Items)
			}
			if v.Message != tt.wantMessage {
				t.Errorf("wrong message\nwant:%q\ngot :%q", tt.wantMessage, v.Message)
			}
			if a.Session().Playing() != tt.wantPlaying {
				t.Errorf("wrong playing\nwant:%v\ngot :%v", tt.wantPlaying, a.Session().Playing())
			}
			if got := a.Session().Machine().(*fakeMachine).frames; got != tt.wantFrames {
				t.Errorf("wrong frames\nwant:%d\ngot :%d", tt.wantFrames, got)
			}
			if (a.TakeError() != nil) != tt.wantErr {
				t.Errorf("wrong error\nwant:%v", tt.wantErr)
			}
		})
	}
}

func TestAppPlayScriptInput(t *testing.T) {
	t.Parallel()

	a, _ := openStateApp(t, map[string]string{"/r/a.txt": "2 A\n"})
	if err := a.PlayScript("/r/a.txt", false); err != nil {
		t.Fatalf("failed to play script: %v", err)
	}
	if a.MenuVisible() {
		t.Fatalf("wrong menu visible after play\nwant:false\ngot :true")
	}
	m := a.Session().Machine().(*fakeMachine)
	// 再生中は手の入力（B）よりスクリプト（A）を使い、終われば手に戻る
	var got []machine.Buttons
	for range 3 {
		a.Session().Step(machine.Buttons(machine.ButtonB))
		got = append(got, m.lastIn.Pads[0])
	}
	a2, b := machine.Buttons(machine.ButtonA), machine.Buttons(machine.ButtonB)
	want := []machine.Buttons{a2, a2, b}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("wrong inputs\nwant:%v\ngot :%v", want, got)
	}
}

func TestAppStopScript(t *testing.T) {
	t.Parallel()

	a, _ := openStateApp(t, map[string]string{"/r/a.txt": "100 A\n"})
	if err := a.PlayScript("/r/a.txt", false); err != nil {
		t.Fatalf("failed to play script: %v", err)
	}
	a.OpenMenu()
	want := "自動操作を止める"
	if got := a.MenuView(20).Items[1]; got != want {
		t.Fatalf("wrong second item while playing\nwant:%q\ngot :%q", want, got)
	}
	press(a, MenuKeyDown, MenuKeyEnter)
	if a.Session().Playing() || a.MenuVisible() {
		t.Errorf("wrong state after stop\nwant:not playing, menu closed\ngot :playing:%v menu:%v", a.Session().Playing(), a.MenuVisible())
	}
}

func TestAppLoadStateStopsScript(t *testing.T) {
	t.Parallel()

	state, err := SaveState(&fakeMachine{frames: 1}, []byte("rom"))
	if err != nil {
		t.Fatalf("failed to make state: %v", err)
	}
	a, _ := openStateApp(t, map[string]string{"/r/a.txt": "100 A\n", "/r/fake-20261211-090000.state": string(state)})
	if err := a.PlayScript("/r/a.txt", false); err != nil {
		t.Fatalf("failed to play script: %v", err)
	}
	if err := a.LoadState("/r/fake-20261211-090000.state"); err != nil {
		t.Fatalf("failed to load state: %v", err)
	}
	if a.Session().Playing() {
		t.Errorf("wrong playing after load state\nwant:false\ngot :true")
	}
}

func TestAppPlayScriptWithoutROM(t *testing.T) {
	t.Parallel()

	st := newFakeStorage(map[string]string{"/r/a.txt": "1 A\n"})
	a := NewApp(NewCatalog(fakeFactory{system: "nes", ext: ".nes"}), st, AppOptions{})
	if err := a.PlayScript("/r/a.txt", true); err != nil || a.Session() != nil {
		t.Errorf("wrong result without ROM\nwant:<nil>, no session\ngot :%v, %v", err, a.Session())
	}
}

func TestScriptErrorReason(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "when format is wrong, say so", err: errScriptFormat, want: "書き方が正しくありません"},
		{name: "when script has no frame, say so", err: errEmptyScript, want: "操作が書かれていません"},
		{name: "when file does not exist, say so", err: fs.ErrNotExist, want: "ファイルがありません"},
		{name: "when other error, say read failed", err: errors.New("io"), want: "読み書きに失敗しました"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := scriptErrorReason(tt.err); got != tt.want {
				t.Errorf("wrong reason\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}

func TestFramesToDuration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		n    int
		fps  float64
		want time.Duration
	}{
		{name: "when 60 frames at 60 fps, one second", n: 60, fps: 60, want: time.Second},
		{name: "when length is unknown (0 frames), zero", n: 0, fps: 60, want: 0},
		{name: "when fps is zero, zero", n: 60, fps: 0, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := framesToDuration(tt.n, tt.fps); got != tt.want {
				t.Errorf("wrong duration\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
