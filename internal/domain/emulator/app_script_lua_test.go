package emulator

import (
	"context"
	"errors"
	"io/fs"
	"reflect"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// fakeLuaLoader は Lua の代わりに、中身 src で決まる fakeProgram を返す ScriptProgramLoader を作る。
// src が "broken" なら読み込みに失敗し、それ以外は最初の Next で log へ "loaded <name>" を残す。
// programs には読み込んだプログラムを順に足す。
func fakeLuaLoader(newProgram func() *fakeProgram, programs *[]*fakeProgram) ScriptProgramLoader {
	return func(name string, src []byte, env ScriptEnv) (ScriptProgram, error) {
		if string(src) == "broken" {
			return nil, errors.New("syntax error")
		}
		p := newProgram()
		p.log, p.logMsg = env.Log, "loaded "+name
		*programs = append(*programs, p)
		return p, nil
	}
}

// openLuaApp は fakeLuaLoader を使う App で ROM を開き、3 フレーム進めてメニューを開く（openStateApp の Lua 版）。
func openLuaApp(t *testing.T, files map[string]string, loader ScriptProgramLoader) *App {
	t.Helper()
	all := map[string]string{"/r/fake.nes": "rom"}
	for p, s := range files {
		all[p] = s
	}
	a := NewApp(NewCatalog(fakeFactory{system: "nes", ext: ".nes"}), newFakeStorage(all),
		AppOptions{Controls: testControls, ROMChooser: &fakeChooser{}, Clock: testClock(), LoadScriptProgram: loader})
	if err := a.Open("/r/fake.nes"); err != nil {
		t.Fatalf("failed to open ROM: %v", err)
	}
	for range 3 {
		a.Session().Step(0)
	}
	a.OpenMenu()
	a.MenuView(20)
	return a
}

func TestAppPlayLuaScript(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"/r/a.txt":      "1 A\n",
		"/r/b.lua":      "ok",
		"/r/broken.lua": "broken",
	}
	aButton := machine.Buttons(machine.ButtonA)

	tests := []struct {
		name        string
		noLoader    bool
		keys        []MenuKey // 一覧を開いたあとに押すキー
		end         ScriptEnd // プログラムがボタンを使い切ったときの終わり方
		steps       int       // 再生を始めてから進めるフレーム数
		wantItems   []string
		wantMessage string
		wantNotice  string
		wantPlaying bool
		wantLogs    []string
		wantErr     bool
	}{
		{
			name:      "when lua scripts exist, list them with text scripts",
			wantItems: []string{"a.txt", "b.lua", "broken.lua", "戻る"},
		},
		{
			name:        "when lua script is played, play it and keep its logs",
			keys:        []MenuKey{MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyEnter},
			end:         ScriptEnd{Kind: ScriptFinished},
			wantPlaying: true,
			wantLogs:    []string{"loaded b.lua"},
		},
		{
			name:     "when lua script finishes, say nothing",
			keys:     []MenuKey{MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyEnter},
			end:      ScriptEnd{Kind: ScriptFinished},
			steps:    5,
			wantLogs: []string{"loaded b.lua"},
		},
		{
			name:       "when lua script stops, tell reason and where",
			keys:       []MenuKey{MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyEnter},
			end:        ScriptEnd{Kind: ScriptStopped, Reason: "HP low", Where: "b.lua:3"},
			steps:      5,
			wantNotice: "自動操作スクリプトが止めました: HP low（b.lua:3）",
			wantLogs:   []string{"loaded b.lua"},
		},
		{
			name:       "when lua script fails, tell error and log it",
			keys:       []MenuKey{MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyEnter},
			end:        ScriptEnd{Kind: ScriptFailed, Err: errors.New("b.lua:2: boom")},
			steps:      5,
			wantNotice: "自動操作スクリプトの誤りで止まりました: b.lua:2: boom",
			wantLogs:   []string{"loaded b.lua"},
			wantErr:    true,
		},
		{
			name:        "when lua script is broken, show reason and keep game",
			keys:        []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyEnter},
			wantItems:   []string{"電源を入れてから再生する", "いまから再生する", "やめる"},
			wantMessage: "broken.lua を再生できません: 書き方が正しくありません",
			wantErr:     true,
		},
		{
			name:        "when lua is not supported, say so",
			noLoader:    true,
			keys:        []MenuKey{MenuKeyDown, MenuKeyEnter, MenuKeyDown, MenuKeyEnter},
			wantItems:   []string{"電源を入れてから再生する", "いまから再生する", "やめる"},
			wantMessage: "b.lua を再生できません: Lua のスクリプトは再生できません",
			wantErr:     true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var programs []*fakeProgram
			var loader ScriptProgramLoader
			if !tt.noLoader {
				loader = fakeLuaLoader(func() *fakeProgram {
					return &fakeProgram{buttons: []machine.Buttons{aButton, aButton}, end: tt.end}
				}, &programs)
			}
			a := openLuaApp(t, files, loader)
			press(a, keysToScripts...)
			press(a, tt.keys...)
			if tt.wantItems != nil {
				if got := a.MenuView(20).Items; !reflect.DeepEqual(got, tt.wantItems) {
					t.Errorf("wrong items\nwant:%#v\ngot :%#v", tt.wantItems, got)
				}
			}
			if got := a.MenuView(20).Message; got != tt.wantMessage {
				t.Errorf("wrong message\nwant:%q\ngot :%q", tt.wantMessage, got)
			}
			for range tt.steps {
				a.Step(0)
			}
			if got := a.TakeNotice(); got != tt.wantNotice {
				t.Errorf("wrong notice\nwant:%q\ngot :%q", tt.wantNotice, got)
			}
			if a.Session().Playing() != tt.wantPlaying {
				t.Errorf("wrong playing\nwant:%v\ngot :%v", tt.wantPlaying, a.Session().Playing())
			}
			if !reflect.DeepEqual(a.scriptLogs, tt.wantLogs) {
				t.Errorf("wrong logs\nwant:%#v\ngot :%#v", tt.wantLogs, a.scriptLogs)
			}
			if err := a.TakeError(); (err != nil) != tt.wantErr {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			for _, p := range programs {
				if !tt.wantPlaying && p.closed != 1 {
					t.Errorf("wrong close count after end\nwant:1\ngot :%d", p.closed)
				}
			}
		})
	}
}

func TestAppLuaScriptEnd(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		program      func() *fakeProgram
		afterPlay    func(t *testing.T, a *App) // 再生を始めて知らせを取り出したあとにすること
		wantStartMsg string                     // 再生を始めたときの知らせ
		wantEnd      string                     // 最後に終わった理由（ScriptEnd.String）。空なら無い
		wantLogs     []string
		wantClosed   int
	}{
		{
			name:         "when script ends on first frame, tell it on start only once",
			program:      func() *fakeProgram { return &fakeProgram{end: ScriptEnd{Kind: ScriptStopped, Reason: "done"}} },
			afterPlay:    func(_ *testing.T, a *App) { a.Step(0) },
			wantStartMsg: "自動操作スクリプトが止めました: done",
			wantEnd:      "stopped: done",
			wantLogs:     []string{"loaded b.lua"},
			wantClosed:   1,
		},
		{
			name:       "when person stops script, do not tell and keep canceled",
			program:    func() *fakeProgram { return &fakeProgram{buttons: make([]machine.Buttons, 100)} },
			afterPlay:  func(_ *testing.T, a *App) { a.Session().StopScript() },
			wantEnd:    "canceled",
			wantLogs:   []string{"loaded b.lua"},
			wantClosed: 1,
		},
		{
			name:    "when ROM is opened again, close program and forget logs",
			program: func() *fakeProgram { return &fakeProgram{buttons: make([]machine.Buttons, 100)} },
			afterPlay: func(t *testing.T, a *App) {
				t.Helper()
				if err := a.Open("/r/fake.nes"); err != nil {
					t.Fatalf("failed to open ROM again: %v", err)
				}
			},
			wantClosed: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var programs []*fakeProgram
			a := openLuaApp(t, map[string]string{"/r/b.lua": "ok"}, fakeLuaLoader(tt.program, &programs))
			if err := a.PlayScript("/r/b.lua", false); err != nil {
				t.Fatalf("failed to play script: %v", err)
			}
			if got := a.TakeNotice(); got != tt.wantStartMsg {
				t.Errorf("wrong notice on start\nwant:%q\ngot :%q", tt.wantStartMsg, got)
			}
			tt.afterPlay(t, a)
			if got := a.TakeNotice(); got != "" {
				t.Errorf("wrong notice after play\nwant:%q\ngot :%q", "", got)
			}
			st := a.windowStatus()
			if st.ScriptEnd != tt.wantEnd || !reflect.DeepEqual(st.ScriptLogs, tt.wantLogs) {
				t.Errorf("wrong status\nwant:end %q, logs %#v\ngot :end %q, logs %#v", tt.wantEnd, tt.wantLogs, st.ScriptEnd, st.ScriptLogs)
			}
			if len(programs) != 1 || programs[0].closed != tt.wantClosed {
				t.Errorf("wrong close count\nwant:%d\ngot :%#v", tt.wantClosed, programs)
			}
		})
	}
}

func TestAddScriptLog(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		n         int
		wantLen   int
		wantFirst string
	}{
		{name: "when fewer than max, keep all", n: maxScriptLogs - 1, wantLen: maxScriptLogs - 1, wantFirst: "a"},
		{name: "when exactly max, keep all", n: maxScriptLogs, wantLen: maxScriptLogs, wantFirst: "a"},
		{name: "when more than max, keep newest", n: maxScriptLogs + 2, wantLen: maxScriptLogs, wantFirst: "c"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestApp(t, false)
			for i := range tt.n {
				a.addScriptLog(string(rune('a' + i)))
			}
			if len(a.scriptLogs) != tt.wantLen || a.scriptLogs[0] != tt.wantFirst {
				t.Errorf("wrong logs\nwant:%d logs from %q\ngot :%#v", tt.wantLen, tt.wantFirst, a.scriptLogs)
			}
		})
	}
}

func TestRemoteLuaScript(t *testing.T) {
	t.Parallel()

	state, err := SaveState(&fakeMachine{frames: 1}, []byte("rom"))
	if err != nil {
		t.Fatalf("failed to make state: %v", err)
	}
	files := map[string]string{"/r/b.lua": "ok", "/r/broken.lua": "broken", "/r/s.state": string(state)}
	playText := func(text string) func(ctx context.Context, r *Remote) error {
		return func(ctx context.Context, r *Remote) error {
			return r.PlayScriptText(ctx, text, true, PlayScriptOptions{})
		}
	}
	loadState := func(path, script string) func(ctx context.Context, r *Remote) error {
		return func(ctx context.Context, r *Remote) error { return r.LoadState(ctx, path, script) }
	}

	tests := []struct {
		name       string
		op         func(ctx context.Context, r *Remote) error
		noLoader   bool
		wantErr    error
		wantPlayed bool // 偽のプログラムを読み込んで最後まで再生したか
		wantEnd    string
		wantLogs   []string
		wantClosed int // 読み込んだプログラムを閉じた回数（読み込んだときだけ確かめる）
	}{
		{
			name:       "when lua script text is given, play it and show end and logs in status",
			op:         playText("ok"),
			wantPlayed: true,
			wantEnd:    "stopped: done (script.lua:1)",
			wantLogs:   []string{"loaded script.lua"},
			wantClosed: 1,
		},
		{
			name:    "when lua script text is broken, fail",
			op:      playText("broken"),
			wantErr: errScriptFormat,
		},
		{
			name:     "when lua is not supported, fail",
			op:       playText("ok"),
			noLoader: true,
			wantErr:  errLuaUnsupported,
		},
		{
			name:       "when state is loaded with lua script, play it",
			op:         loadState("/r/s.state", "/r/b.lua"),
			wantPlayed: true,
			wantEnd:    "stopped: done (script.lua:1)",
			wantLogs:   []string{"loaded b.lua"},
			wantClosed: 1,
		},
		{
			name:       "when state cannot be loaded, close lua script without playing",
			op:         loadState("/r/missing.state", "/r/b.lua"),
			wantErr:    fs.ErrNotExist,
			wantClosed: 1,
		},
		{
			name:    "when lua script for state is broken, fail",
			op:      loadState("/r/s.state", "/r/broken.lua"),
			wantErr: errScriptFormat,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var programs []*fakeProgram
			var loader ScriptProgramLoader
			if !tt.noLoader {
				loader = fakeLuaLoader(func() *fakeProgram {
					return &fakeProgram{
						buttons: []machine.Buttons{machine.Buttons(machine.ButtonA)},
						end:     ScriptEnd{Kind: ScriptStopped, Reason: "done", Where: "script.lua:1"},
					}
				}, &programs)
			}
			a := openLuaApp(t, files, loader)
			a.ToggleMenu() // 人のメニューを閉じておく
			stop := runLoop(t, a, 0)
			err := tt.op(t.Context(), a.Remote())
			if !errors.Is(err, tt.wantErr) {
				stop()
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if tt.wantPlayed {
				if err := a.Remote().WaitScript(t.Context()); err != nil {
					stop()
					t.Fatalf("failed to wait script: %v", err)
				}
			}
			st, err := a.Remote().Status(t.Context())
			stop()
			if err != nil {
				t.Fatalf("failed to get status: %v", err)
			}
			if st.Script || st.ScriptEnd != tt.wantEnd || !reflect.DeepEqual(st.ScriptLogs, tt.wantLogs) {
				t.Errorf("wrong status\nwant:not playing, end %q, logs %#v\ngot :%#v", tt.wantEnd, tt.wantLogs, st)
			}
			if tt.wantPlayed && !a.scriptByRemote {
				t.Errorf("wrong started by\nwant:remote\ngot :person")
			}
			for _, p := range programs {
				if p.closed != tt.wantClosed {
					t.Errorf("wrong close count\nwant:%d\ngot :%d", tt.wantClosed, p.closed)
				}
			}
		})
	}
}

func TestAppLuaScriptReadFile(t *testing.T) {
	t.Parallel()

	files := map[string]string{
		"/r/sub/play.lua":    "ok",
		"/r/sub/img/cmd.png": "sub",
		"/r/img/cmd.png":     "rom folder",
	}
	tests := []struct {
		name string
		play func(t *testing.T, a *App)
		want string
	}{
		{
			name: "when script is a file, read images from its folder",
			play: func(t *testing.T, a *App) {
				t.Helper()
				if err := a.PlayScript("/r/sub/play.lua", false); err != nil {
					t.Fatalf("failed to play script: %v", err)
				}
			},
			want: "sub",
		},
		{
			name: "when script is text from MCP, read images from ROM folder",
			play: func(t *testing.T, a *App) {
				t.Helper()
				a.ToggleMenu()
				stop := runLoop(t, a, 0)
				defer stop()
				if err := a.Remote().PlayScriptText(t.Context(), "ok", true, PlayScriptOptions{}); err != nil {
					t.Fatalf("failed to play script: %v", err)
				}
			},
			want: "rom folder",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var env ScriptEnv
			loader := func(_ string, _ []byte, e ScriptEnv) (ScriptProgram, error) {
				env = e
				return &fakeProgram{buttons: make([]machine.Buttons, 100)}, nil
			}
			a := openLuaApp(t, files, loader)
			tt.play(t, a)
			got, err := env.ReadFile("img/cmd.png")
			if err != nil || string(got) != tt.want {
				t.Errorf("wrong file\nwant:%q\ngot :%q, %v", tt.want, got, err)
			}
			if _, err := env.ReadFile("img/missing.png"); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("wrong error for missing file\nwant:%v\ngot :%v", fs.ErrNotExist, err)
			}
			if _, err := env.ReadFile("../play.lua"); !errors.Is(err, errOutsideScriptFolder) {
				t.Errorf("wrong error for file outside folder\nwant:%v\ngot :%v", errOutsideScriptFolder, err)
			}
		})
	}
}
