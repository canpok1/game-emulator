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
		name     string
		open     bool
		interval time.Duration
		wantErr  error
	}{
		{
			name:     "when interval is shortest, start",
			open:     true,
			interval: MinSnapshotInterval,
		},
		{
			name:     "when interval is longest, start",
			open:     true,
			interval: MaxSnapshotInterval,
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
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
		})
	}
}

func TestRemoteTakeSnapshots(t *testing.T) {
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
	shots := r.TakeSnapshots()

	if len(shots) < 2 {
		t.Fatalf("wrong snapshots\nwant:at least 2\ngot :%v", len(shots))
	}
	for i, sh := range shots[:len(shots)-1] {
		if sh.Frame != 6*(i+1) {
			t.Errorf("wrong frame of snapshot %v\nwant:%v\ngot :%v", i, 6*(i+1), sh.Frame)
		}
	}
	last := shots[len(shots)-1]
	if last.Frame < 12 || !reflect.DeepEqual(last.Image, r.Screenshot()) {
		t.Errorf("wrong last snapshot\nwant:latest screen after frame 12\ngot :frame %v, latest screen %v", last.Frame, reflect.DeepEqual(last.Image, r.Screenshot()))
	}
	if again := r.TakeSnapshots(); again != nil {
		t.Errorf("wrong snapshots after taken\nwant:nil\ngot :%v", len(again))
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
