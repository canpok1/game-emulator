package emulator

import (
	"slices"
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
		speed int             // 0 なら等速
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
			name:  "when speed is 2, run 2 frames per tick",
			speed: 2,
			steps: []time.Duration{0, frame, frame},
			want:  []int{1, 2, 2},
		},
		{
			name:  "when speed is 4 and tick is very late, run 8 frames and do not catch up later",
			speed: 4,
			steps: []time.Duration{0, time.Second, frame},
			want:  []int{1, 8, 4},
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
			p.SetSpeed(max(1, tt.speed))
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
			frame := p.Tick(func(bool) machine.Output {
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

// TestPacerTickFast は倍速のときに、音を渡さずに経過時間で進め、fastTickBudget を過ぎそうなら残りのフレームを次のティックへ回し、最後のフレームだけを画面に出すかを確かめる。
func TestPacerTickFast(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		stepTimes []time.Duration // ティックごとの、1 フレームを進めるのにかかる時間
		want      []int           // ティックごとの進めたフレーム数
	}{
		{name: "when frames are light, step all frames", stepTimes: []time.Duration{time.Millisecond, time.Millisecond}, want: []int{4, 4}},
		{name: "when frames are heavy, stop at budget", stepTimes: []time.Duration{7 * time.Millisecond, 7 * time.Millisecond}, want: []int{2, 2}},
		{name: "when 1 frame is over budget, step 1 frame once it is known", stepTimes: []time.Duration{20 * time.Millisecond, 20 * time.Millisecond}, want: []int{2, 1}},
		{
			// 3 ティック目は、残り 5 フレームとその回の 4 フレームで 9 になり、上限の 8 フレームで数え直す
			name:      "when frames get light again, step frames left over too",
			stepTimes: []time.Duration{20 * time.Millisecond, time.Millisecond, time.Millisecond, time.Millisecond},
			want:      []int{2, 1, 8, 4},
		},
		{
			// 2 ティック目は、残り 2 フレームとその回の 4 フレームで 6 になる
			name:      "when 1 tick is over budget, step its left frames in next tick",
			stepTimes: []time.Duration{7 * time.Millisecond, time.Millisecond, time.Millisecond},
			want:      []int{2, 6, 4},
		},
		{
			// 3 ティック目に上限の 8 フレームに届き、残りを捨てる。4 ティック目は前の重さの見積もりで 1 フレームにとどまり、残り 3 フレームを 5 ティック目に進める
			name:      "when frames are late up to limit, drop left frames",
			stepTimes: []time.Duration{20 * time.Millisecond, 20 * time.Millisecond, 20 * time.Millisecond, time.Millisecond, time.Millisecond},
			want:      []int{2, 1, 1, 1, 7},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// 音がたまりすぎていても（等速なら 0 フレーム）、倍速では見ない
			audio := &fakeAudio{buffered: 1000, playing: true}
			clock := &fakeClock{now: time.Unix(0, 0)}
			p := NewPacer(60, 6000, audio, clock)
			p.SetSpeed(4)
			now := clock.now
			p.Frames() // 数え始め

			var got []int
			for _, stepTime := range tt.stepTimes {
				now = now.Add(time.Second / 60)
				clock.now = now
				var seen []bool
				p.Tick(func(s bool) machine.Output {
					seen = append(seen, s)
					clock.now = clock.now.Add(stepTime)
					return machine.Output{Audio: make([]machine.StereoSample, 100)}
				})
				got = append(got, len(seen))
				if i := slices.Index(seen, true); i != len(seen)-1 {
					t.Errorf("wrong seen frame\nwant:last of %d\ngot :%v", len(seen), seen)
				}
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("wrong steps\nwant:%v\ngot :%v", tt.want, got)
			}
			if audio.written != 0 {
				t.Errorf("wrong written samples\nwant:0\ngot :%d", audio.written)
			}
		})
	}
}

func TestPacerSetSpeed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		speeds []int // Frames を呼ぶ前に、毎回 SetSpeed で渡す速さ
		want   []int
	}{
		{name: "when speed is kept, keep counting time", speeds: []int{2, 2, 2}, want: []int{1, 2, 2}},
		{name: "when speed changes between fast speeds, count time again", speeds: []int{2, 2, 4, 4}, want: []int{1, 2, 1, 4}},
		{name: "when speed returns to 1, follow audio buffer again", speeds: []int{2, 2, 1, 1}, want: []int{1, 2, 0, 0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// 音で合わせれば 0 フレームになる量をためておき、音と経過時間のどちらで決めたかを見分ける
			clock := &fakeClock{now: time.Unix(0, 0)}
			p := NewPacer(60, 6000, &fakeAudio{buffered: 1000, playing: true}, clock)
			var got []int
			for _, speed := range tt.speeds {
				clock.now = clock.now.Add(time.Second / 60)
				p.SetSpeed(speed)
				got = append(got, p.Frames())
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("wrong frames\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestPacerTickWaiting は、通信の相手を待って途中で返ったフレームを、次のティックで進めるかを確かめる。
func TestPacerTickWaiting(t *testing.T) {
	t.Parallel()

	frame := time.Second / 60
	tests := []struct {
		name  string
		steps []time.Duration // ティックごとに進む時間（最初は数え始め）
		// waits は、相手を待って返るティック。そのティックでは 1 フレームも終わらない
		waits []bool
		want  []int // ティックごとに終えたフレーム数
	}{
		{
			name:  "when peer is late for 1 tick, catch up at next tick",
			steps: []time.Duration{0, frame, frame, frame},
			waits: []bool{false, true, false, false},
			want:  []int{1, 0, 2, 1},
		},
		{
			name:  "when peer is late for 3 ticks, catch up 2 frames per tick",
			steps: []time.Duration{0, frame, frame, frame, frame, frame, frame, frame},
			waits: []bool{false, true, true, true, false, false, false, false},
			want:  []int{1, 0, 0, 0, 2, 2, 2, 1},
		},
		{
			name:  "when peer stops for long, catch up only maxWaitedFrames",
			steps: []time.Duration{0, frame, 10 * time.Second, 0, 0, 0, 0},
			waits: []bool{false, true, false, false, false, false, false},
			want:  []int{1, 0, 2, 2, 2, 0, 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := NewPacer(60, 6000, nil, &fakeClock{now: time.Unix(0, 0), steps: tt.steps})
			var got []int
			for _, wait := range tt.waits {
				n := 0
				p.Tick(func(bool) machine.Output {
					if wait {
						return machine.Output{Waiting: true}
					}
					n++
					return machine.Output{}
				})
				got = append(got, n)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("wrong frames\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
