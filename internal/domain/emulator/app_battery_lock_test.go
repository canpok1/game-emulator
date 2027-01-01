package emulator

import (
	"errors"
	"reflect"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// errLockFake は fakeStorage に返させる、ロックや書き込みのできないフォルダのエラー。
var errLockFake = errors.New("fake folder is not writable")

// newLockApp は st を使う App を作る。.nes は電池付き RAM のあるハード、.gb は無いハードで動く。
// 同じ st で 2 つ作ると、2 つの game-emulator を同時に動かしたのと同じになる。
func newLockApp(st *fakeStorage) *App {
	return NewApp(NewCatalog(batteryFactory{}, fakeFactory{system: machine.SystemGB, ext: ".gb"}), st, AppOptions{Clock: testClock()})
}

func TestAppBatteryLock(t *testing.T) {
	t.Parallel()

	const message = "game.nes を開けません: ほかの game-emulator で開いています"
	tests := []struct {
		name        string
		first       func(a *App) // 先に動かしている App の操作
		path        string       // あとの App にドロップするパス
		wantPath    string       // あとの App が開いている ROM
		wantMessage string
	}{
		{
			name:        "when another app opens same ROM, do not open it",
			first:       func(a *App) { a.Drop([]string{"/r/game.nes"}) },
			path:        "/r/game.nes",
			wantPath:    "/r/before.nes",
			wantMessage: message,
		},
		{
			name: "when another app opens same ROM again, do not open it",
			first: func(a *App) {
				a.Drop([]string{"/r/game.nes"})
				a.Drop([]string{"/r/game.nes"})
			},
			path:        "/r/game.nes",
			wantPath:    "/r/before.nes",
			wantMessage: message,
		},
		{
			name: "when another app power cycles same ROM, do not open it",
			first: func(a *App) {
				a.Drop([]string{"/r/game.nes"})
				_ = a.PowerCycle()
			},
			path:        "/r/game.nes",
			wantPath:    "/r/before.nes",
			wantMessage: message,
		},
		{
			name:     "when another app opens copy in another folder, open it",
			first:    func(a *App) { a.Drop([]string{"/copy/game.nes"}) },
			path:     "/r/game.nes",
			wantPath: "/r/game.nes",
		},
		{
			name: "when another app switched to another ROM, open it",
			first: func(a *App) {
				a.Drop([]string{"/r/game.nes"})
				a.Drop([]string{"/copy/game.nes"})
			},
			path:     "/r/game.nes",
			wantPath: "/r/game.nes",
		},
		{
			name: "when another app switched to ROM without battery, open it",
			first: func(a *App) {
				a.Drop([]string{"/r/game.nes"})
				a.Drop([]string{"/r/nobattery.gb"})
			},
			path:     "/r/game.nes",
			wantPath: "/r/game.nes",
		},
		{
			name: "when another app is closed, open it",
			first: func(a *App) {
				a.Drop([]string{"/r/game.nes"})
				a.Close()
			},
			path:     "/r/game.nes",
			wantPath: "/r/game.nes",
		},
		{
			name:     "when another app opens same ROM without battery, open it",
			first:    func(a *App) { a.Drop([]string{"/r/nobattery.gb"}) },
			path:     "/r/nobattery.gb",
			wantPath: "/r/nobattery.gb",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := newFakeStorage(map[string]string{
				"/r/game.nes": "rom", "/r/before.nes": "rom", "/r/nobattery.gb": "rom", "/copy/game.nes": "rom",
			})
			first, second := newLockApp(st), newLockApp(st)
			tt.first(first)
			second.Drop([]string{"/r/before.nes"})
			second.Drop([]string{tt.path})
			if got := second.ROMPath(); got != tt.wantPath {
				t.Errorf("wrong ROM path\nwant:%q\ngot :%q", tt.wantPath, got)
			}
			if got := second.MenuView(20).Message; got != tt.wantMessage {
				t.Errorf("wrong message\nwant:%q\ngot :%q", tt.wantMessage, got)
			}
			if err := first.TakeError(); err != nil {
				t.Errorf("wrong error of first app\nwant:nil\ngot :%v", err)
			}
		})
	}
}

func TestAppBatteryLockKeepsCurrentGame(t *testing.T) {
	t.Parallel()

	st := newFakeStorage(map[string]string{"/r/game.nes": "rom", "/r/other.nes": "rom"})
	first, second := newLockApp(st), newLockApp(st)
	first.Drop([]string{"/r/game.nes"})
	second.Drop([]string{"/r/other.nes"})
	if err := second.Open("/r/game.nes"); !errors.Is(err, ErrFileLocked) {
		t.Fatalf("wrong error\nwant:%v\ngot :%v", ErrFileLocked, err)
	}
	// 開けなかったあとも、前のゲームのセーブは書けて、ロックもかかったまま
	second.Session().Machine().RunFrame(machine.Input{})
	second.flushBatteryOrLog()
	if got, want := st.files["/r/other.sav"], []byte{1, 0, 0, 0}; !reflect.DeepEqual(got, want) {
		t.Errorf("wrong sav\nwant:%v\ngot :%v", want, got)
	}
	if want := map[string]bool{"/r/game.sav": true, "/r/other.sav": true}; !reflect.DeepEqual(st.locked, want) {
		t.Errorf("wrong locked files\nwant:%v\ngot :%v", want, st.locked)
	}
}

func TestAppBatteryLockUnavailable(t *testing.T) {
	t.Parallel()

	st := newFakeStorage(map[string]string{"/r/game.nes": "rom"})
	st.lockErr = errLockFake
	a := newLockApp(st)
	if err := a.Open("/r/game.nes"); err != nil {
		t.Fatalf("failed to open ROM: %v", err)
	}
	if err := a.TakeError(); !errors.Is(err, errLockFake) {
		t.Errorf("wrong error\nwant:%v\ngot :%v", errLockFake, err)
	}
	a.Session().Machine().RunFrame(machine.Input{})
	a.Close()
	if got, want := st.files["/r/game.sav"], []byte{1, 0, 0, 0}; !reflect.DeepEqual(got, want) {
		t.Errorf("wrong sav\nwant:%v\ngot :%v", want, got)
	}
}

// .sav は、ロックしているあいだにだけ書く（外してから書くと、ほかの game-emulator のセーブを消しうる）。
func TestAppBatteryWriteWhileLocked(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		end  func(a *App, st *fakeStorage)
	}{
		{name: "when switched to another ROM, write before unlock", end: func(a *App, _ *fakeStorage) { a.Drop([]string{"/r/other.nes"}) }},
		{name: "when closed, write before unlock", end: func(a *App, _ *fakeStorage) { a.Close() }},
		{
			name: "when first close cannot write, keep lock until next close writes",
			end: func(a *App, st *fakeStorage) {
				st.writeErr = errLockFake
				a.Close()
				st.writeErr = nil
				a.Close()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := newFakeStorage(map[string]string{"/r/game.nes": "rom", "/r/other.nes": "rom"})
			a := newLockApp(st)
			a.Drop([]string{"/r/game.nes"})
			a.Session().Machine().RunFrame(machine.Input{})
			tt.end(a, st)
			if got, want := st.files["/r/game.sav"], []byte{1, 0, 0, 0}; !reflect.DeepEqual(got, want) {
				t.Errorf("wrong sav\nwant:%v\ngot :%v", want, got)
			}
			if len(st.unlockedWrites) != 0 {
				t.Errorf("wrong writes without lock\nwant:none\ngot :%v", st.unlockedWrites)
			}
			if st.locked["/r/game.sav"] {
				t.Errorf("wrong lock after end\nwant:unlocked\ngot :locked")
			}
		})
	}
}
