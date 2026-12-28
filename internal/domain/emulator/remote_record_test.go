package emulator

import (
	"context"
	"errors"
	"testing"
	"time"
)

// runRecordingLoop は runLoop に、保存し終えた動画の結果を知らせること（ウィンドウ版の Update と同じ）を足したゲームループを回す。
func runRecordingLoop(t *testing.T, a *App) {
	t.Helper()
	done, ended := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(ended)
		for {
			select {
			case <-done:
				return
			case <-time.After(time.Millisecond):
			}
			a.RunRemote()
			a.CollectRecordings()
			if a.Running() {
				a.Step(0)
			}
		}
	}()
	t.Cleanup(func() { close(done); <-ended })
}

func TestRemoteRecording(t *testing.T) {
	t.Parallel()

	const path = "/r/fake-20261211-120304.mp4"
	errClose := errors.New("fake close error")
	start := func(ctx context.Context, r *Remote) (string, error) { return r.StartRecording(ctx) }
	stop := func(ctx context.Context, r *Remote) (string, error) {
		p, length, err := r.StopRecording(ctx)
		if err == nil && length <= 0 {
			return p, errors.New("length is not positive")
		}
		return p, err
	}
	remoteStart := func(t *testing.T, a *App) {
		t.Helper()
		if err := a.startRecording(); err != nil {
			t.Fatalf("failed to start recording: %v", err)
		}
		a.rec.byRemote = true
	}
	tests := []struct {
		name          string
		noVideo       bool
		noROM         bool
		video         fakeVideo
		setup         func(t *testing.T, a *App) // ゲームループを回す前に行うこと
		op            func(ctx context.Context, r *Remote) (string, error)
		want          string
		wantErr       error
		wantRecording bool // 終わったあとに録画しているか
	}{
		{name: "when start, record and return path", op: start, want: path, wantRecording: true},
		{name: "when start without ROM, fail", noROM: true, op: start, wantErr: errRemoteNotRunning},
		{name: "when start in window without video, fail", noVideo: true, op: start, wantErr: errRemoteNoVideo},
		{name: "when start without ffmpeg, fail", video: fakeVideo{startErr: ErrVideoEncoderNotFound}, op: start, wantErr: ErrVideoEncoderNotFound},
		{name: "when start while recording, fail and keep recording", setup: remoteStart, op: start, wantErr: errRemoteRecording, wantRecording: true},
		{name: "when start while person opened menu, fail", setup: openPersonMenu, op: start, wantErr: errRemotePersonMenu},
		{name: "when start while AI opened menu, record", setup: openRemoteMenu, op: start, want: path, wantRecording: true},
		{
			name:  "when stop, save and return path",
			setup: func(t *testing.T, a *App) { t.Helper(); remoteStart(t, a); stepN(a, 3) },
			op:    stop,
			want:  path,
		},
		{name: "when stop without recording, fail", op: stop, wantErr: errRemoteNotRecording},
		{
			name:          "when stop recording started by person, fail and keep recording",
			setup:         func(_ *testing.T, a *App) { a.ToggleRecording() },
			op:            stop,
			wantErr:       errRemotePersonRecord,
			wantRecording: true,
		},
		{
			name:          "when stop while person opened menu, fail and keep recording",
			setup:         func(t *testing.T, a *App) { t.Helper(); remoteStart(t, a); openPersonMenu(t, a) },
			op:            stop,
			wantErr:       errRemotePersonMenu,
			wantRecording: true,
		},
		{
			name:    "when stop before any frame, fail",
			setup:   func(t *testing.T, a *App) { t.Helper(); remoteStart(t, a); openRemoteMenu(t, a) },
			op:      stop,
			wantErr: errRemoteRecordingEmpty,
		},
		{
			name:    "when video cannot be saved, fail",
			video:   fakeVideo{closeErr: errClose},
			setup:   func(t *testing.T, a *App) { t.Helper(); remoteStart(t, a); stepN(a, 3) },
			op:      stop,
			wantErr: errClose,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var a *App
			if tt.noVideo || tt.noROM {
				a = newTestApp(t, !tt.noROM)
			} else {
				a = newVideoApp(t, &tt.video)
			}
			if tt.setup != nil {
				tt.setup(t, a)
			}
			runRecordingLoop(t, a)
			got, err := tt.op(t.Context(), a.Remote())
			if !errors.Is(err, tt.wantErr) || (err != nil) != (tt.wantErr != nil) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if got != tt.want {
				t.Errorf("wrong path\nwant:%v\ngot :%v", tt.want, got)
			}
			st, err := a.Remote().Status(t.Context())
			if err != nil {
				t.Fatalf("failed to get status: %v", err)
			}
			if st.Recording != tt.wantRecording {
				t.Errorf("wrong recording\nwant:%v\ngot :%v", tt.wantRecording, st.Recording)
			}
		})
	}
}

// TestRemoteStatusRecordingByPerson は、録画を始めたのが人か AI かが、ウィンドウの様子に出るかを確かめる。
func TestRemoteStatusRecordingByPerson(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		start func(t *testing.T, a *App)
		want  bool
	}{
		{name: "when person starts, true", start: func(_ *testing.T, a *App) { a.ToggleRecording() }, want: true},
		{
			name: "when AI starts, false",
			start: func(t *testing.T, a *App) {
				t.Helper()
				runRecordingLoop(t, a)
				if _, err := a.Remote().StartRecording(t.Context()); err != nil {
					t.Fatalf("failed to start recording: %v", err)
				}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newVideoApp(t, &fakeVideo{})
			tt.start(t, a)
			var st WindowStatus
			if tt.want {
				st = a.windowStatus()
			} else {
				var err error
				if st, err = a.Remote().Status(t.Context()); err != nil {
					t.Fatalf("failed to get status: %v", err)
				}
			}
			if !st.Recording || st.RecordingByPerson != tt.want {
				t.Errorf("wrong recording status\nwant:recording, by person %v\ngot :%+v", tt.want, st)
			}
		})
	}
}
