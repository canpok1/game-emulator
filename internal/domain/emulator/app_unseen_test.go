package emulator

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// TestAppStepInTick は、ウィンドウに出ないフレームのうち、ほかに画面を使うものがあるフレームだけ画面を描くかを確かめる。
func TestAppStepInTick(t *testing.T) {
	t.Parallel()

	const steps = 6
	all := []int{1, 2, 3, 4, 5, 6}
	open := func(t *testing.T) *App { t.Helper(); return newTestApp(t, true) }
	tests := []struct {
		name  string
		open  func(t *testing.T) *App
		setup func(t *testing.T, a *App)
		want  []int // 画面を描いたフレーム
	}{
		{name: "when nobody uses frames, draw none", open: open},
		{
			name:  "when remote press ends, draw its last frame",
			open:  open,
			setup: func(_ *testing.T, a *App) { a.remote.releaseAt = a.remote.frames + 4 },
			want:  []int{4},
		},
		{
			name:  "when taking snapshots, draw taken frames",
			open:  open,
			setup: func(_ *testing.T, a *App) { a.remote.snaps = &snapshotRecorder{every: 2} },
			want:  []int{2, 4, 6},
		},
		{
			name: "when text script ends, draw its last frame",
			open: open,
			setup: func(t *testing.T, a *App) {
				t.Helper()
				script, err := ParseScript(strings.NewReader("2 A\n1 B\n"))
				if err != nil {
					t.Fatalf("failed to parse script: %v", err)
				}
				a.Step(0) // 電源を入れた直後は、スクリプトが 1 フレーム遅れて始まるため
				a.Session().PlayScript(script)
			},
			want: []int{1, 4},
		},
		{
			name: "when program script is playing, draw every frame until it ends",
			open: open,
			setup: func(_ *testing.T, a *App) {
				a.Step(0)
				a.Session().PlayProgram(&fakeProgram{buttons: make([]machine.Buttons, 3)})
			},
			want: []int{1, 2, 3, 4},
		},
		{
			name:  "when recording, draw every frame",
			open:  func(t *testing.T) *App { t.Helper(); return newVideoApp(t, &fakeVideo{}) },
			setup: func(_ *testing.T, a *App) { a.ToggleRecording() },
			want:  all,
		},
		{
			name: "when always recording, draw every frame",
			open: func(t *testing.T) *App {
				t.Helper()
				a, _ := newAlwaysApp(t, &fakeVideo{}, nil, AlwaysRecord{On: true, Minutes: 5, Keep: 3})
				return a
			},
			want: all,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := tt.open(t)
			if tt.setup != nil {
				tt.setup(t, a)
			}
			m := fakeMachineOf(t, a)
			for m.frames < steps {
				out := a.StepInTick(0, false)
				if drawn := slices.Contains(m.drawn, m.frames); (out.Frame != nil) != drawn {
					t.Errorf("wrong returned frame; frame: %d\nwant drawn:%v\ngot :%v", m.frames, drawn, out.Frame != nil)
				}
			}
			if !slices.Equal(m.drawn, tt.want) {
				t.Errorf("wrong drawn frames\nwant:%v\ngot :%v", tt.want, m.drawn)
			}
		})
	}
}

// TestRemoteImagesWithUnseenFrames は、ウィンドウに出ないフレームの画面を省いても、AI に返す画面（操作が終わったあとの画面と、
// 途中の画面）と、Lua のスクリプトに渡す画面が、同じ進み方ですべてのフレームを描いたときと同じかを確かめる。
func TestRemoteImagesWithUnseenFrames(t *testing.T) {
	t.Parallel()

	type images struct {
		after  byte   // 操作が終わったあとの画面が何フレーム目のものか
		shots  []int  // 途中の画面が、撮り始めてから何フレーム目か
		pix    []byte // 途中の画面が、実際に何フレーム目のものか
		script []byte // Lua のスクリプトに渡した画面が何フレーム目のものか
	}
	press := func(frames uint64) func(t *testing.T, a *App) *fakeProgram {
		return func(_ *testing.T, a *App) *fakeProgram {
			a.remote.buttons.Store(uint32(machine.ButtonA))
			a.remote.releaseAt = a.remote.frames + frames
			return nil
		}
	}
	playText := func(t *testing.T, a *App) *fakeProgram {
		t.Helper()
		script, err := ParseScript(strings.NewReader("50 A\n17 B\n"))
		if err != nil {
			t.Fatalf("failed to parse script: %v", err)
		}
		a.Session().PlayScript(script)
		return nil
	}
	playLua := func(_ *testing.T, a *App) *fakeProgram {
		program := &fakeProgram{buttons: make([]machine.Buttons, 67)}
		a.Session().PlayProgram(program)
		return program
	}
	tests := []struct {
		name    string
		start   func(t *testing.T, a *App) *fakeProgram
		perTick int // 1 ティックに進めるフレーム数。画面に出すのは最後の 1 フレームだけ
		every   int // 途中の画面を撮る間隔（フレーム）
	}{
		{name: "when pressing at 2x, return same images", start: press(100), perTick: 2, every: 3},
		{name: "when pressing at 8x, return same images", start: press(100), perTick: 8, every: 3},
		{name: "when pressing at 20x, return same images", start: press(100), perTick: 20, every: 7},
		{name: "when snapshot interval is doubled, return same images", start: press(230), perTick: 8, every: 3},
		{name: "when text script plays, return same images", start: playText, perTick: 8, every: 5},
		{name: "when Lua script plays, pass and return same images", start: playLua, perTick: 8, every: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			play := func(drawAll bool) images {
				a := newTestApp(t, true)
				fakeMachineOf(t, a).numbered = true
				r := a.Remote()
				r.Enable()
				stepN(a, 5)
				r.snaps = &snapshotRecorder{every: tt.every}
				program := tt.start(t, a)
				for r.Buttons() != 0 || a.Session().Playing() {
					for i := range tt.perTick {
						a.StepInTick(0, drawAll || i == tt.perTick-1)
					}
				}
				got := images{after: r.Screenshot().Pix[0]}
				for _, s := range r.TakeSnapshots() {
					got.shots = append(got.shots, s.Frame)
					got.pix = append(got.pix, s.Image.Pix[0])
				}
				if program != nil {
					got.script = program.pix
				}
				return got
			}
			want, got := play(true), play(false)
			if len(want.shots) == 0 {
				t.Fatalf("no snapshots were taken: %+v", want)
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("wrong images\nwant:%+v\ngot :%+v", want, got)
			}
		})
	}
}

// TestPacerTickLastFrameSeen は、Pacer.Tick と App.StepInTick で倍速で進めたとき、どのティックでも最後のフレームだけを描いて返すかを
// 確かめる（ウィンドウと Remote.Screenshot が古い画面のままにならない）。
func TestPacerTickLastFrameSeen(t *testing.T) {
	t.Parallel()

	a := newTestApp(t, true)
	m := fakeMachineOf(t, a)
	clock := &fakeClock{now: time.Unix(0, 0)}
	p := NewPacer(60, 6000, nil, clock)
	p.SetSpeed(8)
	p.Frames()           // 数え始め
	var lastFrames []int // ティックごとの、最後に進めたフレーム
	for range 5 {
		clock.now = clock.now.Add(time.Second / 60)
		if frame := p.Tick(func(seen bool) machine.Output { return a.StepInTick(0, seen) }); frame == nil {
			t.Fatalf("wrong frame of tick %d\nwant:drawn\ngot :nil", len(lastFrames)+1)
		}
		lastFrames = append(lastFrames, m.frames)
	}
	if !slices.Equal(m.drawn, lastFrames) {
		t.Errorf("wrong drawn frames\nwant:%v\ngot :%v", lastFrames, m.drawn)
	}
}
