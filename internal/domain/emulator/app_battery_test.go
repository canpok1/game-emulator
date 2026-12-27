package emulator

import (
	"bytes"
	"errors"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// errBatterySizeFake は fakeBatteryMachine に大きさの違う RAM を戻そうとしたときのエラー。
var errBatterySizeFake = errors.New("fake battery size mismatch")

// fakeBatteryMachine は 4 バイトの電池付き RAM を持つテスト用のハード。RunFrame のたびに RAM の先頭を 1 増やす。
type fakeBatteryMachine struct {
	fakeMachine
	ram   [4]byte
	dirty bool
}

func (f *fakeBatteryMachine) RunFrame(in machine.Input) machine.Output {
	f.ram[0]++
	f.dirty = true
	return f.fakeMachine.RunFrame(in)
}

func (f *fakeBatteryMachine) HasBattery() bool { return true }
func (f *fakeBatteryMachine) BatteryDirty() bool {
	return f.dirty
}

func (f *fakeBatteryMachine) BatteryRAM() []byte {
	f.dirty = false
	return bytes.Clone(f.ram[:])
}

func (f *fakeBatteryMachine) LoadBatteryRAM(data []byte) error {
	if len(data) != len(f.ram) {
		return errBatterySizeFake
	}
	copy(f.ram[:], data)
	f.dirty = false
	return nil
}

// LoadState はステートを戻し、電池付き RAM も書き換わったことにする（NES と同じ）。
func (f *fakeBatteryMachine) LoadState(data []byte) error {
	if err := f.fakeMachine.LoadState(data); err != nil {
		return err
	}
	f.dirty = true
	return nil
}

// batteryFactory は .nes を電池付き RAM のあるハードとして作る。
type batteryFactory struct{}

func (batteryFactory) System() machine.System { return machine.SystemNES }
func (batteryFactory) Extensions() []string   { return []string{".nes"} }
func (batteryFactory) Detect(name string, _ []byte) bool {
	return strings.HasSuffix(name, ".nes")
}

func (batteryFactory) New([]byte, machine.Options) (machine.Machine, error) {
	return &fakeBatteryMachine{}, nil
}

// setClock は時計の時刻を決める。
func setClock(c *fakeClock, t time.Time) { c.now = t }

// newBatteryApp は /r/game.nes を電池付き RAM のあるハードで開いた App を作る。
func newBatteryApp(t *testing.T, files map[string]string) (*App, *fakeStorage, *fakeClock) {
	t.Helper()
	all := map[string]string{"/r/game.nes": "rom"}
	for p, s := range files {
		all[p] = s
	}
	st := newFakeStorage(all)
	clock := testClock()
	a := NewApp(NewCatalog(batteryFactory{}), st, AppOptions{Controls: testControls, ROMChooser: &fakeChooser{}, Clock: clock})
	if err := a.Open("/r/game.nes"); err != nil {
		t.Fatalf("failed to open ROM: %v", err)
	}
	return a, st, clock
}

func batteryRAM(a *App) []byte {
	return bytes.Clone(a.Session().Machine().(*fakeBatteryMachine).ram[:])
}

func TestAppBatteryOpen(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		sav     *string // nil なら .sav を置かない
		wantRAM []byte
		wantErr bool
	}{
		{name: "when sav does not exist, RAM is zero", wantRAM: []byte{0, 0, 0, 0}},
		{name: "when sav exists, load it", sav: ptr("\x01\x02\x03\x04"), wantRAM: []byte{1, 2, 3, 4}},
		{name: "when sav has wrong size, keep RAM and log error", sav: ptr("\x01"), wantRAM: []byte{0, 0, 0, 0}, wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := map[string]string{}
			if tt.sav != nil {
				files["/r/game.sav"] = *tt.sav
			}
			a, _, _ := newBatteryApp(t, files)
			if got := batteryRAM(a); !reflect.DeepEqual(got, tt.wantRAM) {
				t.Errorf("wrong RAM\nwant:%v\ngot :%v", tt.wantRAM, got)
			}
			if err := a.TakeError(); (err != nil) != tt.wantErr {
				t.Errorf("wrong error\nwant error:%v\ngot :%v", tt.wantErr, err)
			}
		})
	}
}

func ptr(s string) *string { return &s }

func TestAppSaveBattery(t *testing.T) {
	t.Parallel()

	start := testClock().now
	tests := []struct {
		name    string
		sav     *string
		steps   int             // Session を進めるフレーム数（RAM が書き換わる）
		ticks   []time.Duration // SaveBattery を呼ぶ時刻（開始から）
		close   bool
		wantSav *string // nil なら .sav が無い
	}{
		{
			name:  "when RAM is not written, do not write sav",
			ticks: []time.Duration{0, 10 * time.Second},
			close: true,
		},
		{
			name:  "when interval has not passed, do not write sav",
			steps: 1,
			ticks: []time.Duration{0, BatterySaveInterval - time.Millisecond},
		},
		{
			name:    "when interval has passed, write sav",
			steps:   1,
			ticks:   []time.Duration{0, BatterySaveInterval},
			wantSav: ptr("\x01\x00\x00\x00"),
		},
		{
			name:    "when closed, write sav",
			steps:   2,
			close:   true,
			wantSav: ptr("\x02\x00\x00\x00"),
		},
		{
			name:    "when sav was broken, never overwrite it",
			sav:     ptr("\x09"),
			steps:   1,
			ticks:   []time.Duration{0, 10 * time.Second},
			close:   true,
			wantSav: ptr("\x09"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := map[string]string{}
			if tt.sav != nil {
				files["/r/game.sav"] = *tt.sav
			}
			a, st, clock := newBatteryApp(t, files)
			for range tt.steps {
				a.Session().Step(0)
			}
			for _, d := range tt.ticks {
				setClock(clock, start.Add(d))
				a.SaveBattery()
			}
			if tt.close {
				a.Close()
			}
			got, ok := st.files["/r/game.sav"]
			switch {
			case tt.wantSav == nil && ok:
				t.Errorf("wrong sav\nwant:none\ngot :%q", got)
			case tt.wantSav != nil && string(got) != *tt.wantSav:
				t.Errorf("wrong sav\nwant:%q\ngot :%q (exists:%v)", *tt.wantSav, got, ok)
			}
		})
	}
}

func TestAppBatterySwitch(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		action  func(a *App) error
		wantSav []byte
		wantRAM []byte // 替えたあとのハードの電池付き RAM
	}{
		{
			name:    "when power cycled, write RAM to sav and new machine reads it",
			action:  func(a *App) error { return a.PowerCycle() },
			wantSav: []byte{1, 0, 0, 0},
			wantRAM: []byte{1, 0, 0, 0},
		},
		{
			name:    "when another ROM is opened, write previous ROM's RAM to its sav",
			action:  func(a *App) error { return a.Open("/r/other.nes") },
			wantSav: []byte{1, 0, 0, 0},
			wantRAM: []byte{0, 0, 0, 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a, st, _ := newBatteryApp(t, map[string]string{"/r/other.nes": "rom"})
			a.Session().Step(0)
			if err := tt.action(a); err != nil {
				t.Fatalf("failed to switch: %v", err)
			}
			if got := st.files["/r/game.sav"]; !reflect.DeepEqual(got, tt.wantSav) {
				t.Errorf("wrong sav\nwant:%v\ngot :%v", tt.wantSav, got)
			}
			if got := batteryRAM(a); !reflect.DeepEqual(got, tt.wantRAM) {
				t.Errorf("wrong RAM after switch\nwant:%v\ngot :%v", tt.wantRAM, got)
			}
		})
	}
}

func TestAppBatteryWriteFailure(t *testing.T) {
	t.Parallel()

	start := testClock().now
	tests := []struct {
		name       string
		fixBefore  bool // Close の前に書き込みを直す
		wantSav    []byte
		wantErrAll bool // Close のあとも TakeError にエラーがある
	}{
		{
			name:      "when write fails once, write again on close after fixed",
			fixBefore: true,
			wantSav:   []byte{1, 0, 0, 0},
		},
		{
			name:       "when write keeps failing, report error again on close",
			wantErrAll: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a, st, clock := newBatteryApp(t, nil)
			a.Session().Step(0)
			st.writeErr = errors.New("disk full")
			a.SaveBattery()
			setClock(clock, start.Add(BatterySaveInterval))
			a.SaveBattery()
			if err := a.TakeError(); err == nil {
				t.Fatalf("wrong error after failed write\nwant:error\ngot :<nil>")
			}
			if tt.fixBefore {
				st.writeErr = nil
			}
			a.Close()
			if got := st.files["/r/game.sav"]; !reflect.DeepEqual(got, tt.wantSav) {
				t.Errorf("wrong sav\nwant:%v\ngot :%v", tt.wantSav, got)
			}
			if err := a.TakeError(); (err != nil) != tt.wantErrAll {
				t.Errorf("wrong error after close\nwant error:%v\ngot :%v", tt.wantErrAll, err)
			}
		})
	}
}

func TestAppBatteryWithoutClock(t *testing.T) {
	t.Parallel()

	state, err := SaveState(&fakeBatteryMachine{fakeMachine: fakeMachine{frames: 9}}, []byte("rom"))
	if err != nil {
		t.Fatalf("failed to make state: %v", err)
	}
	st := newFakeStorage(map[string]string{"/r/game.nes": "rom", "/r/game.sav": "\x05\x00\x00\x00", "/r/s.state": string(state)})
	a := NewApp(NewCatalog(batteryFactory{}), st, AppOptions{})
	if err := a.Open("/r/game.nes"); err != nil {
		t.Fatalf("failed to open ROM: %v", err)
	}
	a.Session().Step(0)
	a.SaveBattery()
	if got := string(st.files["/r/game.sav"]); got != "\x05\x00\x00\x00" {
		t.Errorf("wrong sav after SaveBattery without clock\nwant:%q\ngot :%q", "\x05\x00\x00\x00", got)
	}
	// 控えの名前を決められないので、ステートを読み込まずに元に戻す
	err = a.LoadState("/r/s.state")
	if !errors.Is(err, errBatteryBackup) {
		t.Fatalf("wrong error\nwant:%v\ngot :%v", errBatteryBackup, err)
	}
	if got := stateErrorReason(err); got != ".sav の控えを作れません" {
		t.Errorf("wrong reason\nwant:%q\ngot :%q", ".sav の控えを作れません", got)
	}
	if got := a.Session().Machine().(*fakeBatteryMachine).frames; got != 1 {
		t.Errorf("wrong frames after failed load\nwant:1\ngot :%d", got)
	}
}

func TestAppBatteryLoadStateBackup(t *testing.T) {
	t.Parallel()

	state, err := SaveState(&fakeBatteryMachine{}, []byte("rom"))
	if err != nil {
		t.Fatalf("failed to make state: %v", err)
	}
	tests := []struct {
		name      string
		sav       *string
		wantFiles []string // 読み込んだあとの /r のファイル
	}{
		{
			name:      "when sav exists, back it up before loading state",
			sav:       ptr("\x05\x00\x00\x00"),
			wantFiles: []string{"/r/game-20261211-120304.sav.bak", "/r/game-20261211-120304.state", "/r/game.nes", "/r/game.sav"},
		},
		{
			name:      "when sav does not exist, do not back up",
			wantFiles: []string{"/r/game-20261211-120304.state", "/r/game.nes"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := map[string]string{"/r/game-20261211-120304.state": string(state)}
			if tt.sav != nil {
				files["/r/game.sav"] = *tt.sav
			}
			a, st, _ := newBatteryApp(t, files)
			a.OpenMenu()
			a.MenuView(20)
			press(a, keysToLoadState...)
			press(a, MenuKeyEnter)
			if got, want := a.MenuView(20).Items[0], "いまの進み具合は消えます（.sav は控えを作ります）"; got != want {
				t.Errorf("wrong confirm text\nwant:%q\ngot :%q", want, got)
			}
			if err := a.LoadState("/r/game-20261211-120304.state"); err != nil {
				t.Fatalf("failed to load state: %v", err)
			}
			var got []string
			for p := range st.files {
				got = append(got, p)
			}
			sort.Strings(got)
			if !reflect.DeepEqual(got, tt.wantFiles) {
				t.Errorf("wrong files\nwant:%v\ngot :%v", tt.wantFiles, got)
			}
			if tt.sav != nil && string(st.files["/r/game-20261211-120304.sav.bak"]) != *tt.sav {
				t.Errorf("wrong backup\nwant:%q\ngot :%q", *tt.sav, st.files["/r/game-20261211-120304.sav.bak"])
			}
			// 読み込んだステートの RAM は、閉じるときに .sav に書く
			a.Close()
			if _, ok := st.files["/r/game.sav"]; !ok {
				t.Errorf("wrong sav after close\nwant:written\ngot :none")
			}
		})
	}
}

func TestAppNoBattery(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		sav  bool // .sav を置く
	}{
		{name: "when ROM has no battery, do not write sav"},
		{name: "when ROM has no battery, ignore existing sav", sav: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := map[string]string{}
			if tt.sav {
				files["/r/fake.sav"] = "keep"
			}
			a, st := openStateApp(t, files)
			a.Session().Step(0)
			a.Close()
			got, ok := st.files["/r/fake.sav"]
			if ok != tt.sav || (ok && string(got) != "keep") {
				t.Errorf("wrong sav\nwant exists:%v\ngot :%q (exists:%v)", tt.sav, got, ok)
			}
		})
	}
}

func TestLoadBattery(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		m       machine.Machine
		data    []byte
		wantErr error
	}{
		{name: "when machine has battery, load data", m: &fakeBatteryMachine{}, data: []byte{1, 2, 3, 4}},
		{name: "when size is wrong, fail", m: &fakeBatteryMachine{}, data: []byte{1}, wantErr: errBatterySizeFake},
		{name: "when machine has no battery, fail", m: &fakeMachine{}, data: []byte{1, 2, 3, 4}, wantErr: errNoBattery},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := LoadBattery(NewSession(tt.m, []byte("rom")), tt.data)
			if !errors.Is(err, tt.wantErr) || (tt.wantErr == nil && err != nil) {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
		})
	}
}

func TestBatteryPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		rom  string
		want string
	}{
		{name: "when ROM has extension, replace it with .sav", rom: "/r/game.nes", want: "/r/game.sav"},
		{name: "when ROM name has dots, replace only last extension", rom: "/r/a.b.nes", want: "/r/a.b.sav"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := BatteryPath(tt.rom); got != tt.want {
				t.Errorf("wrong path\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}
