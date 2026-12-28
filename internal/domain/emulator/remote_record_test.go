package emulator

import (
	"context"
	"errors"
	"slices"
	"strings"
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
	errClose, errWrite := errors.New("fake close error"), errors.New("fake write error")
	start := func(ctx context.Context, r *Remote) (string, error) { return r.StartRecording(ctx) }
	stop := func(ctx context.Context, r *Remote) (string, error) {
		p, _, err := r.StopRecording(ctx)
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
		wantRecording bool   // 終わったあとに録画しているか
		wantItem      string // 終わったあとに開いているメニューにあるはずの項目。空なら確かめない
	}{
		{name: "when start, record and return path", op: start, want: path, wantRecording: true},
		{name: "when start without ROM, fail", noROM: true, op: start, wantErr: errRemoteNotRunning},
		{name: "when start in window without video, fail", noVideo: true, op: start, wantErr: errRemoteNoVideo},
		{name: "when start without ffmpeg, fail", video: fakeVideo{startErr: ErrVideoEncoderNotFound}, op: start, wantErr: ErrVideoEncoderNotFound},
		{name: "when start while recording, fail and keep recording", setup: remoteStart, op: start, wantErr: errRemoteRecording, wantRecording: true},
		{name: "when start while person opened menu, fail", setup: openPersonMenu, op: start, wantErr: errRemotePersonMenu},
		{name: "when start while AI opened menu, record", setup: openRemoteMenu, op: start, want: path, wantRecording: true, wantItem: "録画を止めて保存する"},
		{
			name:  "when stop, save and return path",
			setup: func(t *testing.T, a *App) { t.Helper(); remoteStart(t, a); stepN(a, 3) },
			op:    stop,
			want:  path,
		},
		{
			name:     "when stop while AI opened menu, save and show item to start",
			setup:    func(t *testing.T, a *App) { t.Helper(); remoteStart(t, a); stepN(a, 3); openRemoteMenu(t, a) },
			op:       stop,
			want:     path,
			wantItem: "録画を始める",
		},
		{
			name:    "when stop after person stopped it, tell it ended",
			setup:   func(t *testing.T, a *App) { t.Helper(); remoteStart(t, a); stepN(a, 3); a.ToggleRecording() },
			op:      stop,
			wantErr: errRemoteRecordingEnded,
		},
		{
			name:  "when stop after person stopped it and it could not be saved, tell why",
			video: fakeVideo{closeErr: errClose},
			setup: func(t *testing.T, a *App) {
				t.Helper()
				remoteStart(t, a)
				stepN(a, 3)
				a.ToggleRecording()
				a.waitRecordings()
			},
			op:      stop,
			wantErr: errClose,
		},
		{
			name:  "when stop after frames could not be written, tell why",
			video: fakeVideo{writeErr: errWrite},
			setup: func(t *testing.T, a *App) {
				t.Helper()
				remoteStart(t, a)
				a.Step(0)
				flushVideos(a)
				a.Step(0)
			},
			op:      stop,
			wantErr: errWrite,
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
			if tt.wantItem != "" && !slices.ContainsFunc(st.MenuItems, func(it string) bool { return strings.Contains(it, tt.wantItem) }) {
				t.Errorf("wrong menu items\nwant:%v\ngot :%v", tt.wantItem, st.MenuItems)
			}
		})
	}
}

// TestRemoteRecordingLength は、StopRecording の返す長さが、動画に書いたフレームの数と合うかを確かめる。
func TestRemoteRecordingLength(t *testing.T) {
	t.Parallel()

	video := &fakeVideo{}
	a := newVideoApp(t, video)
	runRecordingLoop(t, a)
	r := a.Remote()
	r.Enable()
	if _, err := r.StartRecording(t.Context()); err != nil {
		t.Fatalf("failed to start recording: %v", err)
	}
	waitFrames(t, r, 5)
	_, got, err := r.StopRecording(t.Context())
	if err != nil {
		t.Fatalf("failed to stop recording: %v", err)
	}
	// 保存し終えているので、書いたフレームはもう増えない
	if want := time.Duration(float64(len(video.sinks[0].sizes)) / 60 * float64(time.Second)); got != want || got == 0 {
		t.Errorf("wrong length\nwant:%v\ngot :%v", want, got)
	}
}

// TestRemoteStopRecordingCanceled は、保存を待つあいだに取り消されたら、待つのをやめるかを確かめる。
func TestRemoteStopRecordingCanceled(t *testing.T) {
	t.Parallel()

	video := &fakeVideo{closeWait: make(chan struct{})}
	a := newVideoApp(t, video)
	runRecordingLoop(t, a)
	r := a.Remote()
	if _, err := r.StartRecording(t.Context()); err != nil {
		t.Fatalf("failed to start recording: %v", err)
	}
	waitFrames(t, r, 5)
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	_, _, err := r.StopRecording(ctx)
	close(video.closeWait)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("wrong error\nwant:%v\ngot :%v", context.DeadlineExceeded, err)
	}
}

// TestWindowStatusRecording は、録画した長さと、録画を始めたのが人か AI かが、ウィンドウの様子に出るかを確かめる。
func TestWindowStatusRecording(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		byRemote     bool
		wantByPerson bool
	}{
		{name: "when person started, show by person", wantByPerson: true},
		{name: "when AI started, do not show by person", byRemote: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newVideoApp(t, &fakeVideo{})
			a.ToggleRecording()
			a.rec.byRemote = tt.byRemote
			stepN(a, 6)
			st := a.windowStatus()
			if !st.Recording || st.RecordingByPerson != tt.wantByPerson || st.RecordingTime != 100*time.Millisecond {
				t.Errorf("wrong recording status\nwant:recording 100ms, by person %v\ngot :%v %v, by person %v", tt.wantByPerson, st.Recording, st.RecordingTime, st.RecordingByPerson)
			}
		})
	}
}
