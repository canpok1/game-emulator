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
	closeWait                    chan struct{} // nil でなければ、閉じられるまで Close が終わらない
	sinks                        []*fakeSink
	starts                       int // Start を呼んだ回数（失敗したものも数える）
}

func (v *fakeVideo) Start(path string, opts VideoOptions) (VideoSink, error) {
	v.starts++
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
	panels  []image.Point // 書いたフレームに足す帯の大きさ（帯の無いフレームは入れない）
	closed  bool
	aborted bool
}

func (s *fakeSink) WriteFrame(frame, panel *image.RGBA, _ []machine.StereoSample) error {
	if s.v.writeErr != nil {
		return s.v.writeErr
	}
	s.sizes = append(s.sizes, frame.Bounds().Size())
	if panel != nil {
		s.panels = append(s.panels, panel.Bounds().Size())
	}
	return nil
}

func (s *fakeSink) Close() error {
	if s.v.closeWait != nil {
		<-s.v.closeWait
	}
	s.closed = true
	return s.v.closeErr
}

func (s *fakeSink) Abort() { s.aborted = true }

// sinkResult は fakeSink のうち、テストで比べるもの。
type sinkResult struct {
	path    string
	opts    VideoOptions
	sizes   []image.Point // 書いたフレームの大きさ
	panels  []image.Point // 書いたフレームに足す帯の大きさ（帯の無いフレームは入れない）
	closed  bool
	aborted bool
}

func (v *fakeVideo) results() []sinkResult {
	var rs []sinkResult
	for _, s := range v.sinks {
		rs = append(rs, sinkResult{path: s.path, opts: s.opts, sizes: s.sizes, panels: s.panels, closed: s.closed, aborted: s.aborted})
	}
	return rs
}

// frameSizes は、fakeMachine の画面（2×2）を n フレーム書いたときの大きさの並び。
func frameSizes(n int) []image.Point {
	var ps []image.Point
	for range n {
		ps = append(ps, image.Pt(2, 2))
	}
	return ps
}

// flushVideos は、撮っている途中の動画（録画・常時録画）にためたフレームがすべて書き終わるのを待つ。
func flushVideos(a *App) {
	if a.rec != nil {
		flushVideoQueue(a.rec.queue)
	}
	if a.alwaysSeg != nil {
		flushVideoQueue(a.alwaysSeg.rec.queue)
	}
}

// newVideoApp は /r/fake.nes と /r/other.nes を置き、録画を video で書く App を作って /r/fake.nes を開く。
func newVideoApp(t *testing.T, video *fakeVideo) *App {
	t.Helper()
	st := newFakeStorage(map[string]string{"/r/fake.nes": "rom", "/r/other.nes": "rom2"})
	opts := AppOptions{Controls: testControls, ROMChooser: &fakeChooser{}, Clock: testClock(), Video: video, Machine: machine.Options{SampleRate: 48000}}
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
			want:       []sinkResult{{path: fakePath, opts: fakeOpts, sizes: frameSizes(3), closed: true}},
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
			name:  "when frame cannot be written, stop recording without saving",
			video: fakeVideo{writeErr: errFake},
			do: func(_ *testing.T, a *App) {
				a.ToggleRecording()
				stepN(a, 1)
				flushVideos(a) // 書けなかったことは、書いたあとのフレームで分かる
				stepN(a, 1)
			},
			want:       []sinkResult{{path: fakePath, opts: fakeOpts, aborted: true}},
			wantNotice: "録画に失敗したので止めました",
			wantErr:    true,
		},
		{
			name:       "when last frame cannot be written, tell it without saving",
			video:      fakeVideo{writeErr: errFake},
			do:         func(_ *testing.T, a *App) { a.ToggleRecording(); stepN(a, 1); a.ToggleRecording() },
			want:       []sinkResult{{path: fakePath, opts: fakeOpts, aborted: true}},
			wantNotice: "動画を保存できません: fake-20261211-120304.mp4",
			wantErr:    true,
		},
		{
			name:       "when video cannot be saved, tell it",
			video:      fakeVideo{closeErr: errFake},
			do:         func(_ *testing.T, a *App) { a.ToggleRecording(); stepN(a, 1); a.ToggleRecording() },
			want:       []sinkResult{{path: fakePath, opts: fakeOpts, sizes: frameSizes(1), closed: true}},
			wantNotice: "動画を保存できません: fake-20261211-120304.mp4",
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
			want:       []sinkResult{{path: fakePath, opts: fakeOpts, sizes: frameSizes(4)}},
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
			want:       []sinkResult{{path: fakePath, opts: fakeOpts, sizes: frameSizes(2), closed: true}},
			wantNotice: "動画を保存しました: fake-20261211-120304.mp4",
		},
		{
			name:       "when app is closed, save recording",
			do:         func(_ *testing.T, a *App) { a.ToggleRecording(); stepN(a, 2); a.Close() },
			want:       []sinkResult{{path: fakePath, opts: fakeOpts, sizes: frameSizes(2), closed: true}},
			wantNotice: "動画を保存しました: fake-20261211-120304.mp4",
		},
		{
			name: "when panel is set, write it with each frame",
			do: func(_ *testing.T, a *App) {
				a.SetVideoPanel(func(w, h int) *image.RGBA { return image.NewRGBA(image.Rect(0, 0, w*VideoScale, h+1)) })
				a.ToggleRecording()
				stepN(a, 1)
			},
			want:       []sinkResult{{path: fakePath, opts: fakeOpts, sizes: frameSizes(1), panels: []image.Point{{6, 3}}}},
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
			flushVideos(a)
			// 止めた録画は別の goroutine で保存するので、保存し終えるのを待つ
			a.waitRecordings()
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

	tests := []struct {
		name   string
		start  bool // 録画を始めるか
		frames int  // 始めてから進めるフレームの数
		want   time.Duration
		wantOK bool
	}{
		{name: "when not recording, report not recording", frames: 90},
		{name: "when just started, report zero duration", start: true, wantOK: true},
		{name: "when 90 frames are recorded at 60 fps, report 1.5 seconds", start: true, frames: 90, want: 1500 * time.Millisecond, wantOK: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newVideoApp(t, &fakeVideo{})
			if tt.start {
				a.ToggleRecording()
			}
			stepN(a, tt.frames)
			if got, ok := a.Recording(); got != tt.want || ok != tt.wantOK {
				t.Errorf("wrong recording\nwant:%v %v\ngot :%v %v", tt.want, tt.wantOK, got, ok)
			}
		})
	}
}

func TestAppRecordingMenu(t *testing.T) {
	t.Parallel()

	const fakePath = "/r/fake-20261211-120304.mp4"
	fakeOpts := VideoOptions{Scale: VideoScale, FPS: 60, SampleRate: 48000}
	tests := []struct {
		name        string
		video       fakeVideo
		do          func(t *testing.T, a *App, choose func(label string))
		wantMenu    bool   // 最後にメニューが開いているか
		wantMessage string // メニューが開いていれば、その下の知らせ
		wantItem    string // メニューが開いていれば、録画の項目
		want        []sinkResult
	}{
		{
			name: "when start is chosen, close menu and record",
			do: func(_ *testing.T, a *App, choose func(string)) {
				choose("録画を始める")
				stepN(a, 2)
			},
			want: []sinkResult{{path: fakePath, opts: fakeOpts, sizes: frameSizes(2)}},
		},
		{
			name: "when stop is chosen, keep menu open and tell saved file",
			do: func(_ *testing.T, a *App, choose func(string)) {
				choose("録画を始める")
				stepN(a, 2)
				a.OpenMenu()
				choose("録画を止めて保存する")
				a.waitRecordings()
			},
			wantMenu:    true,
			wantMessage: "動画を保存しました: fake-20261211-120304.mp4",
			wantItem:    "録画を始める",
			want:        []sinkResult{{path: fakePath, opts: fakeOpts, sizes: frameSizes(2), closed: true}},
		},
		{
			name:  "when ffmpeg is not found, keep menu open and tell how to install",
			video: fakeVideo{startErr: fmt.Errorf("no ffmpeg: %w", ErrVideoEncoderNotFound)},
			do: func(_ *testing.T, _ *App, choose func(string)) {
				choose("録画を始める")
			},
			wantMenu:    true,
			wantMessage: "録画できません: ffmpeg が見つかりません（macOS は brew install ffmpeg で入ります）",
			wantItem:    "録画を始める",
		},
		{
			name: "when F9 starts recording with menu open, change item and do not start twice",
			do: func(_ *testing.T, a *App, choose func(string)) {
				a.ToggleRecording()
				choose("録画を止めて保存する")
				a.waitRecordings()
			},
			wantMenu:    true,
			wantMessage: "録画を止めました（何も映っていないので保存していません）",
			wantItem:    "録画を始める",
			want:        []sinkResult{{path: fakePath, opts: fakeOpts, aborted: true}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			video := tt.video
			a := newVideoApp(t, &video)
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
			tt.do(t, a, choose)
			flushVideos(a)

			if got := a.MenuVisible(); got != tt.wantMenu {
				t.Fatalf("wrong menu visibility\nwant:%v\ngot :%v", tt.wantMenu, got)
			}
			if tt.wantMenu {
				v := a.MenuView(30)
				if v.Message != tt.wantMessage {
					t.Errorf("wrong menu message\nwant:%q\ngot :%q", tt.wantMessage, v.Message)
				}
				if !slices.Contains(v.Items, tt.wantItem) {
					t.Errorf("wrong menu items\nwant:%q in them\ngot :%q", tt.wantItem, v.Items)
				}
			}
			if got := video.results(); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong videos\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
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
