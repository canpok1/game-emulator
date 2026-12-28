package emulator

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 録画の流れ:
//   - 始める: F9（ToggleRecording）かメニューの「録画を始める」（recordAction）、AI の操作（Remote.StartRecording）。ROM と同じフォルダの「ROM名-日時.mp4」に書く
//   - 書く: Step が進めたフレームごとに recordFrame が videoQueue にため、別の goroutine が書く（メニューを開いて止めているあいだは書かない）
//   - 止める: F9・メニューの「録画を止めて保存する」・AI の操作（Remote.StopRecording。AI が始めた録画だけ）・別の ROM を開く（switchSession）・終了（Close）。電源の入れ直しとステートの読み込みでは止めない
//   - 保存: 書き終えるのに時間がかかる（たまっているフレームと、音の AAC への変換など）ので、ゲームを止めないよう別の goroutine で行い、
//     終わったら CollectRecordings で結果を知らせる。Close は保存が終わるまで待つ

// VideoScale は録画の画面を、ハードの画面の何倍にするか（画面なしの -video-scale の既定と同じ）。
const VideoScale = 3

// videoExt は録画のファイルの拡張子。
const videoExt = ".mp4"

// recording は録画している途中の動画。
type recording struct {
	queue    *videoQueue
	path     string
	frames   int     // これまでに videoQueue に渡したフレームの数（まだ書いていないものも数える）
	fps      float64 // ハードの 1 秒あたりのフレーム数
	byRemote bool    // AI が始めたか（Remote.StartRecording）。AI が止められるのは、AI が始めた録画だけ
}

// savingVideo は止めたあと、別の goroutine で保存している動画。
type savingVideo struct {
	path    string
	segment bool       // 常時録画の区切りか。区切りなら、保存できても知らせず、古い区切りを消す
	done    chan error // 保存が終わると結果が 1 つ届く
	result  chan error // finishSaving が結果を 1 つ入れる（Remote.StopRecording が保存を待つため。待たないなら nil）。
	// 待つのをやめて受け取らないこともあるので、空きのあるチャネルにする
	byRemote bool // AI が始めた録画か
}

// VideoPanel は、w×h のハードの画面の録画で、VideoScale 倍に拡大した画面の下に足す帯（AI の様子を出す帯など）を返す。
// 幅は w の VideoScale 倍で、nil は返さない。App がフレームごとに、Step の中で（ゲームループの goroutine で）呼ぶ。返した帯は、次に呼ぶまで書き換えない。
type VideoPanel func(w, h int) *image.RGBA

// SetVideoPanel は録画の画面の下に足す帯を作るものを決める。nil なら足さず、ハードの画面を VideoEncoder が VideoScale 倍にして書く。
// 足すときは、拡大も App がする（composeVideo）。
// インフラ層（internal/infra/desktop）が、ウィンドウに出しているもの（AI の様子を出す帯）を動画にも入れるのに使う。録画を始める前に呼ぶ。
func (a *App) SetVideoPanel(p VideoPanel) {
	a.videoPanel = p
}

// startVideo は path に書く動画を始める（録画と常時録画で共通）。
func (a *App) startVideo(path string) (recording, error) {
	scale := VideoScale
	if a.videoPanel != nil {
		// 拡大は composeVideo がする
		scale = 1
	}
	fps := a.session.Machine().Info().FPS
	sink, err := a.opts.Video.Start(path, VideoOptions{Scale: scale, FPS: fps, SampleRate: a.opts.Machine.SampleRate})
	if err != nil {
		return recording{}, err //nolint:wrapcheck // 呼ぶ側が、録画か常時録画かを添えて包む
	}
	return recording{queue: newVideoQueue(sink), path: path, fps: fps}, nil
}

// CanRecord は録画できるか（AppOptions の Video と、ファイル名の日時を取る Clock があり、ROM を開いている）を返す。
func (a *App) CanRecord() bool {
	return a.opts.Video != nil && a.opts.Clock != nil && a.session != nil
}

// Recording は、録画した長さ（書いたフレームの数をハードの FPS で割ったもの）と、録画しているか（2 つ目）を返す。
func (a *App) Recording() (time.Duration, bool) {
	if a.rec == nil {
		return 0, false
	}
	if a.rec.fps <= 0 {
		return 0, true
	}
	return time.Duration(float64(a.rec.frames) / a.rec.fps * float64(time.Second)), true
}

// ToggleRecording は録画していなければ始め、していれば止めて保存する（ホットキー）。録画できないときと、ファイルを選ぶ画面を出しているあいだは、何もしない。
// 結果（始めた・保存したファイル名・失敗の理由）は、ゲームの画面の知らせ（TakeNotice）と、メニューを開いていればメニューの下に出す。
func (a *App) ToggleRecording() {
	if !a.CanRecord() || a.ChoosingROM() {
		return
	}
	if a.rec != nil {
		a.stopRecording()
	} else if err := a.startRecording(); err != nil {
		a.tell(recordErrorMessage(err))
	}
	a.rebuildRecordItem()
}

// rebuildRecordItem は、メニューを開いたまま録画を始めた・止めたときに、項目（録画を始める・止める）をいまの状態に合わせる。
func (a *App) rebuildRecordItem() {
	if a.menu.visible() {
		a.menu.top().rebuild()
	}
}

// TakeNotice は、ゲームの画面に出す知らせ（録画を始めた・保存したなど）があれば返して忘れる。無ければ空。
// インフラ層が毎ティック呼び、しばらく画面の下に出す。
func (a *App) TakeNotice() string {
	n := a.notice
	a.notice = ""
	return n
}

// tell は知らせ s を、ゲームの画面（TakeNotice）と、メニューを開いていればメニューの下（MenuView の Message）の両方に出す。
// F9 はメニューを開いていても閉じていても押せるので、どちらで押しても見えるようにする。
func (a *App) tell(s string) {
	a.notice = s
	if a.menu.visible() {
		a.message = s
	}
}

// startRecording は ROM と同じフォルダの「ROM名-日時.mp4」に書く録画を始め、「録画を始めました」と知らせる。録画中なら何もしない。
// 失敗したときは知らせず、エラーを返す（出し方は呼ぶ側が決める）。
func (a *App) startRecording() error {
	if a.rec != nil {
		return nil
	}
	path, err := a.newDatedPath(videoExt)
	if err != nil {
		err = fmt.Errorf("failed to start recording, file cannot be named: %w", err)
		a.addErr(err)
		return err
	}
	rec, err := a.startVideo(path)
	if err != nil {
		err = fmt.Errorf("failed to start recording; path: %v: %w", path, err)
		a.addErr(err)
		return err
	}
	a.rec = &rec
	a.tell("録画を始めました")
	return nil
}

// stopRecording は録画を止め、別の goroutine で保存を始める（結果は CollectRecordings で知らせる）。録画していなければ何もしない。
// AI が始めた録画なら、AI のほかが止めたことを覚えておく（remoteRecordEnd）。
// フレームを 1 つも書いていなければ（メニューを開いたまま止めたなど）、保存せずに片付ける。
func (a *App) stopRecording() {
	if a.rec != nil && a.rec.byRemote {
		a.remoteRecordEnd = fmt.Errorf("recording has already ended; path: %v: %w", a.rec.path, errRemoteRecordingEnded)
	}
	a.stopRecordingWithResult(nil)
}

// stopRecordingWithResult は stopRecording と同じことをし、result が nil でなければ、保存の結果を 1 つ入れる（空きのあるチャネルを渡す）。
// 保存を始めなかったとき（録画していない・何も映っていない）は false を返し、result には入れない。
func (a *App) stopRecordingWithResult(result chan error) bool {
	r := a.rec
	if r == nil {
		return false
	}
	a.rec = nil
	if r.frames == 0 {
		r.queue.Abort()
		a.tell("録画を止めました（何も映っていないので保存していません）")
		return false
	}
	s := &savingVideo{path: r.path, done: make(chan error, 1), result: result, byRemote: r.byRemote}
	go func() { s.done <- r.queue.Close() }()
	a.saving = append(a.saving, s)
	a.tell("動画を保存しています...")
	return true
}

// videoPathInUse は path が、撮っている途中か保存している途中の動画（録画・常時録画）のパスかを返す。
func (a *App) videoPathInUse(path string) bool {
	if a.rec != nil && a.rec.path == path || a.alwaysSeg != nil && a.alwaysSeg.rec.path == path {
		return true
	}
	return slices.ContainsFunc(a.saving, func(s *savingVideo) bool { return s.path == path })
}

// CollectRecordings は、保存し終えた動画があれば、その結果（保存したファイル名か失敗）を知らせる。インフラ層が毎ティック呼ぶ。
func (a *App) CollectRecordings() {
	rest := a.saving[:0]
	for _, s := range a.saving {
		select {
		case err := <-s.done:
			a.finishSaving(s, err)
		default:
			rest = append(rest, s)
		}
	}
	clear(a.saving[len(rest):])
	a.saving = rest
}

// waitRecordings は保存している動画がすべて終わるまで待ち、結果を知らせる（終了するとき）。
func (a *App) waitRecordings() {
	for _, s := range a.saving {
		a.finishSaving(s, <-s.done)
	}
	a.saving = nil
}

// finishSaving は保存し終えた動画 s の結果 err を知らせる。
func (a *App) finishSaving(s *savingVideo, err error) {
	if s.result != nil {
		s.result <- err
	}
	if s.segment {
		if errors.Is(err, errVideoWrite) && a.alwaysRecording() {
			// 区切りの終わり間際のフレームを書けなかった。次の区切りも書けないので止める
			a.failAlwaysRecord(s.path, err)
			return
		}
		if err != nil {
			a.addErr(fmt.Errorf("failed to save always recording; path: %v: %w", s.path, err))
			a.tell("常時録画の動画を保存できません: " + filepath.Base(s.path))
			return
		}
		a.pruneAlwaysRecord()
		return
	}
	if err != nil {
		a.addErr(fmt.Errorf("failed to save recording; path: %v: %w", s.path, err))
		if s.byRemote && s.result == nil {
			a.remoteRecordEnd = fmt.Errorf("recording could not be saved; path: %v: %w", s.path, err)
		}
		a.tell("動画を保存できません: " + filepath.Base(s.path))
		return
	}
	a.tell("動画を保存しました: " + filepath.Base(s.path))
}

// recordFrame は録画（F9）か常時録画をしていれば、1 フレームの画面と音を書く（videoQueue にためる）。
// 録画は、前のフレームまでのどれかが書けていなければ止め（途中までのものは保存しない）、知らせる。
// 止める間際のフレームの失敗は、ここではなく保存の結果（finishSaving）で分かる。
func (a *App) recordFrame(out machine.Output) {
	if a.rec == nil && !a.alwaysRecording() {
		return
	}
	var panel *image.RGBA
	if a.videoPanel != nil && out.Frame != nil {
		// 帯は、録画と常時録画で同じものを使う
		panel = a.videoPanel(out.Frame.Rect.Dx(), out.Frame.Rect.Dy())
	}
	// 常時録画は a.rec に触れない
	a.recordAlwaysFrame(out.Frame, panel, out.Audio)
	if a.rec == nil {
		return
	}
	if err := a.rec.queue.WriteFrame(out.Frame, panel, out.Audio); err != nil {
		a.rec.queue.Abort()
		err = fmt.Errorf("failed to record frame, recording is stopped; path: %v: %w", a.rec.path, err)
		a.addErr(err)
		if a.rec.byRemote {
			a.remoteRecordEnd = err
		}
		a.rec = nil
		a.tell("録画に失敗したので止めました")
		return
	}
	a.rec.frames++
}

// recordAction はメニューの録画の項目の動作。録画していなければ始めてメニューを閉じ（すぐ遊ぶところを撮れるように）、
// 始められなければメニューを開いたまま理由を出す。録画していれば止めて保存し、メニューは開いたままにする。
// 項目の文言は開いたときの状態で決まるので、選んだときの状態で動く（F9 で切り替えたあとでも食い違わない）。
func (a *App) recordAction() {
	if a.rec != nil {
		a.stopRecording()
		return
	}
	if err := a.startRecording(); err != nil {
		a.message = recordErrorMessage(err)
		return
	}
	a.menu.close()
}

// recordErrorMessage は録画を始められなかった理由を、画面に出す文にする。
func recordErrorMessage(err error) string {
	return "録画できません: " + recordErrorReason(err)
}

// recordErrorReason は録画（常時録画も）を始められなかった理由を、画面に出す文にする。
func recordErrorReason(err error) string {
	if errors.Is(err, ErrVideoEncoderNotFound) {
		return "ffmpeg が見つかりません（macOS は brew install ffmpeg で入ります）"
	}
	return fileErrorReason(err)
}
