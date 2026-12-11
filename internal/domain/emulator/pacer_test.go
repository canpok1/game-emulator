package emulator

import (
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// fakeAudio はテスト用の音の出力先。たまっている量と再生中かを決めておける。
type fakeAudio struct {
	buffered int
	playing  bool
	written  int // Write で受け取ったサンプルの数
}

func (a *fakeAudio) Write(samples []machine.StereoSample) { a.written += len(samples) }
func (a *fakeAudio) Buffered() int                        { return a.buffered }
func (a *fakeAudio) Playing() bool                        { return a.playing }

// fakeClock はテスト用の時計。Now を呼ぶたびに、steps の時間を順に進める。
type fakeClock struct {
	now   time.Time
	steps []time.Duration
}

func (c *fakeClock) Now() time.Time {
	if len(c.steps) > 0 {
		c.now = c.now.Add(c.steps[0])
		c.steps = c.steps[1:]
	}
	return c.now
}

func TestPacerFramesByAudio(t *testing.T) {
	t.Parallel()

	// 60fps・6000Hz なら 1 フレームは 100 サンプル
	tests := []struct {
		name       string
		sampleRate int
		buffered   int
		playing    bool
		want       int
	}{
		{
			name:     "when audio buffer is below low mark, run 2 frames",
			buffered: 99,
			playing:  true,
			want:     2,
		},
		{
			name:     "when audio buffer is at low mark, run 1 frame",
			buffered: 100,
			playing:  true,
			want:     1,
		},
		{
			name:     "when audio buffer is at high mark, run 1 frame",
			buffered: 400,
			playing:  true,
			want:     1,
		},
		{
			name:     "when audio buffer is over high mark, run no frame",
			buffered: 401,
			playing:  true,
			want:     0,
		},
		{
			name:       "when sample rate is 0, decide by clock even if audio is playing",
			sampleRate: -1,
			buffered:   1000,
			playing:    true,
			want:       1,
		},
		{
			name:     "when audio is not playing, run 1 frame on first tick by clock",
			buffered: 0,
			playing:  false,
			want:     1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			audio := &fakeAudio{buffered: tt.buffered, playing: tt.playing}
			rate := 6000
			if tt.sampleRate < 0 {
				rate = 0
			}
			p := NewPacer(60, rate, audio, &fakeClock{})
			got := p.Frames()
			if got != tt.want {
				t.Errorf("wrong frames\nwant:%d\ngot :%d", tt.want, got)
			}
		})
	}
}

func TestPacerFramesByClock(t *testing.T) {
	t.Parallel()

	frame := time.Second / 60
	tests := []struct {
		name  string
		steps []time.Duration // Frames を呼ぶたびに進める時間（最初の呼び出しは数え始め）
		want  []int
	}{
		{
			name:  "when ticks come at fps, run 1 frame each",
			steps: []time.Duration{0, frame, frame, frame},
			want:  []int{1, 1, 1, 1},
		},
		{
			name:  "when ticks come twice as fast, run 1 frame every other tick",
			steps: []time.Duration{0, frame / 2, frame / 2, frame / 2, frame / 2},
			want:  []int{1, 0, 1, 0, 1},
		},
		{
			name:  "when tick is late by 2 frames, run 2 frames",
			steps: []time.Duration{0, 2 * frame},
			want:  []int{1, 2},
		},
		{
			name:  "when tick is very late, run 2 frames and do not catch up later",
			steps: []time.Duration{0, time.Second, frame},
			want:  []int{1, 2, 1},
		},
		{
			name:  "when clock goes back, run no frame",
			steps: []time.Duration{0, -time.Second, frame},
			want:  []int{1, 0, 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := NewPacer(60, 6000, nil, &fakeClock{now: time.Unix(0, 0), steps: tt.steps})
			var got []int
			for range tt.want {
				got = append(got, p.Frames())
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Errorf("wrong frames\nwant:%v\ngot :%v", tt.want, got)
					break
				}
			}
		})
	}
}

func TestPacerSwitchesFromAudioToClock(t *testing.T) {
	t.Parallel()

	frame := time.Second / 60
	audio := &fakeAudio{buffered: 200, playing: true}
	clock := &fakeClock{now: time.Unix(0, 0), steps: []time.Duration{time.Second, frame}}
	p := NewPacer(60, 6000, audio, clock)

	got := []int{p.Frames()}
	audio.playing = false
	// 音が止まったら、経過時間を数え直す（音で合わせていたあいだの時間を取り戻そうとしない）
	got = append(got, p.Frames(), p.Frames())
	want := []int{1, 1, 1}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("wrong frames\nwant:%v\ngot :%v", want, got)
			break
		}
	}
}

func TestPacerTick(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		buffered    int
		playing     bool
		wantSteps   int
		wantWritten int
		wantFrame   bool
	}{
		{
			name:        "when audio buffer is low, step 2 frames and write their audio",
			buffered:    0,
			playing:     true,
			wantSteps:   2,
			wantWritten: 200,
			wantFrame:   true,
		},
		{
			name:        "when audio buffer is full, step no frame and return no frame",
			buffered:    1000,
			playing:     true,
			wantSteps:   0,
			wantWritten: 0,
			wantFrame:   false,
		},
		{
			name:        "when audio is not playing, step by clock and do not write audio",
			buffered:    0,
			playing:     false,
			wantSteps:   1,
			wantWritten: 0,
			wantFrame:   true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			audio := &fakeAudio{buffered: tt.buffered, playing: tt.playing}
			p := NewPacer(60, 6000, audio, &fakeClock{})
			m := &fakeMachine{}
			steps := 0
			frame := p.Tick(func() machine.Output {
				steps++
				out := m.RunFrame(machine.Input{})
				out.Audio = make([]machine.StereoSample, 100)
				return out
			})
			if steps != tt.wantSteps {
				t.Errorf("wrong steps\nwant:%d\ngot :%d", tt.wantSteps, steps)
			}
			if audio.written != tt.wantWritten {
				t.Errorf("wrong written samples\nwant:%d\ngot :%d", tt.wantWritten, audio.written)
			}
			if (frame != nil) != tt.wantFrame {
				t.Errorf("wrong frame\nwant:%v\ngot :%v", tt.wantFrame, frame != nil)
			}
		})
	}
}
