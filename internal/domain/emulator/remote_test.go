package emulator

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// runLoop は a のゲームループ（ウィンドウ版の Update と同じ順に RunRemote と Step）を別の goroutine で回す。
// hand は手で押しているボタン。返す関数でループを止める。止めるまで a に直接触らない。
func runLoop(t *testing.T, a *App, hand machine.Buttons) (stop func()) {
	t.Helper()
	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		ticker := time.NewTicker(time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
			}
			a.RunRemote()
			if a.Running() {
				a.Step(hand)
			}
		}
	})
	return func() {
		close(done)
		wg.Wait()
	}
}

// fakeMachineOf は a が回している偽のハードを返す。
func fakeMachineOf(t *testing.T, a *App) *fakeMachine {
	t.Helper()
	m, ok := a.Session().Machine().(*fakeMachine)
	if !ok {
		t.Fatalf("machine is not fake: %T", a.Session().Machine())
	}
	return m
}

func TestParseButtons(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		names   []string
		want    machine.Buttons
		wantErr bool
	}{
		{
			name:  "when names are in any case, combine them",
			names: []string{"a", " Right ", "START"},
			want:  machine.Buttons(machine.ButtonA | machine.ButtonRight | machine.ButtonStart),
		},
		{
			name:  "when names are empty, no button",
			names: nil,
			want:  0,
		},
		{
			name:    "when name is unknown, fail",
			names:   []string{"A", "TURBO"},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseButtons(tt.names)
			if (err != nil) != tt.wantErr {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if got != tt.want {
				t.Errorf("wrong buttons\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestButtonNames(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		buttons machine.Buttons
		want    []string
	}{
		{
			name:    "when buttons are pressed, list them in fixed order",
			buttons: machine.Buttons(machine.ButtonA | machine.ButtonB | machine.ButtonRight | machine.ButtonStart),
			want:    []string{"RIGHT", "START", "B", "A"},
		},
		{
			name:    "when no button is pressed, return empty list",
			buttons: 0,
			want:    []string{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := ButtonNames(tt.buttons); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong names\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestRemotePress(t *testing.T) {
	t.Parallel()

	a := machine.Buttons(machine.ButtonA)
	b := machine.Buttons(machine.ButtonB)
	tests := []struct {
		name       string
		open       bool
		menu       bool
		remoteMenu bool // AI がメニューを開いた
		script     bool
		buttons    machine.Buttons
		duration   time.Duration
		hand       machine.Buttons
		wantErr    error
		wantPads   int // A を押していたフレームの数（偽のハードは 60 fps）
	}{
		{
			name:     "when game is running, press buttons for duration and release",
			open:     true,
			buttons:  a,
			duration: 50 * time.Millisecond,
			wantPads: 3,
		},
		{
			name:     "when duration is shorter than a frame, press for one frame",
			open:     true,
			buttons:  a,
			duration: time.Millisecond,
			wantPads: 1,
		},
		{
			name:     "when hand presses other button, press both",
			open:     true,
			buttons:  a,
			duration: 50 * time.Millisecond,
			hand:     b,
			wantPads: 3,
		},
		{
			name:     "when no ROM is open, fail",
			buttons:  a,
			duration: 50 * time.Millisecond,
			wantErr:  errRemoteNotRunning,
		},
		{
			name:     "when menu opened by person is open, fail and tell to wait",
			open:     true,
			menu:     true,
			buttons:  a,
			duration: 50 * time.Millisecond,
			wantErr:  errRemotePersonMenu,
		},
		{
			name:       "when menu opened by remote is open, fail",
			open:       true,
			remoteMenu: true,
			buttons:    a,
			duration:   50 * time.Millisecond,
			wantErr:    errRemotePaused,
		},
		{
			name:     "when autoplay script is playing, fail",
			open:     true,
			script:   true,
			buttons:  a,
			duration: 50 * time.Millisecond,
			wantErr:  errRemoteScript,
		},
		{
			name:     "when no button is given, fail",
			open:     true,
			duration: 50 * time.Millisecond,
			wantErr:  errRemoteNoButton,
		},
		{
			name:     "when duration is too long, fail",
			open:     true,
			buttons:  a,
			duration: MaxPressDuration + time.Millisecond,
			wantErr:  errRemoteDuration,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			app := newTestApp(t, tt.open)
			if tt.menu {
				app.OpenMenu()
			}
			if tt.remoteMenu {
				openRemoteMenu(t, app)
			}
			if tt.script {
				script, err := ParseScript(strings.NewReader("1000 A\n"))
				if err != nil {
					t.Fatalf("failed to parse script: %v", err)
				}
				app.Session().PlayScript(script)
			}
			stop := runLoop(t, app, tt.hand)
			err := app.Remote().Press(t.Context(), tt.buttons, tt.duration)
			if err == nil {
				waitFrames(t, app.Remote(), 2) // 離したあとのフレームも進める
			}
			stop()
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if app.Remote().Buttons() != 0 {
				t.Errorf("wrong remote buttons after press\nwant:0\ngot :%#v", app.Remote().Buttons())
			}
			if !tt.open || tt.wantErr != nil {
				return
			}
			pressed := 0
			for _, p := range fakeMachineOf(t, app).pads {
				if p.Has(machine.ButtonA) {
					pressed++
				}
				if p&tt.hand != tt.hand {
					t.Errorf("wrong pad, hand is not pressed\nwant:%#v\ngot :%#v", tt.hand, p)
				}
			}
			if pressed != tt.wantPads {
				t.Errorf("wrong pressed frames\nwant:%v\ngot :%v", tt.wantPads, pressed)
			}
		})
	}
}

func TestRemotePressStopsWhenMenuOpens(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		open    func(ctx context.Context, r *Remote) error
		wantErr error
	}{
		{
			name:    "when remote pauses, release and tell to resume",
			open:    func(ctx context.Context, r *Remote) error { return r.Pause(ctx) },
			wantErr: errRemotePaused,
		},
		{
			name: "when person opens menu, release and tell to wait",
			// 人が Esc を押したのと同じことを、ゲームループで行う
			open: func(ctx context.Context, r *Remote) error {
				return r.do(ctx, func(a *App) error { a.OpenMenu(); return nil })
			},
			wantErr: errRemotePersonMenu,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			app := newTestApp(t, true)
			r := app.Remote()
			stop := runLoop(t, app, 0)
			errc := make(chan error, 1)
			go func() { errc <- r.Press(t.Context(), machine.Buttons(machine.ButtonA), MaxPressDuration) }()
			waitPressed(t, r)
			if err := tt.open(t.Context(), r); err != nil {
				t.Fatalf("failed to open menu: %v", err)
			}
			err := <-errc
			stop()
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if r.Buttons() != 0 {
				t.Errorf("wrong remote buttons\nwant:0\ngot :%#v", r.Buttons())
			}
		})
	}
}

func TestRemoteWaitScript(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		script  string
		during  func(ctx context.Context, r *Remote) error // 再生を始めたあとに行うこと
		cancel  bool                                       // 待つ前に ctx を取り消す
		wantErr error
	}{
		{name: "when script ends, return", script: "5 A"},
		{
			name:   "when script is stopped, return",
			script: "30000 A",
			during: func(ctx context.Context, r *Remote) error { return r.StopScript(ctx) },
		},
		{
			name:    "when remote pauses while playing, stop waiting and tell it is paused",
			script:  "30000 A",
			during:  func(ctx context.Context, r *Remote) error { return r.Pause(ctx) },
			wantErr: errRemotePaused,
		},
		{
			name:    "when context is canceled, stop waiting",
			script:  "30000 A",
			cancel:  true,
			wantErr: context.Canceled,
		},
		{
			name:   "when person opens menu while playing, stop waiting and tell to wait",
			script: "30000 A",
			// 人が Esc を押したのと同じことを、ゲームループで行う
			during: func(ctx context.Context, r *Remote) error {
				return r.do(ctx, func(a *App) error { a.OpenMenu(); return nil })
			},
			wantErr: errRemotePersonMenu,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			app := newTestApp(t, true)
			r := app.Remote()
			stop := runLoop(t, app, 0)
			defer stop()
			if err := r.PlayScriptText(t.Context(), tt.script, false, PlayScriptOptions{}); err != nil {
				t.Fatalf("failed to play script: %v", err)
			}
			if tt.during != nil {
				if err := tt.during(t.Context(), r); err != nil {
					t.Fatalf("failed to do during script: %v", err)
				}
			}
			ctx, cancel := context.WithCancel(t.Context())
			if tt.cancel {
				cancel()
			}
			defer cancel()
			if err := r.WaitScript(ctx); !errors.Is(err, tt.wantErr) {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
		})
	}
}

// waitPressed は外からボタンを押すまで待つ。
func waitPressed(t *testing.T, r *Remote) {
	t.Helper()
	for r.Buttons() == 0 {
		select {
		case <-t.Context().Done():
			t.Fatal("buttons are not pressed")
		case <-time.After(time.Millisecond):
		}
	}
}

// waitFrames は Step をあと n 回行うまで待つ。
func waitFrames(t *testing.T, r *Remote, n uint64) {
	t.Helper()
	if err := r.waitFrames(t.Context(), r.drawnFrames()+n); err != nil {
		t.Fatalf("failed to wait frames: %v", err)
	}
}

func TestRemoteHold(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, true)
	r := app.Remote()
	stop := runLoop(t, app, machine.Buttons(machine.ButtonA))
	if err := r.Hold(t.Context(), machine.Buttons(machine.ButtonB)); err != nil {
		t.Fatalf("failed to hold: %v", err)
	}
	waitFrames(t, r, 2)
	if err := r.Hold(t.Context(), 0); err != nil {
		t.Fatalf("failed to release: %v", err)
	}
	waitFrames(t, r, 2)
	stop()
	pads := fakeMachineOf(t, app).pads
	both := machine.Buttons(machine.ButtonA | machine.ButtonB)
	if !slices.Contains(pads, both) {
		t.Errorf("wrong pads, held button is not pressed with hand\nwant:%#v in it\ngot :%#v", both, pads)
	}
	if last := pads[len(pads)-1]; last != machine.Buttons(machine.ButtonA) {
		t.Errorf("wrong last pad\nwant:%#v\ngot :%#v", machine.Buttons(machine.ButtonA), last)
	}
}

// TestRemoteOperations は、メニューでできる操作を外から頼んだときの結果を確かめる。ケースごとに ROM を開いた App を作り、
// setup で状態を整えてから（ゲームループを回す前に）、op を頼む。
func TestRemoteOperations(t *testing.T) {
	t.Parallel()

	held := machine.Buttons(machine.ButtonB)
	tests := []struct {
		name        string
		noROM       bool
		noClock     bool
		setup       func(t *testing.T, a *App)
		op          func(ctx context.Context, r *Remote) error
		wantErr     error // errors.Is で比べる
		wantSomeErr bool  // エラーであればよい
		check       func(t *testing.T, a *App)
	}{
		{
			name:    "when pause without ROM, fail",
			noROM:   true,
			op:      func(ctx context.Context, r *Remote) error { return r.Pause(ctx) },
			wantErr: errRemoteNotRunning,
		},
		{
			name:    "when hold without ROM, fail",
			noROM:   true,
			op:      func(ctx context.Context, r *Remote) error { return r.Hold(ctx, held) },
			wantErr: errRemoteNotRunning,
		},
		{
			name:        "when open missing ROM, fail and keep running ROM",
			op:          func(ctx context.Context, r *Remote) error { return r.OpenPath(ctx, "/r/missing.nes") },
			wantSomeErr: true,
			check:       wantROM("/r/fake.nes"),
		},
		{
			name:  "when open ROM, run it",
			noROM: true,
			op:    func(ctx context.Context, r *Remote) error { return r.OpenPath(ctx, "/r/fake.nes") },
			check: wantROM("/r/fake.nes"),
		},
		{
			name:    "when set speed without ROM, fail",
			noROM:   true,
			op:      func(ctx context.Context, r *Remote) error { return r.SetSpeed(ctx, 2) },
			wantErr: errRemoteNotRunning,
		},
		{
			name:    "when set speed not in menu, fail and keep speed",
			op:      func(ctx context.Context, r *Remote) error { return r.SetSpeed(ctx, 3) },
			wantErr: errRemoteSpeed,
			check:   wantSpeed(1),
		},
		{
			name:  "when set speed, change it and show it in status",
			op:    func(ctx context.Context, r *Remote) error { return r.SetSpeed(ctx, 20) },
			check: wantSpeed(20),
		},
		{
			name:    "when set speed while person opened menu, fail and keep speed",
			setup:   openPersonMenu,
			op:      func(ctx context.Context, r *Remote) error { return r.SetSpeed(ctx, 2) },
			wantErr: errRemotePersonMenu,
			check:   wantSpeed(1),
		},
		{
			name:  "when set speed while AI opened menu, change it",
			setup: openRemoteMenu,
			op:    func(ctx context.Context, r *Remote) error { return r.SetSpeed(ctx, 2) },
			check: wantSpeed(2),
		},
		{
			name: "when pause, stop game without opening menu",
			op:   func(ctx context.Context, r *Remote) error { return r.Pause(ctx) },
			check: func(t *testing.T, a *App) {
				t.Helper()
				if st := a.windowStatus(); !st.Paused || st.PausedByPerson || st.MenuVisible || a.Running() {
					t.Errorf("wrong status after pause\ngot :%#v", st)
				}
			},
		},
		{
			name:  "when resume while menu opened by remote is open, close menu",
			setup: openRemoteMenu,
			op:    func(ctx context.Context, r *Remote) error { return r.Resume(ctx) },
			check: wantRunning,
		},
		{
			name:    "when hold while paused by remote, fail",
			setup:   pauseByRemote,
			op:      func(ctx context.Context, r *Remote) error { return r.Hold(ctx, held) },
			wantErr: errRemotePaused,
		},
		{
			name:  "when set speed while paused by remote, change it and stay paused",
			setup: pauseByRemote,
			op:    func(ctx context.Context, r *Remote) error { return r.SetSpeed(ctx, 2) },
			check: func(t *testing.T, a *App) {
				t.Helper()
				wantSpeed(2)(t, a)
				if a.Running() {
					t.Error("wrong running\nwant:false\ngot :true")
				}
			},
		},
		{
			name:  "when open ROM while paused by remote, run it",
			setup: pauseByRemote,
			op:    func(ctx context.Context, r *Remote) error { return r.OpenPath(ctx, "/r/fake.nes") },
			check: wantRunning,
		},
		{
			name:  "when power cycle while paused by remote, run it",
			setup: pauseByRemote,
			op:    func(ctx context.Context, r *Remote) error { return r.PowerCycle(ctx) },
			check: wantRunning,
		},
		{
			name:  "when play script while paused by remote, run it",
			setup: pauseByRemote,
			op: func(ctx context.Context, r *Remote) error {
				return r.PlayScript(ctx, "/r/play.txt", PlayScriptOptions{})
			},
			check: wantRunning,
		},
		{
			name:  "when load state while paused by remote, run it",
			setup: func(t *testing.T, a *App) { t.Helper(); saveStates(1)(t, a); pauseByRemote(t, a) },
			op: func(ctx context.Context, r *Remote) error {
				return r.LoadState(ctx, "/r/fake-20261211-120304.state", "")
			},
			check: wantRunning,
		},
		{
			name:    "when hold while menu opened by remote is open, fail",
			setup:   openRemoteMenu,
			op:      func(ctx context.Context, r *Remote) error { return r.Hold(ctx, held) },
			wantErr: errRemotePaused,
		},
		{
			name:    "when hold while menu opened by person is open, fail and tell to wait",
			setup:   openPersonMenu,
			op:      func(ctx context.Context, r *Remote) error { return r.Hold(ctx, held) },
			wantErr: errRemotePersonMenu,
		},
		{
			name:    "when resume while menu opened by person is open, fail and keep menu",
			setup:   openPersonMenu,
			op:      func(ctx context.Context, r *Remote) error { return r.Resume(ctx) },
			wantErr: errRemotePersonMenu,
			check:   wantPersonMenu,
		},
		{
			name:    "when open ROM while menu opened by person is open, fail and keep menu",
			setup:   openPersonMenu,
			op:      func(ctx context.Context, r *Remote) error { return r.OpenPath(ctx, "/r/fake.nes") },
			wantErr: errRemotePersonMenu,
			check:   wantPersonMenu,
		},
		{
			name:    "when power cycle while menu opened by person is open, fail and keep menu",
			setup:   openPersonMenu,
			op:      func(ctx context.Context, r *Remote) error { return r.PowerCycle(ctx) },
			wantErr: errRemotePersonMenu,
			check:   wantPersonMenu,
		},
		{
			name:  "when play script while menu opened by person is open, fail and keep menu",
			setup: openPersonMenu,
			op: func(ctx context.Context, r *Remote) error {
				return r.PlayScript(ctx, "/r/play.txt", PlayScriptOptions{})
			},
			wantErr: errRemotePersonMenu,
			check:   wantPersonMenu,
		},
		{
			name:  "when load state while menu opened by person is open, fail and keep menu",
			setup: func(t *testing.T, a *App) { t.Helper(); saveStates(1)(t, a); openPersonMenu(t, a) },
			op: func(ctx context.Context, r *Remote) error {
				return r.LoadState(ctx, "/r/fake-20261211-120304.state", "")
			},
			wantErr: errRemotePersonMenu,
			check:   wantPersonMenu,
		},
		{
			name:  "when pause while menu opened by person is open, keep it as person's menu",
			setup: openPersonMenu,
			op:    func(ctx context.Context, r *Remote) error { return r.Pause(ctx) },
			check: wantPersonMenu,
		},
		{
			name: "when pause then resume, go back to game",
			op: func(ctx context.Context, r *Remote) error {
				if err := r.Pause(ctx); err != nil {
					return err
				}
				return r.Resume(ctx)
			},
			check: wantRunning,
		},
		{
			name:    "when hold while autoplay script is playing, fail",
			setup:   playScript("/r/play.txt"),
			op:      func(ctx context.Context, r *Remote) error { return r.Hold(ctx, held) },
			wantErr: errRemoteScript,
		},
		{
			name: "when save state, write state next to ROM",
			op: func(ctx context.Context, r *Remote) error {
				path, err := r.SaveState(ctx)
				if err == nil && path != "/r/fake-20261211-120304.state" {
					return fmt.Errorf("wrong path: %v: %w", path, errWrongResult)
				}
				return err
			},
			check: wantFile("/r/fake-20261211-120304.state"),
		},
		{
			name:    "when save state without clock, fail",
			noClock: true,
			op: func(ctx context.Context, r *Remote) error {
				_, err := r.SaveState(ctx)
				return err
			},
			wantErr: errRemoteNoStateClock,
		},
		{
			name: "when list states, return this ROM's dated states newest first, then others by name",
			setup: func(t *testing.T, a *App) {
				t.Helper()
				saveStates(2)(t, a)
				for _, p := range []string{"/r/b.state", "/r/a.state", "/r/fake.txt"} {
					if err := a.st.WriteFile(p, nil); err != nil {
						t.Fatalf("failed to write file: %v", err)
					}
				}
			},
			op: func(ctx context.Context, r *Remote) error {
				paths, err := r.ListStates(ctx)
				if want := []string{"/r/fake-20261211-120304-2.state", "/r/fake-20261211-120304.state", "/r/a.state", "/r/b.state"}; err == nil && !reflect.DeepEqual(paths, want) {
					return fmt.Errorf("wrong paths: %#v: %w", paths, errWrongResult)
				}
				return err
			},
		},
		{
			name:  "when load state with script, load and play script and release held buttons",
			setup: func(t *testing.T, a *App) { t.Helper(); saveStates(1)(t, a); holdButtons(held)(t, a) },
			op: func(ctx context.Context, r *Remote) error {
				return r.LoadState(ctx, "/r/fake-20261211-120304.state", "/r/play.txt")
			},
			check: func(t *testing.T, a *App) {
				t.Helper()
				st := a.windowStatus()
				if !st.Script || st.ScriptTotal != 5 || a.Remote().Buttons() != 0 {
					t.Errorf("wrong status after load\ngot :%#v, buttons %#v", st, a.Remote().Buttons())
				}
			},
		},
		{
			name:  "when load state with missing script, fail without loading",
			setup: saveStates(1),
			op: func(ctx context.Context, r *Remote) error {
				return r.LoadState(ctx, "/r/fake-20261211-120304.state", "/r/missing.txt")
			},
			wantSomeErr: true,
			check: func(t *testing.T, a *App) {
				t.Helper()
				if m := fakeMachineOf(t, a); m.loadData != nil {
					t.Errorf("wrong state, it is loaded\ngot :%q", m.loadData)
				}
			},
		},
		{
			name:  "when stop script, stop it",
			setup: playScript("/r/play.txt"),
			op:    func(ctx context.Context, r *Remote) error { return r.StopScript(ctx) },
			check: func(t *testing.T, a *App) {
				t.Helper()
				if a.Session().Playing() {
					t.Error("wrong playing\nwant:false\ngot :true")
				}
			},
		},
		{
			name:  "when play script from power-on, power cycle and play",
			setup: holdButtons(held),
			op: func(ctx context.Context, r *Remote) error {
				return r.PlayScript(ctx, "/r/play.txt", PlayScriptOptions{FromPowerOn: true})
			},
			check: func(t *testing.T, a *App) {
				t.Helper()
				if !a.Session().Playing() || a.Remote().Buttons() != 0 {
					t.Errorf("wrong script\nwant:playing, no buttons\ngot :%v, %#v", a.Session().Playing(), a.Remote().Buttons())
				}
			},
		},
		{
			name:  "when play script text, play it and release held buttons",
			setup: holdButtons(held),
			op: func(ctx context.Context, r *Remote) error {
				return r.PlayScriptText(ctx, "2 A\n3 -", false, PlayScriptOptions{})
			},
			check: func(t *testing.T, a *App) {
				t.Helper()
				st := a.windowStatus()
				if !st.Script || st.ScriptTotal != 5 || a.Remote().Buttons() != 0 {
					t.Errorf("wrong status after play\ngot :%#v, buttons %#v", st, a.Remote().Buttons())
				}
			},
		},
		{
			name: "when play script text has wrong format, fail",
			op: func(ctx context.Context, r *Remote) error {
				return r.PlayScriptText(ctx, "two A", false, PlayScriptOptions{})
			},
			wantErr: errScriptFormat,
		},
		{
			name: "when play script text has no frame, fail",
			op: func(ctx context.Context, r *Remote) error {
				return r.PlayScriptText(ctx, "# comment only", false, PlayScriptOptions{})
			},
			wantErr: errEmptyScript,
		},
		{
			name: "when play script text has too many lines, fail",
			op: func(ctx context.Context, r *Remote) error {
				return r.PlayScriptText(ctx, strings.Repeat("1 A\n", MaxScriptTextLines+1), false, PlayScriptOptions{})
			},
			wantErr: errRemoteScriptLong,
		},
		{
			name: "when play script text has too many lines with comments, fail",
			op: func(ctx context.Context, r *Remote) error {
				return r.PlayScriptText(ctx, "1 A\n"+strings.Repeat("# comment\n", MaxScriptTextLines), false, PlayScriptOptions{})
			},
			wantErr: errRemoteScriptLong,
		},
		{
			name: "when play script text has max lines, play it",
			op: func(ctx context.Context, r *Remote) error {
				return r.PlayScriptText(ctx, strings.Repeat("1 A\n", MaxScriptTextLines), false, PlayScriptOptions{})
			},
		},
		{
			name: "when play script text is too large, fail",
			op: func(ctx context.Context, r *Remote) error {
				return r.PlayScriptText(ctx, "1 A "+strings.Repeat(" ", MaxScriptTextBytes), false, PlayScriptOptions{})
			},
			wantErr: errRemoteScriptLong,
		},
		{
			name: "when play script text is too long in time, fail",
			op: func(ctx context.Context, r *Remote) error {
				// 偽のハードは 60 fps なので、600 秒は 36000 フレーム
				return r.PlayScriptText(ctx, "36001 A", false, PlayScriptOptions{})
			},
			wantErr: errRemoteScriptLong,
		},
		{
			name:  "when play script text while menu opened by person is open, fail and keep menu",
			setup: openPersonMenu,
			op: func(ctx context.Context, r *Remote) error {
				return r.PlayScriptText(ctx, "2 A", false, PlayScriptOptions{})
			},
			wantErr: errRemotePersonMenu,
			check:   wantPersonMenu,
		},
		{
			name:  "when power cycle, release held buttons",
			setup: holdButtons(held),
			op:    func(ctx context.Context, r *Remote) error { return r.PowerCycle(ctx) },
			check: func(t *testing.T, a *App) {
				t.Helper()
				if a.Remote().Buttons() != 0 {
					t.Errorf("wrong remote buttons after power cycle\nwant:0\ngot :%#v", a.Remote().Buttons())
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := newFakeStorage(map[string]string{"/r/fake.nes": "rom", "/r/play.txt": "5 A\n"})
			opts := AppOptions{}
			if !tt.noClock {
				opts.Clock = testClock()
			}
			a := NewApp(NewCatalog(fakeFactory{system: machine.SystemNES, ext: ".nes"}), st, opts)
			if !tt.noROM {
				if err := a.Open("/r/fake.nes"); err != nil {
					t.Fatalf("failed to open ROM: %v", err)
				}
			}
			if tt.setup != nil {
				tt.setup(t, a)
			}
			stop := runLoop(t, a, 0)
			err := tt.op(t.Context(), a.Remote())
			stop()
			switch {
			case tt.wantSomeErr && err == nil, !tt.wantSomeErr && !errors.Is(err, tt.wantErr):
				t.Fatalf("wrong error\nwant:%v (some error: %v)\ngot :%v", tt.wantErr, tt.wantSomeErr, err)
			}
			if tt.check != nil {
				tt.check(t, a)
			}
		})
	}
}

// errWrongResult は TestRemoteOperations の op が、結果が違うときに返すエラー。
var errWrongResult = errors.New("wrong result")

func wantSpeed(speed int) func(t *testing.T, a *App) {
	return func(t *testing.T, a *App) {
		t.Helper()
		if a.Speed() != speed || a.windowStatus().Speed != speed {
			t.Errorf("wrong speed\nwant:%d\ngot :%d (status: %d)", speed, a.Speed(), a.windowStatus().Speed)
		}
	}
}

func wantROM(path string) func(t *testing.T, a *App) {
	return func(t *testing.T, a *App) {
		t.Helper()
		if a.ROMPath() != path {
			t.Errorf("wrong ROM\nwant:%q\ngot :%q", path, a.ROMPath())
		}
	}
}

func wantFile(path string) func(t *testing.T, a *App) {
	return func(t *testing.T, a *App) {
		t.Helper()
		if _, ok := a.st.(*fakeStorage).files[path]; !ok {
			t.Errorf("wrong files\nwant:%q in it\ngot :%v", path, a.st.(*fakeStorage).files)
		}
	}
}

func playScript(path string) func(t *testing.T, a *App) {
	return func(t *testing.T, a *App) {
		t.Helper()
		if err := a.PlayScript(path, false); err != nil {
			t.Fatalf("failed to play script: %v", err)
		}
	}
}

func saveStates(n int) func(t *testing.T, a *App) {
	return func(t *testing.T, a *App) {
		t.Helper()
		for range n {
			if _, err := a.SaveState(); err != nil {
				t.Fatalf("failed to save state: %v", err)
			}
		}
	}
}

// holdButtons は外からボタンを押したままにし、画面を 1 枚覚えさせる。
func holdButtons(bs machine.Buttons) func(t *testing.T, a *App) {
	return func(t *testing.T, a *App) {
		t.Helper()
		a.remote.Enable()
		a.remote.buttons.Store(uint32(bs))
		a.Step(0)
	}
}

func TestRemoteForgetsScreen(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		op   func(t *testing.T, a *App)
	}{
		{
			name: "when power cycle, forget screen of previous game",
			op: func(t *testing.T, a *App) {
				t.Helper()
				if err := a.PowerCycle(); err != nil {
					t.Fatalf("failed to power cycle: %v", err)
				}
			},
		},
		{
			name: "when load state, forget screen before loading",
			op: func(t *testing.T, a *App) {
				t.Helper()
				saveStates(1)(t, a)
				if err := a.LoadState("/r/fake-20261211-120304.state"); err != nil {
					t.Fatalf("failed to load state: %v", err)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestApp(t, true)
			holdButtons(machine.Buttons(machine.ButtonA))(t, a)
			tt.op(t, a)
			if a.Remote().Screenshot() != nil || a.Remote().Buttons() != 0 {
				t.Errorf("wrong remote\nwant:no screen, no buttons\ngot :screen %v, buttons %#v", a.Remote().Screenshot() != nil, a.Remote().Buttons())
			}
		})
	}
}

func TestRemoteStatusScript(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, true)
	app.st.(*fakeStorage).files["/r/play.txt"] = []byte("100 A\n")
	if err := app.PlayScript("/r/play.txt", false); err != nil {
		t.Fatalf("failed to play script: %v", err)
	}
	for range 3 {
		app.Step(0)
	}
	stop := runLoop(t, app, 0)
	defer stop()
	st, err := app.Remote().Status(t.Context())
	if err != nil {
		t.Fatalf("failed to get status: %v", err)
	}
	// 電源を入れた直後に再生を始めたので、3 回進めるとスクリプトは 2 フレーム目まで使っている（Session.PlayScript）
	if !st.Script || st.ScriptFrame < 2 || st.ScriptTotal != 100 {
		t.Errorf("wrong script progress\nwant:playing, 2 frames or more of 100\ngot :%#v", st)
	}
}

func TestRemoteListROMs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		folder bool
		want   ROMList
	}{
		{
			name:   "when ROM folder is set, list recent and folder ROMs with reasons",
			folder: true,
			want: ROMList{
				Recent:     []string{"/r/a.nes"},
				Folder:     "/g",
				FolderROMs: []string{"/g/a.nes", "/g/bad.nes（開けません: 対応していない形式です）"},
			},
		},
		{
			name: "when ROM folder is not set, list recent only",
			want: ROMList{Recent: []string{"/r/a.nes"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			app, _ := newROMApp(t, map[string]string{"/r/a.nes": "rom", "/g/a.nes": "rom", "/g/bad.nes": "bad"})
			if err := app.Open("/r/a.nes"); err != nil {
				t.Fatalf("failed to open ROM: %v", err)
			}
			if tt.folder {
				app.setROMDir("/g")
			}
			stop := runLoop(t, app, 0)
			defer stop()
			list, err := app.Remote().ListROMs(t.Context())
			if err != nil {
				t.Fatalf("failed to list roms: %v", err)
			}
			if !reflect.DeepEqual(list, tt.want) {
				t.Errorf("wrong rom list\nwant:%#v\ngot :%#v", tt.want, list)
			}
		})
	}
}

func TestRemoteTimeoutDoesNotRunLater(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, true)
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	// ゲームループを回していないので、頼んだことは終わらない
	if err := app.Remote().Pause(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("wrong error\nwant:%v\ngot :%v", context.DeadlineExceeded, err)
	}
	app.RunRemote()
	if app.MenuVisible() {
		t.Error("wrong menu, abandoned request ran later\nwant:closed\ngot :open")
	}
}

func TestRemoteClosed(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, true)
	holdButtons(machine.Buttons(machine.ButtonA))(t, app)
	// ゲームループが受け取る前に閉じた依頼も断る
	errc := make(chan error, 1)
	go func() { errc <- app.Remote().Pause(t.Context()) }()
	for len(app.remote.reqs) == 0 {
		time.Sleep(time.Millisecond)
	}
	app.Close()
	if err := <-errc; !errors.Is(err, errRemoteClosed) {
		t.Errorf("wrong error of waiting request\nwant:%v\ngot :%v", errRemoteClosed, err)
	}
	if err := app.Remote().Pause(t.Context()); !errors.Is(err, errRemoteClosed) {
		t.Errorf("wrong error after close\nwant:%v\ngot :%v", errRemoteClosed, err)
	}
	if app.Remote().Buttons() != 0 {
		t.Errorf("wrong buttons after close\nwant:0\ngot :%#v", app.Remote().Buttons())
	}
}

func TestRemoteActive(t *testing.T) {
	t.Parallel()

	clock := testClock()
	app := NewApp(NewCatalog(fakeFactory{system: machine.SystemNES, ext: ".nes"}), newFakeStorage(nil), AppOptions{Clock: clock})
	r := app.Remote()
	if r.Active() {
		t.Error("wrong active before any call\nwant:false\ngot :true")
	}
	_ = r.Screenshot()
	setClock(clock, clock.now.Add(RemoteActiveDuration-time.Second))
	if !r.Active() {
		t.Error("wrong active soon after call\nwant:true\ngot :false")
	}
	setClock(clock, clock.now.Add(time.Second))
	if r.Active() {
		t.Error("wrong active long after call\nwant:false\ngot :true")
	}
	r.buttons.Store(uint32(machine.ButtonA))
	if !r.Active() {
		t.Error("wrong active while buttons are pressed\nwant:true\ngot :false")
	}
}

// openPersonMenu は人がメニューを開いたことにする（閉じているときに Esc を押したのと同じ）。
func openPersonMenu(_ *testing.T, a *App) {
	a.OpenMenu()
}

// openRemoteMenu は AI がメニューを開いたことにする（Remote.OpenPath でフォルダの ROM の一覧を出したとき。ゲームループを回す前に使う）。
func openRemoteMenu(_ *testing.T, a *App) {
	a.OpenMenu()
	a.menuByPerson = false
}

// pauseByRemote は AI がゲームを止めたことにする（Remote.Pause と同じことをする。ゲームループを回す前に使う）。
func pauseByRemote(_ *testing.T, a *App) {
	a.pauseByRemote()
}

// wantRunning はゲームを進めているかを確かめる。
func wantRunning(t *testing.T, a *App) {
	t.Helper()
	if !a.Running() {
		t.Error("wrong running\nwant:true\ngot :false")
	}
}

// wantPersonMenu は人が開いたメニューでゲームを止めたままかを確かめる。
func wantPersonMenu(t *testing.T, a *App) {
	t.Helper()
	if st := a.windowStatus(); !st.Paused || !st.PausedByPerson {
		t.Errorf("wrong status, person's menu is not kept\ngot :%#v", st)
	}
}

func TestRemoteThought(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("あ", MaxThoughtRunes+1)
	tests := []struct {
		name    string
		thought string
		want    string
	}{
		{name: "when thought is short, keep it", thought: "穴を飛び越える", want: "穴を飛び越える"},
		{name: "when thought has newlines and spaces, join them with one space", thought: " 敵がいる\n\n  待つ\t", want: "敵がいる 待つ"},
		{name: "when thought is too long, cut it with ellipsis", thought: long, want: strings.Repeat("あ", MaxThoughtRunes) + "…"},
		{name: "when thought is empty, clear it", thought: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			app := NewApp(NewCatalog(fakeFactory{system: machine.SystemNES, ext: ".nes"}), newFakeStorage(nil), AppOptions{Clock: testClock()})
			r := app.Remote()
			r.SetThought("前の考え")
			r.SetThought(tt.thought)
			if got := r.Thought(); got != tt.want {
				t.Errorf("wrong thought\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}

func TestRemoteThoughtWhenInactive(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		after func(r *Remote) // 使われなくなってから行うこと
		want  string
	}{
		{name: "when AI is no longer active, hide thought", after: func(*Remote) {}, want: ""},
		{name: "when AI comes back, do not show old thought", after: func(r *Remote) { _ = r.Screenshot() }, want: ""},
		{name: "when AI comes back with new thought, show it", after: func(r *Remote) { r.SetThought("次へ進む") }, want: "次へ進む"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			clock := testClock()
			app := NewApp(NewCatalog(fakeFactory{system: machine.SystemNES, ext: ".nes"}), newFakeStorage(nil), AppOptions{Clock: clock})
			r := app.Remote()
			r.SetThought("穴を飛び越える")
			setClock(clock, clock.now.Add(RemoteActiveDuration))
			tt.after(r)
			if got := r.Thought(); got != tt.want {
				t.Errorf("wrong thought\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}

func TestRemoteThoughtExpires(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		elapsed time.Duration   // 考えを出してから過ぎた時間
		after   func(r *Remote) // 時間が過ぎたあとに行うこと
		want    string
	}{
		{name: "when AI keeps operating before thought expires, show it", elapsed: ThoughtDuration - time.Second, after: func(r *Remote) { _ = r.Screenshot() }, want: "穴を飛び越える"},
		{name: "when thought expires while AI keeps operating, hide it", elapsed: ThoughtDuration, after: func(r *Remote) { _ = r.Screenshot() }, want: ""},
		{name: "when new thought is given after expiry, show it", elapsed: ThoughtDuration, after: func(r *Remote) { r.SetThought("次へ進む") }, want: "次へ進む"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			clock := testClock()
			app := NewApp(NewCatalog(fakeFactory{system: machine.SystemNES, ext: ".nes"}), newFakeStorage(nil), AppOptions{Clock: clock})
			r := app.Remote()
			r.SetThought("穴を飛び越える")
			// AI が使い続けている（Active）ことにするため、過ぎる直前にも操作しておく
			setClock(clock, clock.now.Add(tt.elapsed-time.Second))
			_ = r.Screenshot()
			setClock(clock, clock.now.Add(time.Second))
			tt.after(r)
			if got := r.Thought(); got != tt.want {
				t.Errorf("wrong thought\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}

func TestWithoutOpposites(t *testing.T) {
	t.Parallel()

	b := func(bs ...machine.Button) machine.Buttons {
		var out machine.Buttons
		for _, x := range bs {
			out = out.With(x)
		}
		return out
	}
	tests := []struct {
		name string
		in   machine.Buttons
		want machine.Buttons
	}{
		{
			name: "when no opposite directions, keep buttons",
			in:   b(machine.ButtonUp, machine.ButtonLeft, machine.ButtonA),
			want: b(machine.ButtonUp, machine.ButtonLeft, machine.ButtonA),
		},
		{
			name: "when left and right are both pressed, release both",
			in:   b(machine.ButtonLeft, machine.ButtonRight, machine.ButtonUp, machine.ButtonB),
			want: b(machine.ButtonUp, machine.ButtonB),
		},
		{
			name: "when up and down are both pressed, release both",
			in:   b(machine.ButtonUp, machine.ButtonDown, machine.ButtonRight),
			want: b(machine.ButtonRight),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := withoutOpposites(tt.in); got != tt.want {
				t.Errorf("wrong buttons\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestAppStepCombinesButtons(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		hand   machine.Buttons
		remote machine.Buttons
		want   machine.Buttons
	}{
		{
			name:   "when hand and remote press different buttons, press both",
			hand:   machine.Buttons(machine.ButtonA),
			remote: machine.Buttons(machine.ButtonRight),
			want:   machine.Buttons(machine.ButtonA | machine.ButtonRight),
		},
		{
			name:   "when hand and remote press opposite directions, release both",
			hand:   machine.Buttons(machine.ButtonLeft | machine.ButtonB),
			remote: machine.Buttons(machine.ButtonRight),
			want:   machine.Buttons(machine.ButtonB),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestApp(t, true)
			a.remote.buttons.Store(uint32(tt.remote))
			a.Step(tt.hand)
			if got := fakeMachineOf(t, a).lastIn.Pads[0]; got != tt.want {
				t.Errorf("wrong pad\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestAppStepRemoteButtons(t *testing.T) {
	t.Parallel()

	aButton := machine.Buttons(machine.ButtonA)
	// playOneFrame は A を 1 フレームだけ入れるスクリプトを再生する。byRemote なら AI が始めたことにする
	playOneFrame := func(a *App, byRemote bool) error {
		script, err := ParseScript(strings.NewReader("1 A\n"))
		if err != nil {
			return err
		}
		if err := a.playScript(autoplay{text: script}, PlayScriptOptions{}); err != nil {
			return err
		}
		a.scriptByRemote = byRemote
		return nil
	}
	tests := []struct {
		name     string
		start    func(a *App) error
		want     machine.Buttons // 1 回目の Step のあとの StepRemoteButtons
		wantNow  machine.Buttons // 1 回目の Step のあとの RemoteButtons
		wantNext machine.Buttons // 2 回目の Step のあとの StepRemoteButtons
	}{
		{
			name: "when AI presses for one frame, show it for that step though it is released",
			start: func(a *App) error {
				a.remote.buttons.Store(uint32(aButton))
				a.remote.releaseAt = a.remote.frames + 1
				return nil
			},
			want: aButton,
		},
		{
			name:  "when AI's script ends on its frame, show its last buttons",
			start: func(a *App) error { return playOneFrame(a, true) },
			want:  aButton,
		},
		{
			name:  "when person's script plays, do not show its buttons",
			start: func(a *App) error { return playOneFrame(a, false) },
			want:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestApp(t, true)
			// 電源を入れた直後はスクリプトの入力を 1 回遅らせるので、先に 1 回進めておく
			a.Step(0)
			if err := tt.start(a); err != nil {
				t.Fatalf("failed to start: %v", err)
			}
			a.Step(0)
			if got, gotNow := a.StepRemoteButtons(), a.RemoteButtons(); got != tt.want || gotNow != tt.wantNow {
				t.Errorf("wrong remote buttons\nwant:step %#v, now %#v\ngot :step %#v, now %#v", tt.want, tt.wantNow, got, gotNow)
			}
			a.Step(0)
			if got := a.StepRemoteButtons(); got != tt.wantNext {
				t.Errorf("wrong remote buttons on next step\nwant:%#v\ngot :%#v", tt.wantNext, got)
			}
		})
	}
}

func TestAppStepVisibleFrame(t *testing.T) {
	t.Parallel()

	// fakeMachine の画面は 2×2 で、画素 (x, y) の 4 バイトは (y*2+x)*4 から始まる連番
	tests := []struct {
		name    string
		visible image.Rectangle
		want    []byte // 左上を (0, 0) にした、行の間に隙間のない画素
		wantW   int
	}{
		{
			name:    "when machine has no visible rect, return whole frame",
			visible: image.Rectangle{},
			want:    []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15},
			wantW:   2,
		},
		{
			name:    "when machine has visible rect, return only that part",
			visible: image.Rect(1, 0, 2, 2),
			want:    []byte{4, 5, 6, 7, 12, 13, 14, 15},
			wantW:   1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newTestApp(t, true)
			a.Remote().Enable()
			fakeMachineOf(t, a).visible = tt.visible
			out := a.Step(0)
			if got := out.Frame.Rect.Dx(); got != tt.wantW {
				t.Errorf("wrong frame width\nwant:%v\ngot :%v", tt.wantW, got)
			}
			shot := a.Remote().Screenshot()
			if shot.Rect != image.Rect(0, 0, tt.wantW, 2) || !bytes.Equal(shot.Pix, tt.want) {
				t.Errorf("wrong screenshot\nwant:%v %v\ngot :%v %v", image.Rect(0, 0, tt.wantW, 2), tt.want, shot.Rect, shot.Pix)
			}
		})
	}
}

func TestRemotePressFailsWhenGameRestarts(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, true)
	r := app.Remote()
	stop := runLoop(t, app, 0)
	defer stop()
	errc := make(chan error, 1)
	go func() { errc <- r.Press(t.Context(), machine.Buttons(machine.ButtonA), 200*time.Millisecond) }()
	waitPressed(t, r)
	if err := r.PowerCycle(t.Context()); err != nil {
		t.Fatalf("failed to power cycle: %v", err)
	}
	if err := <-errc; !errors.Is(err, errRemoteReset) {
		t.Errorf("wrong error\nwant:%v\ngot :%v", errRemoteReset, err)
	}
}

func TestRemoteStatusKeepsMenuView(t *testing.T) {
	t.Parallel()

	a := newTestApp(t, true)
	a.OpenMenu()
	a.MenuView(3)
	a.Press(MenuKeyPageDown)
	before := a.MenuView(3)
	st := a.windowStatus()
	if after := a.MenuView(3); !reflect.DeepEqual(after, before) {
		t.Errorf("wrong menu view after status\nwant:%#v\ngot :%#v", before, after)
	}
	if len(st.MenuItems) <= 3 {
		t.Errorf("wrong menu items, not all items\ngot :%#v", st.MenuItems)
	}
}

func TestRemoteScriptStartedByAIOrPerson(t *testing.T) {
	t.Parallel()

	// 人がメニューから再生するのと同じことを、ゲームループで行う
	personPlays := func(ctx context.Context, r *Remote) error {
		return r.do(ctx, func(a *App) error { return a.PlayScript("/r/play.txt", false) })
	}
	tests := []struct {
		name        string
		start       func(ctx context.Context, r *Remote) error
		wantRemote  bool
		wantButtons machine.Buttons
		wantName    string // AI の帯に出すスクリプトの名前（RemoteScript）
	}{
		{
			name: "when AI plays script text, it is AI's script and its buttons are shown without name",
			start: func(ctx context.Context, r *Remote) error {
				return r.PlayScriptText(ctx, "30000 A", false, PlayScriptOptions{})
			},
			wantRemote:  true,
			wantButtons: machine.Buttons(machine.ButtonA),
			wantName:    "",
		},
		{
			name: "when AI plays script file, it is AI's script with file name",
			start: func(ctx context.Context, r *Remote) error {
				return r.PlayScript(ctx, "/r/play.txt", PlayScriptOptions{})
			},
			wantRemote:  true,
			wantButtons: machine.Buttons(machine.ButtonA),
			wantName:    "play.txt",
		},
		{
			name: "when AI loads state with script, it is AI's script with file name",
			start: func(ctx context.Context, r *Remote) error {
				path, err := r.SaveState(ctx)
				if err != nil {
					return err
				}
				return r.LoadState(ctx, path, "/r/play.txt")
			},
			wantRemote:  true,
			wantButtons: machine.Buttons(machine.ButtonA),
			wantName:    "play.txt",
		},
		{
			name:  "when person plays script from menu, it is not AI's script",
			start: personPlays,
		},
		{
			name: "when person plays script after AI, it is not AI's script",
			start: func(ctx context.Context, r *Remote) error {
				if err := r.PlayScriptText(ctx, "30000 A", false, PlayScriptOptions{}); err != nil {
					return err
				}
				return personPlays(ctx, r)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := newFakeStorage(map[string]string{"/r/fake.nes": "rom", "/r/play.txt": "30000 A\n"})
			app := NewApp(NewCatalog(fakeFactory{system: machine.SystemNES, ext: ".nes"}), st, AppOptions{Clock: testClock()})
			if err := app.Open("/r/fake.nes"); err != nil {
				t.Fatalf("failed to open ROM: %v", err)
			}
			r := app.Remote()
			stop := runLoop(t, app, 0)
			defer stop()
			if err := tt.start(t.Context(), r); err != nil {
				t.Fatalf("failed to start script: %v", err)
			}
			waitFrames(t, r, 3)
			var gotRemote, gotStatusOK bool
			var gotButtons machine.Buttons
			var gotStatus RemoteScriptStatus
			if err := r.do(t.Context(), func(a *App) error {
				gotRemote, gotButtons = a.PlayingRemoteScript(), a.RemoteButtons()
				gotStatus, gotStatusOK = a.RemoteScript()
				return nil
			}); err != nil {
				t.Fatalf("failed to read app: %v", err)
			}
			if gotRemote != tt.wantRemote || gotButtons != tt.wantButtons {
				t.Errorf("wrong remote script\nwant:%v, %#v\ngot :%v, %#v", tt.wantRemote, tt.wantButtons, gotRemote, gotButtons)
			}
			// スクリプトは 30000 フレーム（FPS 60 で 500 秒）。経過はゲームループの進み具合で変わるので、進んでいることだけ見る
			if gotStatusOK != tt.wantRemote || gotStatus.Name != tt.wantName {
				t.Errorf("wrong remote script status\nwant:%v, %q\ngot :%v, %q", tt.wantRemote, tt.wantName, gotStatusOK, gotStatus.Name)
			}
			if tt.wantRemote && (gotStatus.Total != 500*time.Second || gotStatus.Elapsed <= 0) {
				t.Errorf("wrong remote script time\nwant:total 500s, elapsed > 0\ngot :total %v, elapsed %v", gotStatus.Total, gotStatus.Elapsed)
			}
			if tt.wantRemote && !r.Active() {
				t.Error("wrong active while AI's script is playing\nwant:true\ngot :false")
			}
		})
	}
}

func TestRemoteActiveWhileRemoteScriptPlays(t *testing.T) {
	t.Parallel()

	clock := testClock()
	app := NewApp(NewCatalog(fakeFactory{system: machine.SystemNES, ext: ".nes"}), newFakeStorage(map[string]string{"/r/fake.nes": "rom"}), AppOptions{Clock: clock})
	if err := app.Open("/r/fake.nes"); err != nil {
		t.Fatalf("failed to open ROM: %v", err)
	}
	r := app.Remote()
	stop := runLoop(t, app, 0)
	defer stop()
	if err := r.PlayScriptText(t.Context(), "30000 A", false, PlayScriptOptions{}); err != nil {
		t.Fatalf("failed to play script: %v", err)
	}
	// 最後に頼まれてから RemoteActiveDuration を過ぎても、AI が始めたスクリプトを再生しているあいだは AI が操作している
	setClock(clock, clock.now.Add(RemoteActiveDuration))
	if !r.Active() {
		t.Error("wrong active long after call while AI's script is playing\nwant:true\ngot :false")
	}
	// メニューで止めているあいだは、最後に頼まれた時刻で決める
	if err := r.do(t.Context(), func(a *App) error {
		a.OpenMenu()
		r.updateState() // do は RunRemote が状態を写すより先に戻りうるので、ここで写す
		return nil
	}); err != nil {
		t.Fatalf("failed to open menu: %v", err)
	}
	setClock(clock, clock.now.Add(RemoteActiveDuration))
	if r.Active() {
		t.Error("wrong active long after call while game is paused\nwant:false\ngot :true")
	}
}
