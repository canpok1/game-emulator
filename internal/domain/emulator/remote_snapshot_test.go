package emulator

import (
	"errors"
	"image"
	"reflect"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestRemoteStartSnapshots(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		open      bool
		interval  time.Duration
		wantErr   error
		wantEvery int // 偽のハードは 60 fps
	}{
		{
			name:      "when interval is shortest, take every 3 frames",
			open:      true,
			interval:  MinSnapshotInterval,
			wantEvery: 3,
		},
		{
			name:      "when interval is longest, take every 600 frames",
			open:      true,
			interval:  MaxSnapshotInterval,
			wantEvery: 600,
		},
		{
			name:     "when interval is too short, fail",
			open:     true,
			interval: MinSnapshotInterval - time.Millisecond,
			wantErr:  errSnapshotInterval,
		},
		{
			name:     "when interval is too long, fail",
			open:     true,
			interval: MaxSnapshotInterval + time.Millisecond,
			wantErr:  errSnapshotInterval,
		},
		{
			name:     "when no ROM is open, fail",
			interval: MinSnapshotInterval,
			wantErr:  errRemoteNotRunning,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			app := newTestApp(t, tt.open)
			stop := runLoop(t, app, 0)
			err := app.Remote().StartSnapshots(t.Context(), tt.interval)
			stop()
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			r := app.Remote()
			if tt.wantErr != nil {
				if r.snaps != nil {
					t.Errorf("wrong recorder\nwant:not started\ngot :%+v", r.snaps)
				}
				return
			}
			if r.snaps == nil || r.snaps.every != tt.wantEvery {
				t.Errorf("wrong recorder\nwant:every %v\ngot :%+v", tt.wantEvery, r.snaps)
			}
		})
	}
}

func TestRemoteSnapshotsWhilePressing(t *testing.T) {
	t.Parallel()

	app := newTestApp(t, true)
	r := app.Remote()
	r.Enable()
	stop := runLoop(t, app, 0)
	// 偽のハードは 60 fps なので、100ms は 6 フレームごと
	if err := r.StartSnapshots(t.Context(), 100*time.Millisecond); err != nil {
		t.Fatalf("failed to start snapshots: %v", err)
	}
	if err := r.Press(t.Context(), machine.Buttons(machine.ButtonA), 200*time.Millisecond); err != nil {
		t.Fatalf("failed to press: %v", err)
	}
	stop()
	screen := r.Screenshot()
	shots := r.TakeSnapshots()

	// 撮り始めてから押し終わるまでに 12 フレーム以上描くので、6・12 フレーム目と最後の画面がある
	if len(shots) < 2 {
		t.Fatalf("wrong snapshots\nwant:at least 2\ngot :%v", len(shots))
	}
	for i, sh := range shots[:len(shots)-1] {
		if sh.Frame != 6*(i+1) {
			t.Errorf("wrong frame of snapshot %v\nwant:%v\ngot :%v", i, 6*(i+1), sh.Frame)
		}
	}
	last := shots[len(shots)-1]
	if last.Frame < 12 {
		t.Errorf("wrong frame of last snapshot\nwant:12 or later\ngot :%v", last.Frame)
	}
	if !reflect.DeepEqual(last.Image, screen) {
		t.Errorf("wrong image of last snapshot\nwant:%v\ngot :%v", screen.Pix, last.Image.Pix)
	}
	if again := r.TakeSnapshots(); again != nil {
		t.Errorf("wrong snapshots after taken\nwant:nil\ngot :%v", len(again))
	}
}

func TestRemoteTakeSnapshots(t *testing.T) {
	t.Parallel()

	screen := image.NewRGBA(image.Rect(0, 0, 1, 1))
	many := make([]int, keptSnapshots)
	for i := range many {
		many[i] = i + 1
	}
	tests := []struct {
		name   string
		snaps  *snapshotRecorder
		screen *image.RGBA
		want   []int // nil なら撮り始めていない
	}{
		{
			name:   "when not started, return nil",
			screen: screen,
		},
		{
			name:   "when last frame was taken, do not add it again",
			snaps:  &snapshotRecorder{every: 2, count: 4, drawn: 4, shots: shotsAt(2, 4)},
			screen: screen,
			want:   []int{2, 4},
		},
		{
			name:   "when last frame was not taken, add latest screen",
			snaps:  &snapshotRecorder{every: 2, count: 5, drawn: 5, shots: shotsAt(2, 4)},
			screen: screen,
			want:   []int{2, 4, 5},
		},
		{
			name:   "when last frames were not drawn, add latest screen as last drawn frame",
			snaps:  &snapshotRecorder{every: 4, count: 7, drawn: 5, shots: shotsAt(4)},
			screen: screen,
			want:   []int{4, 5},
		},
		{
			name:   "when nothing was taken, return latest screen only",
			snaps:  &snapshotRecorder{every: 6, count: 3, drawn: 3},
			screen: screen,
			want:   []int{3},
		},
		{
			name:  "when no screen, return taken shots only",
			snaps: &snapshotRecorder{every: 2, count: 5, drawn: 5, shots: shotsAt(2, 4)},
			want:  []int{2, 4},
		},
		{
			name:   "when no frame was drawn, return empty",
			snaps:  &snapshotRecorder{every: 2},
			screen: screen,
			want:   []int{},
		},
		{
			name:   "when shots are more than max, pick max with first and last",
			snaps:  &snapshotRecorder{every: 1, count: keptSnapshots, drawn: keptSnapshots, shots: shotsAt(many...)},
			screen: screen,
			want:   framesOf(pickEvenly(shotsAt(many...), MaxSnapshots)),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := newTestApp(t, false).Remote()
			r.snaps = tt.snaps
			r.screen = tt.screen
			shots := r.TakeSnapshots()
			if tt.want == nil {
				if shots != nil {
					t.Errorf("wrong snapshots\nwant:nil\ngot :%v", framesOf(shots))
				}
				return
			}
			if got := framesOf(shots); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong frames\nwant:%v\ngot :%v", tt.want, got)
			}
			if len(shots) > MaxSnapshots {
				t.Errorf("wrong number of snapshots\nwant:%v or fewer\ngot :%v", MaxSnapshots, len(shots))
			}
			if r.snaps != nil {
				t.Errorf("wrong recorder after taken\nwant:stopped\ngot :still taking")
			}
		})
	}
}

func TestRemoteResetDropsSnapshots(t *testing.T) {
	t.Parallel()

	r := newTestApp(t, false).Remote()
	r.snaps = &snapshotRecorder{every: 2, count: 4, drawn: 4, shots: shotsAt(2, 4)}
	r.reset()
	r.frame(image.NewRGBA(image.Rect(0, 0, 1, 1))) // 撮っていない（Enable していない）ので画面は写さない
	if r.snaps == nil || len(r.snaps.shots) != 0 || r.snaps.count != 5 {
		t.Errorf("wrong recorder after reset\nwant:no shots, count 5\ngot :%+v", r.snaps)
	}
}

// shotsAt は frames のフレーム番号を持つ画面のない Snapshot を作る。
func shotsAt(frames ...int) []Snapshot {
	shots := make([]Snapshot, len(frames))
	for i, f := range frames {
		shots[i] = Snapshot{Frame: f}
	}
	return shots
}

// framesOf は shots のフレーム番号を返す。
func framesOf(shots []Snapshot) []int {
	frames := make([]int, len(shots))
	for i, sh := range shots {
		frames[i] = sh.Frame
	}
	return frames
}

func TestSnapshotRecorderAdd(t *testing.T) {
	t.Parallel()

	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	tests := []struct {
		name      string
		every     int
		adds      int
		img       *image.RGBA
		wantEvery int
		wantFirst int // 最初に覚えている画面のフレーム
		wantLen   int
	}{
		{
			name:      "when frames are few, keep every interval",
			every:     3,
			adds:      10,
			img:       img,
			wantEvery: 3,
			wantFirst: 3,
			wantLen:   3,
		},
		{
			name:      "when kept shots exceed limit, double interval and keep shots at new interval",
			every:     1,
			adds:      keptSnapshots + 1,
			img:       img,
			wantEvery: 2,
			wantFirst: 2,
			wantLen:   (keptSnapshots + 1) / 2,
		},
		{
			name:      "when no screen, count frames only",
			every:     1,
			adds:      5,
			wantEvery: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := &snapshotRecorder{every: tt.every}
			for range tt.adds {
				s.add(tt.img)
			}
			if s.every != tt.wantEvery || s.count != tt.adds || len(s.shots) != tt.wantLen {
				t.Fatalf("wrong recorder\nwant:every %v, count %v, %v shots\ngot :every %v, count %v, %v shots", tt.wantEvery, tt.adds, tt.wantLen, s.every, s.count, len(s.shots))
			}
			for i, sh := range s.shots {
				if want := tt.wantFirst + i*tt.wantEvery; sh.Frame != want {
					t.Errorf("wrong frame of shot %v\nwant:%v\ngot :%v", i, want, sh.Frame)
				}
			}
		})
	}
}

func TestPickEvenly(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		shots []Snapshot
		n     int
		want  []int
	}{
		{
			name:  "when shots are fewer than n, return all",
			shots: shotsAt(1, 2, 3),
			n:     4,
			want:  []int{1, 2, 3},
		},
		{
			name:  "when shots are more than n, pick evenly with first and last",
			shots: shotsAt(1, 2, 3, 4, 5, 6, 7),
			n:     4,
			want:  []int{1, 3, 5, 7},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := framesOf(pickEvenly(tt.shots, tt.n)); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong frames\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}
