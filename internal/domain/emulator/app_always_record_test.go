package emulator

import (
	"errors"
	"fmt"
	"image"
	"io/fs"
	"maps"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// testAlwaysDir はテストで常時録画の動画を置くフォルダ。
const testAlwaysDir = "/cache/always"

// tickingClock は呼ぶたびに 1 分進む時計。常時録画の区切りごとに、ファイル名の日時が変わるようにする。
type tickingClock struct{ now time.Time }

func (c *tickingClock) Now() time.Time {
	t := c.now
	c.now = c.now.Add(time.Minute)
	return t
}

// newAlwaysApp は /r/fake.nes と /r/other.nes と files を置き、常時録画を video で書く App を作って /r/fake.nes を開く。
// 常時録画の設定は always（On は起動オプションで上書きしたことにする）。
func newAlwaysApp(t *testing.T, video *fakeVideo, files map[string]string, always AlwaysRecord) (*App, *fakeStorage) {
	t.Helper()
	all := map[string]string{"/r/fake.nes": "rom", "/r/other.nes": "rom2"}
	maps.Copy(all, files)
	st := newFakeStorage(all)
	opts := AppOptions{
		Controls: testControls, ROMChooser: &fakeChooser{}, Clock: &tickingClock{now: time.Date(2026, 12, 11, 12, 3, 4, 0, time.UTC)},
		Video: video, Machine: machine.Options{SampleRate: 48000}, AlwaysRecordDir: testAlwaysDir,
		AlwaysRecord: AlwaysRecordOverride{On: &always.On, Minutes: &always.Minutes, Keep: &always.Keep},
	}
	a := NewApp(NewCatalog(fakeFactory{system: "nes", ext: ".nes"}), st, opts)
	if err := a.Open("/r/fake.nes"); err != nil {
		t.Fatalf("failed to open ROM: %v", err)
	}
	return a, st
}

// framesPerMinute は fakeMachine（60 FPS）で 1 分の区切りに書くフレームの数。
const framesPerMinute = 60 * 60

func TestAppAlwaysRecord(t *testing.T) {
	t.Parallel()

	fakeOpts := VideoOptions{Scale: VideoScale, FPS: 60, SampleRate: 48000}
	oneMinute := AlwaysRecord{On: true, Minutes: 1, Keep: 3}
	errFake := errors.New("fake error")
	tests := []struct {
		name       string
		video      fakeVideo
		always     AlwaysRecord
		do         func(t *testing.T, a *App)
		want       []sinkResult
		wantNotice string
		wantErr    bool // TakeError でエラーが返るか
	}{
		{
			name:   "when segment length is reached, save it without notice and start next one",
			always: oneMinute,
			do:     func(_ *testing.T, a *App) { stepN(a, framesPerMinute+2) },
			want: []sinkResult{
				{path: testAlwaysDir + "/fake-20261211-120304.mp4", opts: fakeOpts, sizes: frameSizes(framesPerMinute), closed: true},
				{path: testAlwaysDir + "/fake-20261211-120404.mp4", opts: fakeOpts, sizes: frameSizes(2)},
			},
		},
		{
			name:   "when off, do not record",
			always: AlwaysRecord{Minutes: 1, Keep: 3},
			do:     func(_ *testing.T, a *App) { stepN(a, 2) },
		},
		{
			name:   "when power is cycled, keep recording",
			always: oneMinute,
			do: func(t *testing.T, a *App) {
				t.Helper()
				stepN(a, 2)
				if err := a.PowerCycle(); err != nil {
					t.Fatalf("failed: %v", err)
				}
				stepN(a, 2)
			},
			want: []sinkResult{{path: testAlwaysDir + "/fake-20261211-120304.mp4", opts: fakeOpts, sizes: frameSizes(4)}},
		},
		{
			name:   "when another ROM is opened, save segment and start new one for it",
			always: oneMinute,
			do: func(t *testing.T, a *App) {
				t.Helper()
				stepN(a, 2)
				if err := a.Open("/r/other.nes"); err != nil {
					t.Fatalf("failed: %v", err)
				}
				stepN(a, 1)
			},
			want: []sinkResult{
				{path: testAlwaysDir + "/fake-20261211-120304.mp4", opts: fakeOpts, sizes: frameSizes(2), closed: true},
				{path: testAlwaysDir + "/other-20261211-120404.mp4", opts: fakeOpts, sizes: frameSizes(1)},
			},
		},
		{
			name:   "when app is closed, save segment",
			always: oneMinute,
			do:     func(_ *testing.T, a *App) { stepN(a, 2); a.Close() },
			want:   []sinkResult{{path: testAlwaysDir + "/fake-20261211-120304.mp4", opts: fakeOpts, sizes: frameSizes(2), closed: true}},
		},
		{
			name:   "when turned off, save segment",
			always: oneMinute,
			do: func(_ *testing.T, a *App) {
				stepN(a, 2)
				a.setAlwaysRecord(func(r *AlwaysRecord) { r.On = false })
				stepN(a, 2)
			},
			want: []sinkResult{{path: testAlwaysDir + "/fake-20261211-120304.mp4", opts: fakeOpts, sizes: frameSizes(2), closed: true}},
		},
		{
			name:   "when F9 recording is also on, write both",
			always: oneMinute,
			do: func(_ *testing.T, a *App) {
				stepN(a, 1)
				a.ToggleRecording()
				stepN(a, 2)
			},
			want: []sinkResult{
				{path: testAlwaysDir + "/fake-20261211-120304.mp4", opts: fakeOpts, sizes: frameSizes(3)},
				{path: "/r/fake-20261211-120404.mp4", opts: fakeOpts, sizes: frameSizes(2)},
			},
			wantNotice: "録画を始めました",
		},
		{
			name:   "when panel is set, write it with each frame",
			always: oneMinute,
			do: func(_ *testing.T, a *App) {
				a.SetVideoPanel(func(w, h int) *image.RGBA { return image.NewRGBA(image.Rect(0, 0, w*VideoScale, h+1)) })
				stepN(a, 1)
			},
			want: []sinkResult{{path: testAlwaysDir + "/fake-20261211-120304.mp4", opts: fakeOpts, sizes: frameSizes(1), panels: []image.Point{{6, 3}}}},
		},
		{
			name:       "when ffmpeg is not found, tell how to install once",
			video:      fakeVideo{startErr: fmt.Errorf("no ffmpeg: %w", ErrVideoEncoderNotFound)},
			always:     oneMinute,
			do:         func(_ *testing.T, a *App) { stepN(a, 2) },
			wantNotice: "常時録画できません: ffmpeg が見つかりません（macOS は brew install ffmpeg で入ります）",
			wantErr:    true,
		},
		{
			name:   "when frame cannot be written, stop without saving",
			video:  fakeVideo{writeErr: errFake},
			always: oneMinute,
			do: func(_ *testing.T, a *App) {
				stepN(a, 1)
				flushVideos(a) // 書けなかったことは、書いたあとのフレームで分かる
				stepN(a, 1)
			},
			want:       []sinkResult{{path: testAlwaysDir + "/fake-20261211-120304.mp4", opts: fakeOpts, aborted: true}},
			wantNotice: "常時録画に失敗したので止めました",
			wantErr:    true,
		},
		{
			name:   "when last frame of segment cannot be written, stop without starting next one",
			video:  fakeVideo{writeErr: errFake},
			always: oneMinute,
			do: func(_ *testing.T, a *App) {
				stepN(a, 1)
				a.stopAlwaysSegment()
				a.waitRecordings()
				stepN(a, 2)
			},
			want:       []sinkResult{{path: testAlwaysDir + "/fake-20261211-120304.mp4", opts: fakeOpts, aborted: true}},
			wantNotice: "常時録画に失敗したので止めました",
			wantErr:    true,
		},
		{
			name:       "when segment cannot be saved, tell it",
			video:      fakeVideo{closeErr: errFake},
			always:     oneMinute,
			do:         func(_ *testing.T, a *App) { stepN(a, 1); a.Close() },
			want:       []sinkResult{{path: testAlwaysDir + "/fake-20261211-120304.mp4", opts: fakeOpts, sizes: frameSizes(1), closed: true}},
			wantNotice: "常時録画の動画を保存できません: fake-20261211-120304.mp4",
			wantErr:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			video := tt.video
			a, _ := newAlwaysApp(t, &video, nil, tt.always)
			a.TakeNotice()
			tt.do(t, a)
			flushVideos(a)
			// 区切りは別の goroutine で保存するので、保存し終えるのを待つ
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

func TestAppAlwaysRecordStartFailure(t *testing.T) {
	t.Parallel()

	noFFmpeg := fmt.Errorf("no ffmpeg: %w", ErrVideoEncoderNotFound)
	tests := []struct {
		name       string
		startErr   error
		mkdirErr   error
		do         func(t *testing.T, a *App)
		wantStarts int // Start を呼んだ回数
		wantNotice string
	}{
		{
			name:       "when failed once, do not try again on next frames",
			startErr:   noFFmpeg,
			do:         func(_ *testing.T, a *App) { stepN(a, 3) },
			wantStarts: 1,
			wantNotice: "常時録画できません: ffmpeg が見つかりません（macOS は brew install ffmpeg で入ります）",
		},
		{
			name:     "when turned on again, try again at once",
			startErr: noFFmpeg,
			do: func(_ *testing.T, a *App) {
				stepN(a, 1)
				a.TakeNotice()
				a.setAlwaysRecord(func(r *AlwaysRecord) { r.On = false })
				a.setAlwaysRecord(func(r *AlwaysRecord) { r.On = true })
			},
			wantStarts: 2,
			wantNotice: "常時録画できません: ffmpeg が見つかりません（macOS は brew install ffmpeg で入ります）",
		},
		{
			name:     "when another ROM is opened, try again",
			startErr: noFFmpeg,
			do: func(t *testing.T, a *App) {
				t.Helper()
				stepN(a, 1)
				if err := a.Open("/r/other.nes"); err != nil {
					t.Fatalf("failed: %v", err)
				}
				stepN(a, 1)
			},
			wantStarts: 2,
			wantNotice: "常時録画できません: ffmpeg が見つかりません（macOS は brew install ffmpeg で入ります）",
		},
		{
			name:       "when folder cannot be made, tell it without starting",
			mkdirErr:   errors.New("fake error"),
			do:         func(_ *testing.T, a *App) { stepN(a, 2) },
			wantStarts: 0,
			wantNotice: "常時録画できません: " + fileErrorReason(errors.New("fake error")),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			video := fakeVideo{startErr: tt.startErr}
			a, st := newAlwaysApp(t, &video, nil, AlwaysRecord{On: true, Minutes: 1, Keep: 3})
			st.mkdirErr = tt.mkdirErr
			tt.do(t, a)
			if video.starts != tt.wantStarts {
				t.Errorf("wrong starts\nwant:%d\ngot :%d", tt.wantStarts, video.starts)
			}
			if got := a.TakeNotice(); got != tt.wantNotice {
				t.Errorf("wrong notice\nwant:%q\ngot :%q", tt.wantNotice, got)
			}
			if a.TakeError() == nil {
				t.Errorf("wrong error\nwant:error\ngot :nil")
			}
		})
	}
}

func TestAppAlwaysRecording(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		startErr error
		off      bool
		do       func(a *App)
		want     bool
	}{
		{name: "when on and game is running, true", do: func(a *App) { stepN(a, 1) }, want: true},
		{name: "when segment has just been saved, still true", do: func(a *App) { stepN(a, framesPerMinute) }, want: true},
		{name: "when off, false", off: true, do: func(a *App) { stepN(a, 1) }},
		{name: "when turned off while recording, false", do: func(a *App) {
			stepN(a, 1)
			a.setAlwaysRecord(func(r *AlwaysRecord) { r.On = false })
		}},
		{name: "when it cannot start, false", startErr: ErrVideoEncoderNotFound, do: func(a *App) { stepN(a, 1) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a, _ := newAlwaysApp(t, &fakeVideo{startErr: tt.startErr}, nil, AlwaysRecord{On: !tt.off, Minutes: 1, Keep: 3})
			tt.do(a)
			if got := a.AlwaysRecording(); got != tt.want {
				t.Errorf("wrong always recording\nwant:%v\ngot :%v", tt.want, got)
			}
			a.waitRecordings()
		})
	}
}

func TestAppAlwaysRecordAvoidsSavingPath(t *testing.T) {
	t.Parallel()

	// 時計を止めて、オフ→オンを同じ秒にする。保存している途中の区切りと同じ名前にしない
	video := fakeVideo{}
	st := newFakeStorage(map[string]string{"/r/fake.nes": "rom"})
	on := true
	a := NewApp(NewCatalog(fakeFactory{system: "nes", ext: ".nes"}), st, AppOptions{
		Controls: testControls, ROMChooser: &fakeChooser{}, Clock: testClock(), Video: &video, AlwaysRecordDir: testAlwaysDir,
		AlwaysRecord: AlwaysRecordOverride{On: &on},
	})
	if err := a.Open("/r/fake.nes"); err != nil {
		t.Fatalf("failed to open ROM: %v", err)
	}
	stepN(a, 1)
	a.setAlwaysRecord(func(r *AlwaysRecord) { r.On = false })
	a.setAlwaysRecord(func(r *AlwaysRecord) { r.On = true })
	stepN(a, 1)
	flushVideos(a)
	a.waitRecordings()
	var got []string
	for _, r := range video.results() {
		got = append(got, r.path)
	}
	want := []string{testAlwaysDir + "/fake-20261211-120304.mp4", testAlwaysDir + "/fake-20261211-120304-2.mp4"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("wrong paths\nwant:%q\ngot :%q", want, got)
	}
}

func TestAppPruneAlwaysRecord(t *testing.T) {
	t.Parallel()

	const (
		a1  = testAlwaysDir + "/a-20261210-090000.mp4"
		b1  = testAlwaysDir + "/b-20261210-100000.mp4"
		b2  = testAlwaysDir + "/b-20261210-100000-2.mp4"
		c1  = testAlwaysDir + "/c-20261210-110000.mp4"
		new = testAlwaysDir + "/fake-20261211-120304.mp4"
	)
	// 保存先にもとからあるファイル。常時録画の名前のものが 4 つ（同じ日時の 2 つ目を含む）と、触れてはいけないもの
	others := []string{testAlwaysDir + "/memo.txt", testAlwaysDir + "/old.mp4", testAlwaysDir + "/sub/d-20261201-000000.mp4", "/r/fake.nes", "/r/other.nes"}
	errFake := errors.New("fake error")
	tests := []struct {
		name       string
		always     AlwaysRecord
		readDirErr error
		removeErr  error
		do         func(a *App)
		want       []string // 残る常時録画の動画（others は必ず残る）
		wantErr    bool
	}{
		{
			name:   "when started with on, remove oldest beyond keep",
			always: AlwaysRecord{On: true, Minutes: 1, Keep: 2},
			want:   []string{b2, c1},
		},
		{
			name:   "when started with off, remove nothing",
			always: AlwaysRecord{Minutes: 1, Keep: 1},
			want:   []string{a1, b1, b2, c1},
		},
		{
			name:   "when keep is lowered on settings, remove nothing until segment is saved",
			always: AlwaysRecord{On: true, Minutes: 1, Keep: 6},
			do:     func(a *App) { a.setAlwaysRecord(func(r *AlwaysRecord) { r.Keep = 1 }) },
			want:   []string{a1, b1, b2, c1},
		},
		{
			name:   "when segment is saved, remove beyond keep counting it",
			always: AlwaysRecord{On: true, Minutes: 1, Keep: 2},
			do: func(a *App) {
				// 偽の動画はファイルを作らないので、保存し終えた区切りを置いてから、保存し終えたことにする
				a.st.(*fakeStorage).files[new] = []byte{}
				a.finishSaving(&savingVideo{path: new, segment: true}, nil)
			},
			want: []string{c1, new},
		},
		{
			name:   "when segment cannot be saved, remove nothing",
			always: AlwaysRecord{On: true, Minutes: 1, Keep: 6},
			do: func(a *App) {
				a.always.Keep = 1
				a.finishSaving(&savingVideo{path: new, segment: true}, errFake)
			},
			want:    []string{a1, b1, b2, c1},
			wantErr: true,
		},
		{
			name:       "when folder does not exist, do nothing",
			always:     AlwaysRecord{On: true, Minutes: 1, Keep: 1},
			readDirErr: fmt.Errorf("fake: %w", fs.ErrNotExist),
			want:       []string{a1, b1, b2, c1},
		},
		{
			name:       "when folder cannot be read, keep files and log error",
			always:     AlwaysRecord{On: true, Minutes: 1, Keep: 1},
			readDirErr: errFake,
			want:       []string{a1, b1, b2, c1},
			wantErr:    true,
		},
		{
			name:      "when file cannot be removed, keep it and log error",
			always:    AlwaysRecord{On: true, Minutes: 1, Keep: 1},
			removeErr: errFake,
			want:      []string{a1, b1, b2, c1},
			wantErr:   true,
		},
		{
			name:      "when file is already removed, ignore it",
			always:    AlwaysRecord{On: true, Minutes: 1, Keep: 1},
			removeErr: fmt.Errorf("fake: %w", fs.ErrNotExist),
			want:      []string{a1, b1, b2, c1},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := map[string]string{a1: "", b1: "", b2: "", c1: ""}
			for _, p := range others {
				files[p] = ""
			}
			st := newFakeStorage(files)
			st.readDirErr, st.removeErr = tt.readDirErr, tt.removeErr
			a := NewApp(NewCatalog(fakeFactory{system: "nes", ext: ".nes"}), st, AppOptions{
				Controls: testControls, ROMChooser: &fakeChooser{}, Clock: testClock(), Video: &fakeVideo{}, AlwaysRecordDir: testAlwaysDir,
				AlwaysRecord: AlwaysRecordOverride{On: &tt.always.On, Minutes: &tt.always.Minutes, Keep: &tt.always.Keep},
			})
			if tt.do != nil {
				tt.do(a)
			}
			got := slices.Sorted(maps.Keys(st.files))
			want := slices.Sorted(slices.Values(append(slices.Clone(others), tt.want...)))
			if !reflect.DeepEqual(got, want) {
				t.Errorf("wrong files\nwant:%q\ngot :%q", want, got)
			}
			if got := a.TakeError() != nil; got != tt.wantErr {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErr, got)
			}
		})
	}
}

func TestAppAlwaysRecordSettings(t *testing.T) {
	t.Parallel()

	on := true
	// 設定のページの項目（カーソルは「ウィンドウの大きさ」から始まる）を選ぶキー
	keysOn := []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter}
	keysMinutes := []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter}
	keysKeep := []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter}
	// 「保存先」の 2 行は選べないので、「残す世代」の次は「ボタンの割り当て...」、その次が「保存する」
	keysSave := []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter}
	tests := []struct {
		name       string
		config     string
		override   AlwaysRecordOverride
		noDir      bool // 常時録画のフォルダを渡さない（常時録画できない）
		keys       []MenuKey
		want       AlwaysRecord
		wantItems  []string
		wantKeys   []string // 項目の右端の表記。nil なら確かめない
		wantConfig string   // 操作したあとの設定のファイル。空なら書いていない（元の config のまま）ことを確かめる
	}{
		{
			name: "when no config, show default values and folder",
			want: AlwaysRecord{Minutes: 5, Keep: 3},
			wantItems: []string{
				"ウィンドウの大きさ: 2 倍", "フルスクリーン: オフ", "FPS を表示: オフ", "情報パネルを表示: オフ",
				"常時録画: オフ", "1ファイルの長さ: 5 分", "残す世代: 3", "保存先:", "  ~/always",
				"ボタンの割り当て...", "保存する", "戻る",
			},
			wantKeys: []string{"", "", "", "", "", "", "", "", "", "", "", ""},
		},
		{
			name:      "when always recording is not available, do not show items",
			noDir:     true,
			want:      AlwaysRecord{Minutes: 5, Keep: 3},
			wantItems: []string{"ウィンドウの大きさ: 2 倍", "フルスクリーン: オフ", "FPS を表示: オフ", "情報パネルを表示: オフ", "ボタンの割り当て...", "保存する", "戻る"},
		},
		{
			name:   "when config has settings, use them",
			config: `{"always_record":true,"always_record_minutes":10,"always_record_keep":6}`,
			want:   AlwaysRecord{On: true, Minutes: 10, Keep: 6},
		},
		{
			name:   "when config values are out of range, use defaults",
			config: `{"always_record_minutes":2,"always_record_keep":7}`,
			want:   AlwaysRecord{Minutes: 5, Keep: 3},
		},
		{
			name:     "when on is chosen, turn on but not saved",
			keys:     keysOn,
			want:     AlwaysRecord{On: true, Minutes: 5, Keep: 3},
			wantKeys: []string{"", "", "", "", "", "", "", "", "", "", "未保存", ""},
		},
		{
			name:   "when minutes is chosen at last choice, go back to first",
			config: `{"always_record_minutes":10}`,
			keys:   keysMinutes,
			want:   AlwaysRecord{Minutes: 1, Keep: 3},
		},
		{
			name:   "when keep is chosen at max, go back to 1",
			config: `{"always_record_keep":6}`,
			keys:   keysKeep,
			want:   AlwaysRecord{Minutes: 5, Keep: 1},
		},
		{
			name:       "when changed and saved, write shown values",
			keys:       append(append(slices.Clone(keysOn), MenuKeyUp, MenuKeyUp, MenuKeyUp, MenuKeyUp), keysSave...),
			want:       AlwaysRecord{On: true, Minutes: 5, Keep: 3},
			wantKeys:   []string{"", "", "", "", "", "", "", "", "", "", "", ""},
			wantConfig: "{\n  \"window_scale\": 2,\n  \"always_record\": true,\n  \"always_record_minutes\": 5,\n  \"always_record_keep\": 3\n}\n",
		},
		{
			name:     "when overridden, use override value as unsaved",
			override: AlwaysRecordOverride{On: &on},
			want:     AlwaysRecord{On: true, Minutes: 5, Keep: 3},
			wantKeys: []string{"", "", "", "", "", "", "", "", "", "", "未保存", ""},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			files := map[string]string{}
			if tt.config != "" {
				files[testConfigPath] = tt.config
			}
			st := newFakeStorage(files)
			opts := AppOptions{
				Controls: testControls, ROMChooser: &fakeChooser{}, ConfigPath: testConfigPath, HomeDir: "/cache", Clock: testClock(),
				Video: &fakeVideo{}, AlwaysRecordDir: testAlwaysDir, AlwaysRecord: tt.override,
			}
			if tt.noDir {
				opts.AlwaysRecordDir = ""
			}
			a := NewApp(NewCatalog(badROMFactory{}), st, opts)
			a.MenuView(20)
			press(a, keysToSettings...)
			press(a, tt.keys...)
			if got := a.AlwaysRecordSetting(); got != tt.want {
				t.Errorf("wrong setting\nwant:%+v\ngot :%+v", tt.want, got)
			}
			v := a.MenuView(20)
			if tt.wantItems != nil && !reflect.DeepEqual(itemTexts(v), tt.wantItems) {
				t.Errorf("wrong items\nwant:%#v\ngot :%#v", tt.wantItems, itemTexts(v))
			}
			if tt.wantKeys != nil && !reflect.DeepEqual(v.Keys, tt.wantKeys) {
				t.Errorf("wrong keys\nwant:%#v\ngot :%#v", tt.wantKeys, v.Keys)
			}
			got := string(st.files[testConfigPath])
			want := tt.wantConfig
			if want == "" {
				want = tt.config
			}
			if got != want {
				t.Errorf("wrong config\nwant:%q\ngot :%q", want, got)
			}
		})
	}
}

func TestShortPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		home string
		path string
		want string
	}{
		{name: "when path is in home, replace home with ~", home: "/home/k", path: "/home/k/.cache/x", want: "~/.cache/x"},
		{name: "when path is outside home, keep it", home: "/home/k", path: "/var/cache/x", want: "/var/cache/x"},
		{name: "when path only shares prefix, keep it", home: "/home/k", path: "/home/kk/x", want: "/home/kk/x"},
		{name: "when home is unknown, keep it", path: "/home/k/x", want: "/home/k/x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := &App{opts: AppOptions{HomeDir: tt.home}}
			if got := a.shortPath(tt.path); got != tt.want {
				t.Errorf("wrong path\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}

// fakeFolders は開いたフォルダを覚える（FolderOpener の偽物）。err があれば返す。
type fakeFolders struct {
	err    error
	opened []string
}

func (f *fakeFolders) OpenFolder(dir string) error {
	if f.err != nil {
		return f.err
	}
	f.opened = append(f.opened, dir)
	return nil
}

func TestAppOpenAlwaysRecordDir(t *testing.T) {
	t.Parallel()

	errFake := errors.New("fake error")
	// 設定のページの「保存先のフォルダを開く」を選ぶキー（カーソルは「ウィンドウの大きさ」から始まる）
	keysOpen := []MenuKey{MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyDown, MenuKeyEnter}
	tests := []struct {
		name       string
		openErr    error
		mkdirErr   error
		wantOpened []string
		wantMsg    string
		wantErr    bool
	}{
		{
			name:       "when chosen, make and open folder",
			wantOpened: []string{testAlwaysDir},
		},
		{
			name:    "when folder cannot be opened, tell it",
			openErr: errFake,
			wantMsg: "保存先のフォルダを開けませんでした",
			wantErr: true,
		},
		{
			name:     "when folder cannot be made, tell it without opening",
			mkdirErr: errFake,
			wantMsg:  "保存先のフォルダを開けませんでした",
			wantErr:  true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			st := newFakeStorage(nil)
			st.mkdirErr = tt.mkdirErr
			folders := &fakeFolders{err: tt.openErr}
			a := NewApp(NewCatalog(badROMFactory{}), st, AppOptions{
				Controls: testControls, ROMChooser: &fakeChooser{}, Clock: testClock(), Video: &fakeVideo{}, AlwaysRecordDir: testAlwaysDir, Folders: folders,
			})
			a.MenuView(20)
			press(a, keysToSettings...)
			v := a.MenuView(20)
			if i := slices.Index(v.Items, "保存先のフォルダを開く"); i != 7 {
				t.Fatalf("wrong items\nwant:%q at 7\ngot :%q", "保存先のフォルダを開く", v.Items)
			}
			press(a, keysOpen...)
			if !reflect.DeepEqual(folders.opened, tt.wantOpened) {
				t.Errorf("wrong opened\nwant:%q\ngot :%q", tt.wantOpened, folders.opened)
			}
			wantMade := []string{testAlwaysDir}
			if tt.mkdirErr != nil {
				wantMade = nil
			}
			if !reflect.DeepEqual(st.madeDirs, wantMade) {
				t.Errorf("wrong made dirs\nwant:%q\ngot :%q", wantMade, st.madeDirs)
			}
			if got := a.MenuView(20).Message; got != tt.wantMsg {
				t.Errorf("wrong message\nwant:%q\ngot :%q", tt.wantMsg, got)
			}
			if got := a.TakeError() != nil; got != tt.wantErr {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErr, got)
			}
		})
	}
}
