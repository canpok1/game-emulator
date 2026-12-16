package emulator

import (
	"errors"
	"reflect"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// fakeLuaLoader は Lua の代わりに、中身 src で決まる fakeProgram を返す ScriptProgramLoader を作る。
// src が "broken" なら読み込みに失敗し、それ以外は読み込んだときに log へ "loaded <name>" を残す。
// programs には読み込んだプログラムを順に足す。
func fakeLuaLoader(newProgram func() *fakeProgram, programs *[]*fakeProgram) ScriptProgramLoader {
	return func(name string, src []byte, log func(string)) (ScriptProgram, error) {
		if string(src) == "broken" {
			return nil, errors.New("syntax error")
		}
		log("loaded " + name)
		p := newProgram()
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
		AppOptions{Controls: testControls, Clock: testClock(), LoadScriptProgram: loader})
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
			if (a.TakeError() != nil) != tt.wantErr {
				t.Errorf("wrong error\nwant:%v", tt.wantErr)
			}
			for _, p := range programs {
				if !tt.wantPlaying && p.closed != 1 {
					t.Errorf("wrong close count after end\nwant:1\ngot :%d", p.closed)
				}
			}
		})
	}
}

func TestAppLuaScriptEndToldOnce(t *testing.T) {
	t.Parallel()

	var programs []*fakeProgram
	loader := fakeLuaLoader(func() *fakeProgram {
		return &fakeProgram{end: ScriptEnd{Kind: ScriptStopped, Reason: "done"}}
	}, &programs)
	a := openLuaApp(t, map[string]string{"/r/b.lua": "ok"}, loader)
	if err := a.PlayScript("/r/b.lua", false); err != nil {
		t.Fatalf("failed to play script: %v", err)
	}
	// 最初の Next で終わったので、始めたときに知らせる。そのあと進めても 2 回は出さない
	if got, want := a.TakeNotice(), "自動操作スクリプトが止めました: done"; got != want {
		t.Errorf("wrong notice on start\nwant:%q\ngot :%q", want, got)
	}
	a.Step(0)
	if got := a.TakeNotice(); got != "" {
		t.Errorf("wrong notice after step\nwant:%q\ngot :%q", "", got)
	}
}

func TestAddScriptLogKeepsNewest(t *testing.T) {
	t.Parallel()

	a := newTestApp(t, false)
	for i := range maxScriptLogs + 2 {
		a.addScriptLog(string(rune('a' + i)))
	}
	if len(a.scriptLogs) != maxScriptLogs || a.scriptLogs[0] != "c" {
		t.Errorf("wrong logs\nwant:%d logs from \"c\"\ngot :%#v", maxScriptLogs, a.scriptLogs)
	}
}

func TestAppSwitchSessionClosesProgram(t *testing.T) {
	t.Parallel()

	var programs []*fakeProgram
	loader := fakeLuaLoader(func() *fakeProgram {
		return &fakeProgram{buttons: make([]machine.Buttons, 100)}
	}, &programs)
	a := openLuaApp(t, map[string]string{"/r/b.lua": "ok"}, loader)
	if err := a.PlayScript("/r/b.lua", false); err != nil {
		t.Fatalf("failed to play script: %v", err)
	}
	if err := a.Open("/r/fake.nes"); err != nil {
		t.Fatalf("failed to open ROM again: %v", err)
	}
	if len(programs) != 1 || programs[0].closed != 1 {
		t.Errorf("wrong close count after reopen\nwant:1\ngot :%#v", programs)
	}
}

func TestRemotePlayLuaScriptText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		text     string
		noLoader bool
		wantErr  error
		wantEnd  string
		wantLogs []string
	}{
		{
			name:     "when lua script text is given, play it and show end and logs in status",
			text:     "ok",
			wantEnd:  "stopped: done (script.lua:1)",
			wantLogs: []string{"loaded script.lua"},
		},
		{
			name:    "when lua script text is broken, fail",
			text:    "broken",
			wantErr: errScriptFormat,
		},
		{
			name:     "when lua is not supported, fail",
			text:     "ok",
			noLoader: true,
			wantErr:  errLuaUnsupported,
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
			a := openLuaApp(t, nil, loader)
			a.ToggleMenu() // 人のメニューを閉じておく
			stop := runLoop(t, a, 0)
			defer stop()
			err := a.Remote().PlayScriptText(t.Context(), tt.text, true, false)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if err != nil {
				return
			}
			if err := a.Remote().WaitScript(t.Context()); err != nil {
				t.Fatalf("failed to wait script: %v", err)
			}
			st, err := a.Remote().Status(t.Context())
			if err != nil {
				t.Fatalf("failed to get status: %v", err)
			}
			if st.Script || st.ScriptEnd != tt.wantEnd || !reflect.DeepEqual(st.ScriptLogs, tt.wantLogs) {
				t.Errorf("wrong status\nwant:not playing, end %q, logs %#v\ngot :%#v", tt.wantEnd, tt.wantLogs, st)
			}
		})
	}
}
