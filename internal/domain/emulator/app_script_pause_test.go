package emulator

import (
	"context"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// TestRemotePauseAfterScript は、PauseAfter を付けて始めた自動操作スクリプトが終わったときに、ゲームを止めるかを確かめる。
// ゲームループの代わりに、1 ティックに何フレームも進める倍速と同じく StepInTick を続けて呼び、終わったフレームで止まるかを見る。
func TestRemotePauseAfterScript(t *testing.T) {
	t.Parallel()

	const tick = 20 // 1 ティックに進めるフレーム数
	state, err := SaveState(&fakeMachine{frames: 1}, []byte("rom"))
	if err != nil {
		t.Fatalf("failed to make state: %v", err)
	}
	pauseAfter := PlayScriptOptions{PauseAfter: true}
	text := func(text string, opts PlayScriptOptions) func(ctx context.Context, r *Remote) error {
		return func(ctx context.Context, r *Remote) error { return r.PlayScriptText(ctx, text, false, opts) }
	}
	lua := func(ctx context.Context, r *Remote) error { return r.PlayScriptText(ctx, "ok", true, pauseAfter) }
	stopScript := func(ctx context.Context, r *Remote) error { return r.StopScript(ctx) }
	stopped := ScriptEnd{Kind: ScriptStopped, Reason: "done", Where: "script.lua:1"}

	tests := []struct {
		name       string
		program    fakeProgram // Lua のスクリプトの代わりに再生するもの
		play       func(ctx context.Context, r *Remote) error
		during     func(ctx context.Context, r *Remote) error // 1 ティック進めたあとに行うこと
		wantFrames int                                        // 再生を始めてから進んだフレーム数。during があれば、そのあとに進んだフレーム数
		wantPaused bool
		wantPerson bool   // 人のメニューで止まっているか（そうでなければ、メニューは閉じている）
		wantNotice string // ゲームの画面に出す知らせ
	}{
		{
			name:       "when text script ends, pause at its last frame",
			play:       text("3 A\n2 -", pauseAfter),
			wantFrames: 5,
			wantPaused: true,
		},
		{
			name: "when script file ends, pause at its last frame",
			play: func(ctx context.Context, r *Remote) error {
				return r.PlayScript(ctx, "/r/play.txt", pauseAfter)
			},
			wantFrames: 4,
			wantPaused: true,
		},
		{
			name:       "when pause after is not given, keep running",
			play:       text("3 A\n2 -", PlayScriptOptions{}),
			wantFrames: tick,
		},
		{
			name:       "when lua script stops by itself, pause and tell reason",
			program:    fakeProgram{buttons: make([]machine.Buttons, 3), end: stopped},
			play:       lua,
			wantFrames: 3,
			wantPaused: true,
			wantNotice: "自動操作スクリプトが止めました: done（script.lua:1）",
		},
		{
			name:       "when lua script fails, pause and tell error",
			program:    fakeProgram{buttons: make([]machine.Buttons, 3), end: ScriptEnd{Kind: ScriptFailed, Err: errEmptyScript}},
			play:       lua,
			wantFrames: 3,
			wantPaused: true,
			wantNotice: "自動操作スクリプトの誤りで止まりました: " + errEmptyScript.Error(),
		},
		{
			name:       "when lua script ends without any frame, pause at once",
			program:    fakeProgram{end: stopped},
			play:       lua,
			wantFrames: 0,
			wantPaused: true,
			wantNotice: "自動操作スクリプトが止めました: done（script.lua:1）",
		},
		{
			name:       "when remote stops script, pause at once",
			play:       text("30000 A", pauseAfter),
			during:     stopScript,
			wantFrames: 0,
			wantPaused: true,
		},
		{
			name:       "when remote stops script without pause after, keep running",
			play:       text("30000 A", PlayScriptOptions{}),
			during:     stopScript,
			wantFrames: tick,
		},
		{
			name: "when person stops script from menu, keep running",
			play: text("30000 A", pauseAfter),
			during: func(ctx context.Context, r *Remote) error {
				return r.do(ctx, func(a *App) error {
					a.OpenMenu()
					a.Press(MenuKeyDown) // 「自動操作を止める」
					a.Press(MenuKeyEnter)
					return nil
				})
			},
			wantFrames: tick,
		},
		{
			name: "when remote stops script while menu opened by person is open, keep person's menu",
			play: text("30000 A", pauseAfter),
			during: func(ctx context.Context, r *Remote) error {
				if err := r.do(ctx, func(a *App) error { a.OpenMenu(); return nil }); err != nil {
					return err
				}
				return r.StopScript(ctx)
			},
			wantFrames: 0,
			wantPaused: true,
			wantPerson: true,
		},
		{
			name:       "when power cycle ends script, keep running",
			play:       text("30000 A", pauseAfter),
			during:     func(ctx context.Context, r *Remote) error { return r.PowerCycle(ctx) },
			wantFrames: tick,
		},
		{
			name:       "when loading state ends script, keep running",
			play:       text("30000 A", pauseAfter),
			during:     func(ctx context.Context, r *Remote) error { return r.LoadState(ctx, "/r/s.state", "") },
			wantFrames: tick,
		},
		{
			name:       "when state is loaded with script after script with pause after, keep running after it",
			play:       text("3 A", pauseAfter),
			during:     func(ctx context.Context, r *Remote) error { return r.LoadState(ctx, "/r/s.state", "/r/play.txt") },
			wantFrames: tick,
		},
		{
			name: "when remote stops script after it ended and game resumed, keep running",
			play: text("3 A", pauseAfter),
			during: func(ctx context.Context, r *Remote) error {
				if err := r.Resume(ctx); err != nil {
					return err
				}
				return r.StopScript(ctx)
			},
			wantFrames: tick,
		},
		{
			name: "when next script is played without pause after, keep running after it",
			play: text("3 A", pauseAfter),
			during: func(ctx context.Context, r *Remote) error {
				return r.PlayScriptText(ctx, "2 A", false, PlayScriptOptions{})
			},
			wantFrames: tick,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var programs []*fakeProgram
			loader := fakeLuaLoader(func() *fakeProgram { p := tt.program; return &p }, &programs)
			a := openLuaApp(t, map[string]string{"/r/play.txt": "4 A\n", "/r/s.state": string(state)}, loader)
			a.ToggleMenu() // 人のメニューを閉じておく
			run := func(op func(ctx context.Context, r *Remote) error) {
				t.Helper()
				if err := doRemote(t, a, op); err != nil {
					t.Fatalf("failed to operate: %v", err)
				}
			}
			step := func() int {
				before := a.Session().Frames()
				for range tick {
					a.StepInTick(0, false)
				}
				return a.Session().Frames() - before
			}

			run(tt.play)
			got := step()
			if tt.during != nil {
				run(tt.during)
				got = step()
			}

			if got != tt.wantFrames {
				t.Errorf("wrong frames\nwant:%d\ngot :%d", tt.wantFrames, got)
			}
			st := a.windowStatus()
			if st.Paused != tt.wantPaused || st.PausedByPerson != tt.wantPerson || st.MenuVisible != tt.wantPerson || st.Script {
				t.Errorf("wrong status\nwant:paused %v, by person (menu is open) %v, no script\ngot :%#v", tt.wantPaused, tt.wantPerson, st)
			}
			if got := a.TakeNotice(); got != tt.wantNotice {
				t.Errorf("wrong notice\nwant:%q\ngot :%q", tt.wantNotice, got)
			}
		})
	}
}

// doRemote は、外からの操作 op を頼み、終わるまでゲームループの代わりに RunRemote を呼び続ける（フレームは進めない）。
func doRemote(t *testing.T, a *App, op func(ctx context.Context, r *Remote) error) error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- op(t.Context(), a.Remote()) }()
	for {
		select {
		case err := <-done:
			return err
		default:
			a.RunRemote()
		}
	}
}

// TestRemoteWaitScriptWithPauseAfter は、終わると同時にゲームを止める再生を待ったときに、再生の途中で止まったと見誤らずに
// 戻り、続けて次のスクリプトを（resume せずに）再生できるかを確かめる。
func TestRemoteWaitScriptWithPauseAfter(t *testing.T) {
	t.Parallel()

	a := newTestApp(t, true)
	r := a.Remote()
	stop := runLoop(t, a, 0)
	defer stop()
	for i := range 20 {
		if err := r.PlayScriptText(t.Context(), "2 A", false, PlayScriptOptions{PauseAfter: true}); err != nil {
			t.Fatalf("failed to play script; i: %d: %v", i, err)
		}
		if err := r.WaitScript(t.Context()); err != nil {
			t.Fatalf("failed to wait script; i: %d: %v", i, err)
		}
		st, err := r.Status(t.Context())
		if err != nil {
			t.Fatalf("failed to get status: %v", err)
		}
		if !st.Paused || st.PausedByPerson || st.ScriptEnd != "finished" {
			t.Errorf("wrong status\nwant:paused by remote, finished\ngot :%#v", st)
		}
	}
}

// TestShowsRemotePause は、AI がゲームを止めたことを画面に出す時機と、人がメニューを開いて閉じるとゲームに戻ることを確かめる。
func TestShowsRemotePause(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		noPause     bool
		after       time.Duration // 止めてから過ぎた時間
		during      func(a *App)  // 時間が過ぎたあとに行うこと
		want        bool
		wantRunning bool
		wantMenu    bool
	}{
		{name: "when not paused, hide", noPause: true, after: time.Hour, wantRunning: true},
		{name: "when just paused, hide not to flicker between scripts", after: remotePauseShownAfter - time.Millisecond},
		{name: "when paused for a while, show", after: remotePauseShownAfter, want: true},
		{name: "when paused again, keep showing", after: remotePauseShownAfter, during: func(a *App) { a.pauseByRemote() }, want: true},
		{name: "when person opens menu, hide and stay paused by menu", after: time.Hour, during: func(a *App) { a.OpenMenu() }, wantMenu: true},
		{
			name:        "when person opens and closes menu, go back to game",
			after:       time.Hour,
			during:      func(a *App) { a.ToggleMenu(); a.ToggleMenu() },
			wantRunning: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestApp(t, true)
			now := testClock().now
			a.remote.now = func() time.Time { return now }
			if !tt.noPause {
				a.pauseByRemote()
			}
			now = now.Add(tt.after)
			if tt.during != nil {
				tt.during(a)
			}

			if got := a.ShowsRemotePause(); got != tt.want {
				t.Errorf("wrong shown\nwant:%v\ngot :%v", tt.want, got)
			}
			if a.Running() != tt.wantRunning || a.MenuVisible() != tt.wantMenu {
				t.Errorf("wrong state\nwant:running %v, menu %v\ngot :running %v, menu %v", tt.wantRunning, tt.wantMenu, a.Running(), a.MenuVisible())
			}
		})
	}
}
