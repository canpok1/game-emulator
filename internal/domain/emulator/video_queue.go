package emulator

import (
	"errors"
	"fmt"
	"image"
	"image/draw"
	"sync/atomic"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// videoQueueFrames は videoQueue にためられるフレームの数。これだけたまったら、書き終わるまで WriteFrame が待つ
// （フレームを捨てると動画の画面と音がずれるので、捨てずにゲームを待たせる）。
// 等速の約 0.5 秒ぶんで、VideoEncoder がときどき遅くなるのを吸収する。使うメモリの上限も決まる（1 フレームの画面は、NES で約 0.2 MB。帯は約 0.6 MB だが、中身が変わらないあいだは同じ画像を指すだけ）。
const videoQueueFrames = 30

// errVideoWrite は、フレームを動画に書けなかったときのエラー（videoQueue が返す）。書き終えたあとの保存の失敗と見分けるのに使う。
var errVideoWrite = errors.New("failed to write video frame")

// errNilVideoFrame は、書く画面が無いときのエラー。
var errNilVideoFrame = errors.New("failed to queue video frame, frame is nil")

// videoQueue は、録画のフレームをためて、別の goroutine で VideoSink に書く。
// 書くのはゲームの計算より時間がかかることがあり、待つと倍速が出なくなるため。
// WriteFrame・Close・Abort はゲームループの goroutine から呼ぶ（Close は WriteFrame を呼び終えたあとなら、別の goroutine からでもよい）。
// 使い終えたら Close か Abort のどちらかを 1 度だけ呼び、そのあとは使わない。
type videoQueue struct {
	sink    VideoSink
	free    chan *videoFrame // 使っていない入れ物。空なら、たまっている数が上限
	frames  chan *videoFrame // 書くのを待っているフレーム
	done    chan struct{}    // 書く goroutine が終わったら閉じる
	failed  chan struct{}    // 書くのに失敗したら閉じる
	err     error            // 失敗の理由。failed を閉じる前に入れる
	aborted atomic.Bool      // たまっているフレームを書かずに捨てるか
}

// videoFrame は書くのを待っている 1 フレーム。frame と audio は写しで、書き終えたら入れ物を使い回す。
type videoFrame struct {
	frame image.RGBA
	panel *image.RGBA // 画面の下に足す帯。書き換えられないので写さない。nil なら足さない
	audio []machine.StereoSample
}

// newVideoQueue は sink に書く videoQueue を作り、書く goroutine を始める。
func newVideoQueue(sink VideoSink) *videoQueue {
	q := &videoQueue{
		sink:   sink,
		free:   make(chan *videoFrame, videoQueueFrames),
		frames: make(chan *videoFrame, videoQueueFrames),
		done:   make(chan struct{}),
		failed: make(chan struct{}),
	}
	for range videoQueueFrames {
		q.free <- &videoFrame{}
	}
	go q.run()
	return q
}

// run はたまったフレームを順に書く。失敗したら、残りは書かずに捨てる（WriteFrame が待ち続けないよう、入れ物は返す）。
func (q *videoQueue) run() {
	defer close(q.done)
	for f := range q.frames {
		if q.err == nil && !q.aborted.Load() {
			if err := q.sink.WriteFrame(&f.frame, f.panel, f.audio); err != nil {
				q.err = fmt.Errorf("%w: %w", errVideoWrite, err)
				close(q.failed)
			}
		}
		f.panel = nil // 使い終えた帯のメモリを放せるようにする
		q.free <- f
	}
}

// WriteFrame は 1 フレームの画面 frame と音 audio を写してためる。panel が nil でなければ、画面の下に足す帯として、写さずに VideoSink へ渡す（あとから書き換えてはいけない）。
// 上限までたまっていたら、1 つ書き終わるまで待つ。前のフレームを書くのに失敗していたら、そのエラーを返す
// （失敗は、起きたあとの WriteFrame か Close で分かる）。
func (q *videoQueue) WriteFrame(frame, panel *image.RGBA, audio []machine.StereoSample) error {
	if frame == nil {
		return errNilVideoFrame
	}
	f := <-q.free
	// 待っているあいだに失敗することもあるので、入れ物を取ってから確かめる
	select {
	case <-q.failed:
		q.free <- f
		return q.err
	default:
	}
	copyImage(&f.frame, frame)
	f.panel = panel
	f.audio = append(f.audio[:0], audio...)
	q.frames <- f
	return nil
}

// Close はたまっているフレームを書き終えてから、動画を保存する。時間がかかることがある。
// 書くのに失敗していたら、保存せずに片付けて、そのエラーを返す。
func (q *videoQueue) Close() error {
	close(q.frames)
	<-q.done
	if q.err != nil {
		q.sink.Abort()
		return q.err
	}
	return q.sink.Close() //nolint:wrapcheck // VideoSink のエラーをそのまま渡し、呼ぶ側が包む
}

// Abort はたまっているフレームを捨て、保存せずに片付ける。書いている途中のフレームがあれば、書き終わるのを待つ。
func (q *videoQueue) Abort() {
	q.aborted.Store(true)
	close(q.frames)
	<-q.done
	q.sink.Abort()
}

// copyImage は src の画素を、左上を (0, 0) にして dst に写す。dst の画素の入れ物は、足りれば使い回す。
func copyImage(dst, src *image.RGBA) {
	resizeImage(dst, src.Rect.Dx(), src.Rect.Dy())
	draw.Draw(dst, dst.Rect, src, src.Rect.Min, draw.Src)
}

// resizeImage は img の大きさを w×h にする。画素の入れ物は、足りれば使い回す（中身は決まらない）。
func resizeImage(img *image.RGBA, w, h int) {
	n := w * h * 4
	if cap(img.Pix) < n {
		img.Pix = make([]byte, n)
	}
	img.Pix, img.Stride, img.Rect = img.Pix[:n], w*4, image.Rect(0, 0, w, h)
}
