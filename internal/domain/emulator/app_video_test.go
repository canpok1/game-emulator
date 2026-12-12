package emulator

import (
	"errors"
	"fmt"
	"image"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// fakeVideo は動画を書いたことにして、始めた動画を順に覚える（VideoEncoder の偽物）。startErr・writeErr・closeErr があれば返す。
type fakeVideo struct {
	startErr, writeErr, closeErr error
	sinks                        []*fakeSink
}

func (v *fakeVideo) Start(path string, opts VideoOptions) (VideoSink, error) {
	if v.startErr != nil {
		return nil, v.startErr
	}
	s := &fakeSink{v: v, path: path, opts: opts}
	v.sinks = append(v.sinks, s)
	return s, nil
}

// fakeSink は書いた動画 1 つ。
type fakeSink struct {
	v       *fakeVideo
	path    string
	opts    VideoOptions
	sizes   []image.Point // 書いたフレームの大きさ
	closed  bool
	aborted bool
}

func (s *fakeSink) WriteFrame(frame *image.RGBA, _ []machine.StereoSample) error {
	if s.v.writeErr != nil {
		return s.v.writeErr
	}
	s.sizes = append(s.sizes, frame.Bounds().Size())
	return nil
}

func (s *fakeSink) Close() error {
	s.closed = true
	return s.v.closeErr
}

func (s *fakeSink) Abort() { s.aborted = true }

// sinkResult は fakeSink のうち、テストで比べるもの。
type sinkResult struct {
	path    string
	opts    VideoOptions
	frames  int
	closed  bool
	aborted bool
}

func (v *fakeVideo) results() []sinkResult {
	var rs []sinkResult
	for _, s := range v.sinks {
		rs = append(rs, sinkResult{path: s.path, opts: s.opts, frames: len(s.sizes), closed: s.closed, aborted: s.aborted})
	}
	return rs
}

// newVideoApp は /r/fake.nes と /r/other.nes を置き、録画を video で書く App を作って /r/fake.nes を開く。
func newVideoApp(t *testing.T, video *fakeVideo) *App {
	t.Helper()
	st := newFakeStorage(map[string]string{"/r/fake.nes": "rom", "/r/other.nes": "rom2"})
	opts := AppOptions{Controls: testControls, Clock: testClock(), Video: video, Machine: machine.Options{SampleRate: 48000}}
	a := NewApp(NewCatalog(fakeFactory{system: "nes", ext: ".nes"}), st, opts)
	if err := a.Open("/r/fake.nes"); err != nil {
		t.Fatalf("failed to open ROM: %v", err)
	}
	return a
}

// stepN は App を n フレーム進める。
func stepN(a *App, n int) {
	for range n {
		a.Step(0)
	}
}

func TestAppRecording(t *testing.T) {
	t.Parallel()

	const fakePath = "/r/fake-20261211-120304.mp4"
	fakeOpts := VideoOptions{Scale: VideoScale, FPS: 60, SampleRate: 48000}
	errFake := errors.New("fake error")
	tests := []struct {
		name       string
		video      fakeVideo
		do         func(t *testing.T, a *App)
		want       []sinkResult
		wantNotice string
		wantErr    bool // TakeError でエラーが返るか
	}{
		{
			name: "when toggled twice, save frames between them next to ROM",
			do: func(_ *testing.T, a *App) {
				stepN(a, 2)
				a.ToggleRecording()
				stepN(a, 3)
				a.ToggleRecording()
				stepN(a, 2)
			},
			want:       []sinkResult{{path: fakePath, opts: fakeOpts, frames: 3, closed: true}},
			wantNotice: "動画を保存しました: fake-20261211-120304.mp4",
		},
		{
			name:       "when ffmpeg is not found, tell how to install and do not record",
			video:      fakeVideo{startErr: fmt.Errorf("no ffmpeg: %w", ErrVideoEncoderNotFound)},
			do:         func(_ *testing.T, a *App) { a.ToggleRecording(); stepN(a, 2) },
			wantNotice: "録画できません: ffmpeg が見つかりません（macOS は brew install ffmpeg で入ります）",
			wantErr:    true,
		},
		{
			name:       "when stopped before any frame, do not save",
			do:         func(_ *testing.T, a *App) { a.ToggleRecording(); a.ToggleRecording() },
			want:       []sinkResult{{path: fakePath, opts: fakeOpts, aborted: true}},
			wantNotice: "録画を止めました（何も映っていないので保存していません）",
		},
		{
			name:       "when frame cannot be written, stop recording without saving",
			video:      fakeVideo{writeErr: errFake},
			do:         func(_ *testing.T, a *App) { a.ToggleRecording(); stepN(a, 2) },
			want:       []sinkResult{{path: fakePath, opts: fakeOpts, aborted: true}},
			wantNotice: "録画に失敗したので止めました",
			wantErr:    true,
		},
		{
			name:       "when video cannot be saved, tell it",
			video:      fakeVideo{closeErr: errFake},
			do:         func(_ *testing.T, a *App) { a.ToggleRecording(); stepN(a, 1); a.ToggleRecording() },
			want:       []sinkResult{{path: fakePath, opts: fakeOpts, frames: 1, closed: true}},
			wantNotice: "動画を保存できません",
			wantErr:    true,
		},
		{
			name: "when power is cycled, keep recording",
			do: func(t *testing.T, a *App) {
				t.Helper()
				a.ToggleRecording()
				stepN(a, 2)
				if err := a.PowerCycle(); err != nil {
					t.Fatalf("failed: %v", err)
				}
				stepN(a, 2)
			},
			want:       []sinkResult{{path: fakePath, opts: fakeOpts, frames: 4}},
			wantNotice: "録画を始めました",
		},
		{
			name: "when another ROM is opened, save and stop recording",
			do: func(t *testing.T, a *App) {
				t.Helper()
				a.ToggleRecording()
				stepN(a, 2)
				if err := a.Open("/r/other.nes"); err != nil {
					t.Fatalf("failed: %v", err)
				}
				stepN(a, 2)
			},
			want:       []sinkResult{{path: fakePath, opts: fakeOpts, frames: 2, closed: true}},
			wantNotice: "動画を保存しました: fake-20261211-120304.mp4",
		},
		{
			name:       "when app is closed, save recording",
			do:         func(_ *testing.T, a *App) { a.ToggleRecording(); stepN(a, 2); a.Close() },
			want:       []sinkResult{{path: fakePath, opts: fakeOpts, frames: 2, closed: true}},
			wantNotice: "動画を保存しました: fake-20261211-120304.mp4",
		},
		{
			name: "when composer is set, write composed frames without scaling",
			do: func(_ *testing.T, a *App) {
				a.SetVideoComposer(func(*image.RGBA) *image.RGBA { return image.NewRGBA(image.Rect(0, 0, 6, 9)) })
				a.ToggleRecording()
				stepN(a, 1)
			},
			want:       []sinkResult{{path: fakePath, opts: VideoOptions{Scale: 1, FPS: 60, SampleRate: 48000}, frames: 1}},
			wantNotice: "録画を始めました",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			video := tt.video
			a := newVideoApp(t, &video)
			a.TakeNotice()
			tt.do(t, a)
			if got := video.results(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong videos\nwant:%#v\ngot :%#v", tt.want, got)
			}
			if got := a.TakeNotice(); got != tt.wantNotice {
				t.Errorf("wrong notice\nwant:%q\ngot :%q", tt.wantNotice, got)
			}
			if got := a.TakeError() != nil; got != tt.wantErr {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErr, got)
			}
		})
	}
}

func TestAppRecordingTime(t *testing.T) {
	t.Parallel()

	a := newVideoApp(t, &fakeVideo{})
	if _, ok := a.Recording(); ok {
		t.Fatalf("wrong recording before start\nwant:false\ngot :true")
	}
	a.ToggleRecording()
	stepN(a, 90)
	if got, ok := a.Recording(); !ok || got != 1500*time.Millisecond {
		t.Errorf("wrong recording time\nwant:%v true\ngot :%v %v", 1500*time.Millisecond, got, ok)
	}
}

func TestAppRecordingMenu(t *testing.T) {
	t.Parallel()

	video := &fakeVideo{}
	a := newVideoApp(t, video)
	a.OpenMenu()
	choose := func(label string) {
		t.Helper()
		v := a.MenuView(30)
		i := slices.Index(v.Items, label)
		if i < 0 {
			t.Fatalf("wrong menu items\nwant:%q in them\ngot :%q", label, v.Items)
		}
		a.Click(i)
	}

	choose("録画を始める")
	if a.MenuVisible() {
		t.Errorf("wrong menu after starting recording\nwant:closed\ngot :open")
	}
	stepN(a, 2)
	a.OpenMenu()
	choose("録画を止めて保存する")
	if got, want := a.MenuView(30).Message, "動画を保存しました: fake-20261211-120304.mp4"; got != want {
		t.Errorf("wrong menu message\nwant:%q\ngot :%q", want, got)
	}
	if got := a.MenuView(30).Items; !slices.Contains(got, "録画を始める") {
		t.Errorf("wrong menu items after stopping\nwant:録画を始める in them\ngot :%q", got)
	}
	if want := []sinkResult{{path: "/r/fake-20261211-120304.mp4", opts: VideoOptions{Scale: VideoScale, FPS: 60, SampleRate: 48000}, frames: 2, closed: true}}; !reflect.DeepEqual(video.results(), want) {
		t.Errorf("wrong videos\nwant:%#v\ngot :%#v", want, video.results())
	}
}

func TestAppRecordingUnavailable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		app  func(t *testing.T) *App
	}{
		{
			name: "when no video encoder, show no item and ignore toggle",
			app: func(t *testing.T) *App {
				t.Helper()
				a, _ := openStateApp(t, nil)
				return a
			},
		},
		{
			name: "when no ROM is open, ignore toggle",
			app: func(t *testing.T) *App {
				t.Helper()
				st := newFakeStorage(map[string]string{})
				return NewApp(NewCatalog(fakeFactory{system: "nes", ext: ".nes"}), st, AppOptions{Clock: testClock(), Video: &fakeVideo{}})
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := tt.app(t)
			a.OpenMenu()
			items := a.MenuView(30).Items
			if slices.Contains(items, "録画を始める") {
				t.Errorf("wrong menu items\nwant:no recording item\ngot :%q", items)
			}
			a.ToggleRecording()
			if _, ok := a.Recording(); ok {
				t.Errorf("wrong recording\nwant:false\ngot :true")
			}
		})
	}
}
