package emulator

import (
	"context"
	"errors"
	"reflect"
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
		name     string
		open     bool
		menu     bool
		script   bool
		buttons  machine.Buttons
		duration time.Duration
		hand     machine.Buttons
		wantErr  error
		wantPads int // A を押していたフレームの数（偽のハードは 60 fps）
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
			name:     "when menu is open, fail",
			open:     true,
			menu:     true,
			buttons:  a,
			duration: 50 * time.Millisecond,
			wantErr:  errRemotePaused,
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
			if tt.script {
				script, err := ParseScript(strings.NewReader("1000 A\n"))
				if err != nil {
					t.Fatalf("failed to parse script: %v", err)
				}
				app.Session().PlayScript(script)
			}
			stop := runLoop(t, app, tt.hand)
			err := app.Remote().Press(t.Context(), tt.buttons, tt.duration)
			time.Sleep(10 * time.Millisecond) // 離したあとのフレームも進める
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

	app := newTestApp(t, true)
	r := app.Remote()
	stop := runLoop(t, app, 0)
	errc := make(chan error, 1)
	go func() { errc <- r.Press(t.Context(), machine.Buttons(machine.ButtonA), MaxPressDuration) }()
	time.Sleep(20 * time.Millisecond)
	if err := r.Pause(t.Context()); err != nil {
		t.Fatalf("failed to pause: %v", err)
	}
	err := <-errc
	stop()
	if !errors.Is(err, errRemotePaused) {
		t.Errorf("wrong error\nwant:%v\ngot :%v", errRemotePaused, err)
	}
	if r.Buttons() != 0 {
		t.Errorf("wrong remote buttons\nwant:0\ngot :%#v", r.Buttons())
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
	time.Sleep(10 * time.Millisecond)
	if err := r.Hold(t.Context(), 0); err != nil {
		t.Fatalf("failed to release: %v", err)
	}
	time.Sleep(10 * time.Millisecond) // 離したあとのフレームも進める
	if err := r.Pause(t.Context()); err != nil {
		t.Fatalf("failed to pause: %v", err)
	}
	stop()
	pads := fakeMachineOf(t, app).pads
	both := machine.Buttons(machine.ButtonA | machine.ButtonB)
	if len(pads) == 0 || pads[0] != both {
		t.Fatalf("wrong first pad\nwant:%#v\ngot :%#v", both, pads)
	}
	if last := pads[len(pads)-1]; last != machine.Buttons(machine.ButtonA) {
		t.Errorf("wrong last pad\nwant:%#v\ngot :%#v", machine.Buttons(machine.ButtonA), last)
	}
}

func TestRemoteOperations(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, false)
	st := app.st.(*fakeStorage)
	st.files["/r/play.txt"] = []byte("5 A\n")
	r := app.Remote()
	stop := runLoop(t, app, 0)
	defer stop()
	ctx := t.Context()

	if err := r.Pause(ctx); !errors.Is(err, errRemoteNotRunning) {
		t.Errorf("wrong error of pause without ROM\nwant:%v\ngot :%v", errRemoteNotRunning, err)
	}
	if err := r.OpenPath(ctx, "/r/missing.nes"); err == nil {
		t.Error("wrong error of opening missing ROM\nwant:error\ngot :nil")
	}
	if err := r.OpenPath(ctx, "/r/fake.nes"); err != nil {
		t.Fatalf("failed to open ROM: %v", err)
	}
	st1, err := r.Status(ctx)
	if err != nil {
		t.Fatalf("failed to get status: %v", err)
	}
	if want := (WindowStatus{Running: true, ROM: "/r/fake.nes"}); !reflect.DeepEqual(st1, want) {
		t.Errorf("wrong status after open\nwant:%#v\ngot :%#v", want, st1)
	}
	if err := r.Pause(ctx); err != nil {
		t.Fatalf("failed to pause: %v", err)
	}
	st2, err := r.Status(ctx)
	if err != nil {
		t.Fatalf("failed to get status: %v", err)
	}
	if !st2.Paused || st2.MenuTitle != "メニュー - fake.nes" || len(st2.MenuItems) == 0 || st2.MenuItems[0] != "ゲームに戻る" {
		t.Errorf("wrong status after pause\ngot :%#v", st2)
	}
	if err := r.Resume(ctx); err != nil {
		t.Fatalf("failed to resume: %v", err)
	}
	path, err := r.SaveState(ctx)
	if err != nil || path != "/r/fake-20261211-120304.state" {
		t.Fatalf("wrong saved state\nwant:%v\ngot :%v (%v)", "/r/fake-20261211-120304.state", path, err)
	}
	states, err := r.ListStates(ctx)
	if err != nil || !reflect.DeepEqual(states, []string{path}) {
		t.Errorf("wrong states\nwant:%#v\ngot :%#v (%v)", []string{path}, states, err)
	}
	if err := r.LoadState(ctx, path, "/r/missing.txt"); err == nil {
		t.Error("wrong error of loading state with missing script\nwant:error\ngot :nil")
	}
	if err := r.Hold(ctx, machine.Buttons(machine.ButtonB)); err != nil {
		t.Fatalf("failed to hold: %v", err)
	}
	if err := r.LoadState(ctx, path, "/r/play.txt"); err != nil {
		t.Fatalf("failed to load state: %v", err)
	}
	if r.Buttons() != 0 {
		t.Errorf("wrong remote buttons after playing script\nwant:0\ngot :%#v", r.Buttons())
	}
	if err := r.Hold(ctx, machine.Buttons(machine.ButtonB)); !errors.Is(err, errRemoteScript) {
		t.Errorf("wrong error of hold while script\nwant:%v\ngot :%v", errRemoteScript, err)
	}
	if err := r.StopScript(ctx); err != nil {
		t.Fatalf("failed to stop script: %v", err)
	}
	if err := r.PlayScript(ctx, "/r/play.txt", true); err != nil {
		t.Fatalf("failed to play script: %v", err)
	}
	if err := r.PowerCycle(ctx); err != nil {
		t.Fatalf("failed to power cycle: %v", err)
	}
	list, err := r.ListROMs(ctx)
	if err != nil {
		t.Fatalf("failed to list roms: %v", err)
	}
	if want := (ROMList{}); !reflect.DeepEqual(list, want) {
		t.Errorf("wrong rom list without config\nwant:%#v\ngot :%#v", want, list)
	}
}

func TestRemoteListROMs(t *testing.T) {
	t.Parallel()

	app, st := newROMApp(t, nil)
	st.files["/g/a.nes"] = []byte("rom")
	st.files["/g/b.nes"] = []byte("rom")
	if err := app.OpenPath("/g"); err != nil {
		t.Fatalf("failed to open folder: %v", err)
	}
	stop := runLoop(t, app, 0)
	defer stop()
	list, err := app.Remote().ListROMs(t.Context())
	if err != nil {
		t.Fatalf("failed to list roms: %v", err)
	}
	want := ROMList{Folder: "/g", FolderROMs: []string{"/g/a.nes", "/g/b.nes"}}
	if !reflect.DeepEqual(list, want) {
		t.Errorf("wrong rom list\nwant:%#v\ngot :%#v", want, list)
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
	app.Close()
	if err := app.Remote().Pause(t.Context()); !errors.Is(err, errRemoteClosed) {
		t.Errorf("wrong error\nwant:%v\ngot :%v", errRemoteClosed, err)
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
}
