package emulator

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 常時録画の流れ:
//   - オンのあいだ、ゲームを動かしているフレーム（recordFrame）ごとに、決まった長さの区切りの動画に書く。区切りの長さはゲームの時間
//     （フレームの数）で数え、ゲームを止めているあいだは書かない
//   - 区切りの長さに届いたら保存して（別の goroutine）、次の区切りを始める
//   - 区切りを保存し終えるたびと、オンで起動したときに、保存先のフォルダ全体（ROM ごとではない）の区切りが「残す世代」より
//     多ければ古いものから消す。設定のページで残す世代を変えたときは消さない（値を回して選ぶ途中で 1 を通るため）
//   - 止める（いまの区切りを保存する）: 設定でオフにする・別の ROM を開く・終了。電源の入れ直しとステートの読み込みでは続ける
//   - F9 の録画（app_video.go）とは別に動き、同時に撮れる

// AlwaysRecordMinutesChoices は 1 つの区切りの長さ（分）として選べる値（スライスは const にできないので var）。
var AlwaysRecordMinutesChoices = []int{1, 3, 5, 10}

// 常時録画の設定の決まり。
const (
	// DefaultAlwaysRecordMinutes は設定で決めていないときの区切りの長さ（分）。
	DefaultAlwaysRecordMinutes = 5
	// MaxAlwaysRecordKeep は残す世代として選べる上限（下限は 1）。
	MaxAlwaysRecordKeep = 6
	// DefaultAlwaysRecordKeep は設定で決めていないときの残す世代。
	DefaultAlwaysRecordKeep = 3
)

// AlwaysRecord は常時録画の設定。
type AlwaysRecord struct {
	// On は常時録画をするか。
	On bool
	// Minutes は 1 つの区切りの長さ（分。AlwaysRecordMinutesChoices のどれか）。
	Minutes int
	// Keep は残す世代。保存し終えた区切りを、保存先のフォルダ全体で新しいものからいくつ残すか（1〜MaxAlwaysRecordKeep）。
	// 撮っている途中の区切りは数えない。
	Keep int
}

// AlwaysRecordOverride は常時録画の設定のうち、上書きするもの。nil の項目は上書きしない。
type AlwaysRecordOverride struct {
	On      *bool
	Minutes *int
	Keep    *int
}

// apply は r を o で上書きした設定を返す。
func (o AlwaysRecordOverride) apply(r AlwaysRecord) AlwaysRecord {
	if o.On != nil {
		r.On = *o.On
	}
	if o.Minutes != nil {
		r.Minutes = *o.Minutes
	}
	if o.Keep != nil {
		r.Keep = *o.Keep
	}
	return r
}

// alwaysRecordFromConfig は設定から常時録画の設定を作る。範囲の外の値は既定にする。
func alwaysRecordFromConfig(c *Config) AlwaysRecord {
	r := AlwaysRecord{On: c.AlwaysRecord, Minutes: c.AlwaysRecordMinutes, Keep: c.AlwaysRecordKeep}
	if !slices.Contains(AlwaysRecordMinutesChoices, r.Minutes) {
		r.Minutes = DefaultAlwaysRecordMinutes
	}
	if r.Keep < 1 || r.Keep > MaxAlwaysRecordKeep {
		r.Keep = DefaultAlwaysRecordKeep
	}
	return r
}

// AlwaysRecordSetting はいま効いている常時録画の設定を返す。
func (a *App) AlwaysRecordSetting() AlwaysRecord {
	return a.always
}

// CanAlwaysRecord は常時録画ができるか（AppOptions の Video・Clock・AlwaysRecordDir がある）を返す。
// できなければ設定のページに項目を出さない。
func (a *App) CanAlwaysRecord() bool {
	return a.opts.Video != nil && a.opts.Clock != nil && a.opts.AlwaysRecordDir != ""
}

// setAlwaysRecord は常時録画の設定を変える。設定のファイルには書かない（saveSettings で書く）。
// オフにしたら撮っている区切りを保存して止める。残す世代を減らしても、ここでは消さない（次に区切りを保存し終えたときに消す）。
func (a *App) setAlwaysRecord(change func(r *AlwaysRecord)) {
	before := a.always
	change(&a.always)
	if before.On && !a.always.On {
		a.stopAlwaysSegment()
	}
	if !before.On && a.always.On {
		// オンにし直したら、前に始められなかったときでも、もう一度試す。
		// ROM を開いていれば、すぐに区切りを始める。ffmpeg が無いなどで撮れないことを、オンにしたその場で知らせるため。
		// 始めた区切りには、メニューを閉じてゲームが進むまでフレームを書かない
		a.alwaysFailed = false
		a.ensureAlwaysSegment()
	}
}

// nextMinutes は区切りの長さの、選べる値の中で次の値を返す（最後の次は最初）。
func nextMinutes(m int) int {
	i := slices.Index(AlwaysRecordMinutesChoices, m)
	return AlwaysRecordMinutesChoices[(i+1)%len(AlwaysRecordMinutesChoices)]
}

// alwaysSegment は常時録画で撮っている途中の区切り。
type alwaysSegment struct {
	rec       recording
	maxFrames int // この数のフレームを書いたら保存して次の区切りにする
}

// AlwaysRecording は、常時録画をしているか（オンで、ROM を開いていて、失敗して止まっていないか）を返す。F9 の録画は Recording。
// 区切りを替えるあいだ（撮っている区切りが無いフレーム）も true のままにする。
func (a *App) AlwaysRecording() bool {
	return a.always.On && a.CanAlwaysRecord() && a.session != nil && !a.alwaysFailed
}

// recordAlwaysFrame は常時録画がオンなら、撮っている区切りに 1 フレームの画面 frame と音 audio を書く（区切りが無ければ始める）。panel は画面の下に足す帯（無ければ nil）。
// 区切りの長さに届いたら保存する（次のフレームで次の区切りを始める）。
func (a *App) recordAlwaysFrame(frame, panel *image.RGBA, audio []machine.StereoSample) {
	if !a.ensureAlwaysSegment() {
		return
	}
	seg := a.alwaysSeg
	if err := seg.rec.queue.WriteFrame(frame, panel, audio); err != nil {
		a.failAlwaysRecord(seg.rec.path, err)
		return
	}
	seg.rec.frames++
	if seg.rec.frames >= seg.maxFrames {
		a.stopAlwaysSegment()
	}
}

// failAlwaysRecord は、path の区切りにフレームを書けなかった（err）ときに、撮っている区切りを保存せずに片付けて常時録画を止め、知らせる。
// オンにし直すか別の ROM を開くまで試さない。
func (a *App) failAlwaysRecord(path string, err error) {
	if a.alwaysSeg != nil {
		a.alwaysSeg.rec.queue.Abort()
		a.alwaysSeg = nil
	}
	a.alwaysFailed = true
	a.addErr(fmt.Errorf("failed to write always recording frame, always recording is stopped; path: %v: %w", path, err))
	a.tell("常時録画に失敗したので止めました")
}

// ensureAlwaysSegment は、常時録画をするなら撮っている区切りを用意し（無ければ始める）、撮っている区切りがあるかを返す。
// 始められなければ 1 度だけ知らせて alwaysFailed を立て、オンにし直すか別の ROM を開くまで試さない。
func (a *App) ensureAlwaysSegment() bool {
	if !a.AlwaysRecording() {
		return false
	}
	if a.alwaysSeg != nil {
		return true
	}
	if err := a.startAlwaysSegment(); err != nil {
		a.alwaysFailed = true
		a.tell("常時録画できません: " + recordErrorReason(err))
		return false
	}
	return true
}

// startAlwaysSegment は常時録画のフォルダの「ROM名-日時.mp4」に書く区切りを始める。
func (a *App) startAlwaysSegment() error {
	if err := a.st.MkdirAll(a.opts.AlwaysRecordDir); err != nil {
		err = fmt.Errorf("failed to start always recording, dir cannot be made: %w", err)
		a.addErr(err)
		return err
	}
	path, err := a.newDatedPathIn(a.opts.AlwaysRecordDir, videoExt)
	if err != nil {
		err = fmt.Errorf("failed to start always recording, file cannot be named: %w", err)
		a.addErr(err)
		return err
	}
	// 撮るものは F9 の録画（startRecording）と同じ
	rec, err := a.startVideo(path)
	if err != nil {
		err = fmt.Errorf("failed to start always recording; path: %v: %w", path, err)
		a.addErr(err)
		return err
	}
	a.alwaysSeg = &alwaysSegment{
		rec:       rec,
		maxFrames: max(1, int(rec.fps*60*float64(a.always.Minutes))),
	}
	return nil
}

// stopAlwaysSegment は撮っている区切りを、別の goroutine で保存し始める（結果は CollectRecordings で受け取る）。撮っていなければ何もしない。
func (a *App) stopAlwaysSegment() {
	seg := a.alwaysSeg
	if seg == nil {
		return
	}
	a.alwaysSeg = nil
	if seg.rec.frames == 0 {
		seg.rec.queue.Abort()
		return
	}
	s := &savingVideo{path: seg.rec.path, segment: true, done: make(chan error, 1)}
	go func() { s.done <- seg.rec.queue.Close() }()
	a.saving = append(a.saving, s)
}

// alwaysRecordName は常時録画が書くファイル名（ROM名-日時.mp4、同じ日時が続けば ROM名-日時-番号.mp4）に合う。
// 古いものを消すときに、これに合わないファイルには触れない。1 つ目の組が日時、2 つ目が番号。
var alwaysRecordName = regexp.MustCompile(`^.+-(\d{8}-\d{6})(?:-(\d+))?\.mp4$`)

// alwaysRecordFile は常時録画のフォルダにある、常時録画が書いた動画。
type alwaysRecordFile struct {
	name string
	time string // 日時（20060102-150405）
	n    int    // 同じ日時の番号（無ければ 1）
}

// pruneAlwaysRecord は常時録画のフォルダの動画が残す世代より多ければ、古いもの（ファイル名の日時が前のもの）から消す。
// 消すのはフォルダの直下の、常時録画が書く名前のファイルだけ。フォルダがまだ無ければ何もしない。
// 消せなかったときはログ用のエラーを残して続ける（遊ぶのは続けられる）。
func (a *App) pruneAlwaysRecord() {
	dir := a.opts.AlwaysRecordDir
	if dir == "" {
		return
	}
	entries, err := a.st.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err != nil {
		a.addErr(fmt.Errorf("failed to prune always recordings; dir: %v: %w", dir, err))
		return
	}
	var files []alwaysRecordFile
	for _, e := range entries {
		m := alwaysRecordName.FindStringSubmatch(e.Name)
		if e.IsDir || m == nil {
			continue
		}
		n := 1
		if m[2] != "" {
			n, _ = strconv.Atoi(m[2])
		}
		files = append(files, alwaysRecordFile{name: e.Name, time: m[1], n: n})
	}
	// 新しい順に並べ、残す世代より後ろを消す
	slices.SortFunc(files, func(x, y alwaysRecordFile) int {
		return cmp.Or(cmp.Compare(y.time, x.time), cmp.Compare(y.n, x.n), cmp.Compare(y.name, x.name))
	})
	if len(files) <= a.always.Keep {
		return
	}
	for _, f := range files[a.always.Keep:] {
		path := filepath.Join(dir, f.name)
		if err := a.st.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			a.addErr(fmt.Errorf("failed to remove old always recording; path: %v: %w", path, err))
		}
	}
}
