package emulator

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// errFakeCable は fakeCables・fakeCableConn が返すエラー。
var errFakeCable = errors.New("fake cable is broken")

// linkMachine は通信ケーブルを差せる fakeMachine。waits 回だけ、フレームの途中で相手を待って返る。
type linkMachine struct {
	fakeMachine
	link  machine.Link
	waits int
	calls int // RunFrame を呼んだ回数
}

func (m *linkMachine) SetLink(l machine.Link) { m.link = l }
func (m *linkMachine) Linked() bool           { return m.link != nil }

func (m *linkMachine) RunFrame(in machine.Input) machine.Output {
	m.calls++
	if m.waits > 0 {
		m.waits--
		return machine.Output{Waiting: true}
	}
	return m.fakeMachine.RunFrame(in)
}

// linkFactory は linkMachine を作る。
type linkFactory struct{ fakeFactory }

func (linkFactory) New([]byte, machine.Options) (machine.Machine, error) {
	return &linkMachine{fakeMachine: fakeMachine{system: machine.SystemGB}}, nil
}

// fakeCableConn はつながったケーブル。err があれば切れている。
type fakeCableConn struct {
	err    error
	closed bool
}

func (*fakeCableConn) Send([]byte) error              { return nil }
func (*fakeCableConn) Receive() ([]byte, bool, error) { return nil, false, nil }
func (*fakeCableConn) Second() bool                   { return false }
func (c *fakeCableConn) Err() error                   { return c.err }
func (c *fakeCableConn) Close() error                 { c.closed = true; return nil }

// fakeCables は、peer から受け取ったものを Connect の結果として返す CableNetwork。
type fakeCables struct {
	peer  chan cableResult
	hello string
}

func (f *fakeCables) Connect(ctx context.Context, hello string) (CableConn, error) {
	f.hello = hello
	select {
	case r := <-f.peer:
		return r.conn, r.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// newCableApp は、通信ケーブルを差せる ROM を開いた App を作る。
func newCableApp(t *testing.T) (*App, *fakeCables) {
	t.Helper()
	cables := &fakeCables{peer: make(chan cableResult, 1)}
	st := newFakeStorage(map[string]string{"/r/a.gb": "rom", "/r/b.gb": "rom2"})
	a := NewApp(NewCatalog(linkFactory{fakeFactory{system: machine.SystemGB, ext: ".gb"}}), st, AppOptions{Controls: testControls, ROMChooser: &fakeChooser{}, Clock: testClock(), Cables: cables})
	if err := a.Open("/r/a.gb"); err != nil {
		t.Fatalf("failed to open ROM: %v", err)
	}
	return a, cables
}

// connectCable は通信ケーブルを差し、つながるまで進める。synctest の中で呼ぶ。
func connectCable(t *testing.T, a *App, cables *fakeCables) (*fakeCableConn, *linkMachine) {
	t.Helper()
	if err := a.PlugCable(); err != nil {
		t.Fatalf("failed to plug cable: %v", err)
	}
	conn := &fakeCableConn{}
	cables.peer <- cableResult{conn: conn}
	synctest.Wait()
	a.UpdateCable()
	m := a.Session().Machine().(*linkMachine)
	if a.Cable() != CableConnected || m.link == nil {
		t.Fatalf("wrong cable after connecting\nwant:%v, linked\ngot :%v, linked %v", CableConnected, a.Cable(), m.link != nil)
	}
	return conn, m
}

func TestAppPlugCable(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		a, cables := newCableApp(t)
		if err := a.PlugCable(); err != nil {
			t.Fatalf("failed to plug cable: %v", err)
		}
		a.UpdateCable()
		if got := a.Cable(); got != CableWaiting {
			t.Errorf("wrong cable before peer plugs in\nwant:%v\ngot :%v", CableWaiting, got)
		}
		cables.peer <- cableResult{conn: &fakeCableConn{}}
		synctest.Wait()
		a.UpdateCable()
		if got := a.Cable(); got != CableConnected {
			t.Errorf("wrong cable after peer plugs in\nwant:%v\ngot :%v", CableConnected, got)
		}
		if want := "game-emulator link cable v1 gb"; cables.hello != want {
			t.Errorf("wrong hello\nwant:%v\ngot :%v", want, cables.hello)
		}
		a.unplugCable()
	})
}

func TestAppPlugCableUnsupported(t *testing.T) {
	t.Parallel()

	noROM, _ := newCableApp(t)
	noROM.session = nil
	for name, a := range map[string]*App{"when machine has no link port, fail": newTestApp(t, true), "when ROM is not open, fail": noROM} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if err := a.PlugCable(); !errors.Is(err, errCableUnsupported) {
				t.Errorf("wrong error\nwant:%v\ngot :%v", errCableUnsupported, err)
			}
		})
	}
}

func TestAppConnectCableFails(t *testing.T) {
	t.Parallel()

	for _, err := range []error{ErrCableMismatch, errFakeCable} {
		synctest.Test(t, func(t *testing.T) {
			a, cables := newCableApp(t)
			if err := a.PlugCable(); err != nil {
				t.Fatalf("failed to plug cable: %v", err)
			}
			cables.peer <- cableResult{err: err}
			synctest.Wait()
			a.UpdateCable()
			if got := a.Cable(); got != CableUnplugged {
				t.Errorf("wrong cable\nwant:%v\ngot :%v", CableUnplugged, got)
			}
			if got := a.TakeError(); !errors.Is(got, err) {
				t.Errorf("wrong error\nwant:%v\ngot :%v", err, got)
			}
		})
	}
}

func TestAppUnplugCable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		unplug func(t *testing.T, a *App, conn *fakeCableConn, m *linkMachine)
		// wantErr は App が覚えるエラー
		wantErr error
	}{
		{name: "when unplugged, close cable", unplug: func(_ *testing.T, a *App, _ *fakeCableConn, _ *linkMachine) { a.unplugCable() }},
		{name: "when peer unplugs, close cable", unplug: func(_ *testing.T, a *App, conn *fakeCableConn, _ *linkMachine) {
			conn.err = errFakeCable
			a.UpdateCable()
		}, wantErr: errFakeCable},
		{name: "when machine unplugs by itself, close cable", unplug: func(_ *testing.T, a *App, _ *fakeCableConn, m *linkMachine) {
			m.SetLink(nil)
			a.UpdateCable()
		}, wantErr: errCableBroken},
		{name: "when power is cycled, close cable", unplug: func(t *testing.T, a *App, _ *fakeCableConn, _ *linkMachine) {
			t.Helper()
			if err := a.PowerCycle(); err != nil {
				t.Fatalf("failed to power cycle: %v", err)
			}
		}},
		{name: "when another ROM is opened, close cable", unplug: func(t *testing.T, a *App, _ *fakeCableConn, _ *linkMachine) {
			t.Helper()
			if err := a.Open("/r/b.gb"); err != nil {
				t.Fatalf("failed to open ROM: %v", err)
			}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			synctest.Test(t, func(t *testing.T) {
				a, cables := newCableApp(t)
				conn, m := connectCable(t, a, cables)
				tt.unplug(t, a, conn, m)
				if a.Cable() != CableUnplugged || !conn.closed || m.link != nil {
					t.Errorf("wrong cable\nwant:%v, closed true, linked false\ngot :%v, closed %v, linked %v", CableUnplugged, a.Cable(), conn.closed, m.link != nil)
				}
				if err := a.TakeError(); !errors.Is(err, tt.wantErr) {
					t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
				}
			})
		})
	}
}

func TestAppUnplugCableWhileWaiting(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		a, _ := newCableApp(t)
		if err := a.PlugCable(); err != nil {
			t.Fatalf("failed to plug cable: %v", err)
		}
		a.unplugCable()
		// 待っていた goroutine が終わらなければ、synctest がデッドロックとして失敗させる
		synctest.Wait()
		if got := a.Cable(); got != CableUnplugged {
			t.Errorf("wrong cable\nwant:%v\ngot :%v", CableUnplugged, got)
		}
	})
}

func TestAppStateWhileLinked(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		a, cables := newCableApp(t)
		connectCable(t, a, cables)
		if _, err := a.SaveState(); !errors.Is(err, errStateLinked) {
			t.Errorf("wrong error of saving\nwant:%v\ngot :%v", errStateLinked, err)
		}
		if err := a.LoadState("/r/a.state"); !errors.Is(err, errStateLinked) {
			t.Errorf("wrong error of loading\nwant:%v\ngot :%v", errStateLinked, err)
		}
	})
}

func TestAppCableMenu(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		a, cables := newCableApp(t)
		item := func() string {
			a.OpenMenu()
			defer a.menu.close()
			for _, s := range itemTexts(a.MenuView(100)) {
				if strings.HasPrefix(s, "通信ケーブル") {
					return s
				}
			}
			return ""
		}
		got := []string{item()}
		if err := a.PlugCable(); err != nil {
			t.Fatalf("failed to plug cable: %v", err)
		}
		got = append(got, item())
		cables.peer <- cableResult{conn: &fakeCableConn{}}
		synctest.Wait()
		a.UpdateCable()
		got = append(got, item())
		want := []string{"通信ケーブルを差す", "通信ケーブルを抜く: 相手が差すのを待っています", "通信ケーブルを抜く: つながっています"}
		if !slices.Equal(got, want) {
			t.Errorf("wrong menu items\nwant:%q\ngot :%q", want, got)
		}
	})
}

func TestAppWaitingCablePeer(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		a, cables := newCableApp(t)
		_, m := connectCable(t, a, cables)
		now := time.Unix(0, 0)
		a.remote.now = func() time.Time { return now }
		m.waits = 3

		type result struct{ waiting, stuck bool }
		var got []result
		for _, d := range []time.Duration{0, time.Second, 4 * time.Second, 0} { // 最後の Step は待たない
			now = now.Add(d)
			a.Step(0)
			got = append(got, result{a.WaitingCablePeer(), a.cableStuck()})
		}
		want := []result{{}, {waiting: true}, {waiting: true, stuck: true}, {}}
		if !slices.Equal(got, want) {
			t.Errorf("wrong waiting\nwant:%+v\ngot :%+v", want, got)
		}
	})
}

// TestRemoteCableStuck は、相手が止まっているあいだ、AI がボタンを押し終えるのとスクリプトの終わりを待ち続けないかを確かめる。
func TestRemoteCableStuck(t *testing.T) {
	t.Parallel()

	a, _ := newCableApp(t)
	r := a.Remote()
	a.cable = &cable{cancel: func() {}, conn: &fakeCableConn{}, stalledAt: r.now().Add(-cableStuckAfter)}
	m := a.Session().Machine().(*linkMachine)
	m.SetLink(a.cable.conn)
	m.waits = 1 << 30
	stop := runLoop(t, a, 0)
	defer stop()
	if err := r.Press(t.Context(), buttons(machine.ButtonA), time.Second); !errors.Is(err, errRemoteCableStuck) {
		t.Errorf("wrong error of pressing\nwant:%v\ngot :%v", errRemoteCableStuck, err)
	}
	if err := r.PlayScriptText(t.Context(), "100 A", false, PlayScriptOptions{}); err != nil {
		t.Fatalf("failed to play script: %v", err)
	}
	if err := r.WaitScript(t.Context()); !errors.Is(err, errRemoteCableStuck) {
		t.Errorf("wrong error of waiting script\nwant:%v\ngot :%v", errRemoteCableStuck, err)
	}
}

func TestRemotePlugCable(t *testing.T) {
	t.Parallel()

	a, _ := newCableApp(t)
	stop := runLoop(t, a, 0)
	r := a.Remote()
	if err := r.PlugCable(t.Context()); err != nil {
		t.Errorf("failed to plug cable: %v", err)
	}
	plugged, err := r.Status(t.Context())
	if err != nil {
		t.Fatalf("failed to get status: %v", err)
	}
	if err := r.UnplugCable(t.Context()); err != nil {
		t.Errorf("failed to unplug cable: %v", err)
	}
	unplugged, err := r.Status(t.Context())
	if err != nil {
		t.Fatalf("failed to get status: %v", err)
	}
	stop()
	if plugged.Cable != CableWaiting || unplugged.Cable != CableUnplugged {
		t.Errorf("wrong cable\nwant:%v, %v\ngot :%v, %v", CableWaiting, CableUnplugged, plugged.Cable, unplugged.Cable)
	}

	// 人がメニューを開いているあいだと、差せないハードでは断る
	a.OpenMenu()
	stop = runLoop(t, a, 0)
	defer stop()
	if err := r.PlugCable(t.Context()); !errors.Is(err, errRemotePersonMenu) {
		t.Errorf("wrong error of plugging with person menu\nwant:%v\ngot :%v", errRemotePersonMenu, err)
	}
	if err := r.UnplugCable(t.Context()); !errors.Is(err, errRemotePersonMenu) {
		t.Errorf("wrong error of unplugging with person menu\nwant:%v\ngot :%v", errRemotePersonMenu, err)
	}
	other := newTestApp(t, true)
	stopOther := runLoop(t, other, 0)
	defer stopOther()
	if err := other.Remote().PlugCable(t.Context()); !errors.Is(err, errCableUnsupported) {
		t.Errorf("wrong error of plugging unsupported machine\nwant:%v\ngot :%v", errCableUnsupported, err)
	}
}

// TestSessionStepWaiting は、フレームの途中で返っても、自動操作スクリプトを 1 フレームに 1 回だけ進めるかを確かめる。
func TestSessionStepWaiting(t *testing.T) {
	t.Parallel()

	m := &linkMachine{}
	s := NewSession(m, []byte("rom"))
	s.Step(0)
	script, err := ParseScript(strings.NewReader("1 A\n1 B\n"))
	if err != nil {
		t.Fatalf("failed to parse script: %v", err)
	}
	s.PlayScript(script)
	for range 2 {
		m.waits = 2
		for s.Step(buttons(machine.ButtonSelect)).Waiting {
			continue
		}
	}
	s.Step(buttons(machine.ButtonSelect))
	want := []machine.Buttons{0, buttons(machine.ButtonA), buttons(machine.ButtonB), buttons(machine.ButtonSelect)}
	if !slices.Equal(m.pads, want) {
		t.Errorf("wrong buttons of finished frames\nwant:%v\ngot :%v", want, m.pads)
	}
	if m.calls != 8 {
		t.Errorf("wrong RunFrame calls\nwant:8\ngot :%v", m.calls)
	}
}
