package emulator

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// TestAppStepUnseen は、ウィンドウに出ないフレームのうち、ほかに画面を使うものがあるフレームだけ画面を描くかを確かめる。
func TestAppStepUnseen(t *testing.T) {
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
				out := a.StepUnseen(0)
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

// TestRemoteImagesWithUnseenFrames は、ウィンドウに出ないフレームを混ぜても、AI に返す画面（押し終えたときの画面と、途中の画面）が
// すべてのフレームを描いたときと同じかを確かめる。
func TestRemoteImagesWithUnseenFrames(t *testing.T) {
	t.Parallel()

	const (
		pressFrames   = 100
		snapshotEvery = 3
	)
	type images struct {
		after byte   // 押し終えたときの画面が何フレーム目のものか
		shots []int  // 途中の画面が、撮り始めてから何フレーム目か
		pix   []byte // 途中の画面が、実際に何フレーム目のものか
	}
	// play は 1 ティックに perTick フレームずつ、最後の 1 フレームだけを画面に出して進める
	play := func(perTick int) images {
		a := newTestApp(t, true)
		fakeMachineOf(t, a).numbered = true
		r := a.Remote()
		r.Enable()
		stepN(a, 5)
		r.snaps = &snapshotRecorder{every: snapshotEvery}
		r.buttons.Store(uint32(machine.ButtonA))
		r.releaseAt = r.frames + pressFrames
		var got images
		for r.Buttons() != 0 {
			for i := range perTick {
				if i == perTick-1 {
					a.Step(0)
				} else {
					a.StepUnseen(0)
				}
				if r.Buttons() == 0 {
					break
				}
			}
		}
		got.after = r.Screenshot().Pix[0]
		for _, s := range r.TakeSnapshots() {
			got.shots = append(got.shots, s.Frame)
			got.pix = append(got.pix, s.Image.Pix[0])
		}
		return got
	}

	want := play(1)
	if want.after != 5+pressFrames || len(want.shots) != MaxSnapshots {
		t.Fatalf("wrong images at normal speed: %+v", want)
	}
	for _, perTick := range []int{2, 8, 20, 40} {
		if got := play(perTick); !reflect.DeepEqual(got, want) {
			t.Errorf("wrong images; frames per tick: %d\nwant:%+v\ngot :%+v", perTick, want, got)
		}
	}
}

// TestPacerTickLastFrameSeen は、Pacer.Tick の画面に出すフレームを App.Step、ほかを App.StepUnseen で進めたとき、
// 最後に描いた画面が最後に進めたフレームになるかを確かめる（Remote.Screenshot が古い画面を返さない）。
func TestPacerTickLastFrameSeen(t *testing.T) {
	t.Parallel()

	a := newTestApp(t, true)
	m := fakeMachineOf(t, a)
	clock := &fakeClock{now: time.Unix(0, 0)}
	p := NewPacer(60, 6000, nil, clock)
	p.SetSpeed(8)
	p.Frames() // 数え始め
	for tick := range 5 {
		clock.now = clock.now.Add(time.Second / 60)
		frame := p.Tick(func(seen bool) machine.Output {
			if seen {
				return a.Step(0)
			}
			return a.StepUnseen(0)
		})
		if want := []int{m.frames}; frame == nil || !slices.Equal(m.drawn[tick:], want) {
			t.Fatalf("wrong drawn frames; tick: %d\nwant:%v\ngot :%v", tick, want, m.drawn[tick:])
		}
	}
}
