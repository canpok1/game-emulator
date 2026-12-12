package emulator

import (
	"errors"
	"fmt"
	"image"
	"path/filepath"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// VideoScale は録画の画面を、ハードの画面の何倍にするか（画面なしの -video-scale の既定と同じ）。
const VideoScale = 3

// videoExt は録画のファイルの拡張子。
const videoExt = ".mp4"

// recording は録画している途中の動画。
type recording struct {
	sink   VideoSink
	path   string
	frames int     // 書いたフレームの数
	fps    float64 // ハードの 1 秒あたりのフレーム数
}

// VideoComposer は録画に書く画面を作る。ハードの画面 frame を受け取り、VideoScale 倍にした画面（AI の様子を出す帯を足すなど）を返す。
// 返した画面は、次に呼ぶまで書き換えない。
type VideoComposer func(frame *image.RGBA) *image.RGBA

// SetVideoComposer は録画に書く画面を作るものを決める。nil ならハードの画面をそのまま VideoScale 倍にして書く。
// インフラ層（internal/infra/desktop）が、ウィンドウに出しているもの（AI の様子を出す帯）を動画にも入れるのに使う。録画を始める前に呼ぶ。
func (a *App) SetVideoComposer(c VideoComposer) {
	a.composer = c
}

// CanRecord は録画できるか（動画を書くものと時計があり、ROM を開いている）を返す。
func (a *App) CanRecord() bool {
	return a.opts.Video != nil && a.opts.Clock != nil && a.session != nil
}

// Recording は録画しているかと、録画した長さ（書いたフレームの数をハードの FPS で割ったもの）を返す。
func (a *App) Recording() (time.Duration, bool) {
	if a.rec == nil {
		return 0, false
	}
	if a.rec.fps <= 0 {
		return 0, true
	}
	return time.Duration(float64(a.rec.frames) / a.rec.fps * float64(time.Second)), true
}

// ToggleRecording は録画していなければ始め、していれば止めて保存する（ホットキー）。録画できなければ何もしない。
// 結果（保存したファイル名や失敗の理由）は知らせ（TakeNotice）とメニューに出す。
func (a *App) ToggleRecording() {
	if !a.CanRecord() {
		return
	}
	if a.rec != nil {
		a.stopRecording()
		return
	}
	if err := a.startRecording(); err != nil {
		a.tell(recordErrorMessage(err))
		return
	}
	a.tell("録画を始めました")
}

// TakeNotice は、ゲームの画面に出す知らせ（録画を始めた・保存したなど）があれば返して忘れる。無ければ空。
// インフラ層が毎ティック呼び、しばらく画面の下に出す。
func (a *App) TakeNotice() string {
	n := a.notice
	a.notice = ""
	return n
}

// tell は知らせ s を、ゲームの画面（TakeNotice）と、メニューを開いていればメニューの下に出す。
func (a *App) tell(s string) {
	a.notice = s
	if a.menu.visible() {
		a.message = s
	}
}

// startRecording は ROM と同じフォルダの「ROM名-日時.mp4」に書く録画を始める。
func (a *App) startRecording() error {
	path, err := a.newDatedPath(videoExt)
	if err != nil {
		a.addErr(err)
		return err
	}
	scale := VideoScale
	if a.composer != nil {
		// 拡大は composer がする
		scale = 1
	}
	fps := a.session.Machine().Info().FPS
	sink, err := a.opts.Video.Start(path, VideoOptions{Scale: scale, FPS: fps, SampleRate: a.opts.Machine.SampleRate})
	if err != nil {
		err = fmt.Errorf("failed to start recording; path: %v: %w", path, err)
		a.addErr(err)
		return err
	}
	a.rec = &recording{sink: sink, path: path, fps: fps}
	return nil
}

// stopRecording は録画を止めて保存し、結果を知らせる。録画していなければ何もしない。
// フレームを 1 つも書いていなければ（メニューを開いたまま止めたなど）、保存せずに片付ける。
func (a *App) stopRecording() {
	r := a.rec
	if r == nil {
		return
	}
	a.rec = nil
	if r.frames == 0 {
		r.sink.Abort()
		a.tell("録画を止めました（何も映っていないので保存していません）")
		return
	}
	if err := r.sink.Close(); err != nil {
		a.addErr(fmt.Errorf("failed to save recording; path: %v: %w", r.path, err))
		a.tell("動画を保存できません")
		return
	}
	a.tell("動画を保存しました: " + filepath.Base(r.path))
}

// recordFrame は録画していれば、1 フレームの画面と音を書く。書けなければ録画を止め（途中までのものは保存しない）、知らせる。
func (a *App) recordFrame(out machine.Output) {
	if a.rec == nil || out.Frame == nil {
		return
	}
	frame := out.Frame
	if a.composer != nil {
		frame = a.composer(frame)
	}
	if err := a.rec.sink.WriteFrame(frame, out.Audio); err != nil {
		a.rec.sink.Abort()
		a.addErr(fmt.Errorf("failed to record frame, recording is stopped; path: %v: %w", a.rec.path, err))
		a.rec = nil
		a.tell("録画に失敗したので止めました")
		return
	}
	a.rec.frames++
}

// recordAction はメニューの「録画を始める」の動作。始められたらメニューを閉じてゲームに戻り、始められなければ理由を出す。
func (a *App) recordAction() {
	if err := a.startRecording(); err != nil {
		a.message = recordErrorMessage(err)
		return
	}
	a.menu.close()
	a.tell("録画を始めました")
}

// recordErrorMessage は録画を始められなかった理由を、画面に出す文にする。
func recordErrorMessage(err error) string {
	if errors.Is(err, ErrVideoEncoderNotFound) {
		return "録画できません: ffmpeg が見つかりません（macOS は brew install ffmpeg で入ります）"
	}
	return "録画できません: " + fileErrorReason(err)
}
