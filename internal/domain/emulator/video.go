package emulator

import (
	"errors"
	"image"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// ErrVideoEncoderNotFound は動画を書くためのもの（ffmpeg）が見つからないときのエラー。VideoEncoder.Start が包んで返す。
var ErrVideoEncoderNotFound = errors.New("video encoder is not found")

// VideoEncoder は画面と音を動画のファイルに書く（ポート）。インフラ層が実装する（internal/infra/ffmpeg）。
// ウィンドウ版の録画と、画面なし（headless）の -video-file が使う。テストでは偽物を使う。
type VideoEncoder interface {
	// Start は path に書く動画を始める。書くもの（ffmpeg）が見つからなければ、ErrVideoEncoderNotFound を包んだエラーを返す。
	// path は VideoSink.Close で書き終えるまで作らない（前からあるファイルは壊さない）。path のフォルダに書けなければ、ここでエラーを返す。
	Start(path string, opts VideoOptions) (VideoSink, error)
}

// VideoOptions は動画の作り方。
type VideoOptions struct {
	// Scale は画面を何倍に拡大するか（1 以上）。拡大はドットをぼかさない（最近傍）。
	Scale int
	// FPS は 1 秒あたりのフレーム数（ハードの machine.Info.FPS）。
	FPS float64
	// SampleRate は音のサンプルレート（Hz）。ハードを作ったときの machine.Options.SampleRate を渡す（0 ならハードは音を作らず、音の無い動画になる）。
	SampleRate int
}

// VideoSink は書いている途中の動画。
type VideoSink interface {
	// WriteFrame は 1 フレームの画面と、そのフレームの音を足す。画面の大きさは最初のフレームで決まり、変わるか nil ならエラーを返す。
	// panel が nil でなければ、VideoOptions.Scale 倍に拡大した画面の下に、panel を拡大せずに足す。panel の幅は、拡大した画面と同じにする。
	// panel の有無と大きさも、最初のフレームで決まる。
	// frame と audio は呼んだあとに書き換えてよい（中で写す）。videoQueue も、同じ画像を使い回して渡す。
	// panel は書き換えてはいけない。中身を変えるときは、別の画像を渡す（前と同じ画像なら、中身も同じとみなして変換を省く）。
	WriteFrame(frame, panel *image.RGBA, audio []machine.StereoSample) error
	// Close は書き終えて path に保存する。フレームを 1 つも書いていなければエラーを返す。2 回目からは何もしない。
	// 時間がかかることがある（音の変換など）。WriteFrame・Abort と同時には呼ばない。
	Close() error
	// Abort は path に書かずに終わり、途中のものを片付ける（途中で失敗したとき）。Close の後は何もしない。
	Abort()
}
