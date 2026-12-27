package emulator

import (
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"sync/atomic"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// videoQueueFrames は videoQueue にためられるフレームの数。これだけたまったら、書き終わるまで WriteFrame が待つ
// （フレームを捨てると動画の画面と音がずれるので、捨てずにゲームを待たせる）。
// 等速の約 0.5 秒ぶんで、VideoEncoder がときどき遅くなるのを吸収する。使うメモリの上限も決まる（1 フレームは、AI の帯を足す NES で約 1 MB）。
const videoQueueFrames = 30

// errVideoWrite は、フレームを動画に書けなかったときのエラー（videoQueue が返す）。書き終えたあとの保存の失敗と見分けるのに使う。
var errVideoWrite = errors.New("failed to write video frame")

// errNilVideoFrame は、書く画面が無いときのエラー。
var errNilVideoFrame = errors.New("failed to queue video frame, frame is nil")

// videoQueue は、録画のフレームをためて、別の goroutine で VideoSink に書く。拡大と帯の合成（composeVideo）も、その goroutine でする。
// どちらもゲームの計算より時間がかかることがあり、待つと倍速が出なくなるため。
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

// videoFrame は書くのを待っている 1 フレーム。中身は写しで、書き終えたら入れ物を使い回す。
type videoFrame struct {
	frame image.RGBA
	panel image.RGBA // 画面の下に足す帯。hasPanel が false なら使わない
	audio []machine.StereoSample
	// hasPanel が true なら、画面を VideoScale 倍にして帯を足す。false なら画面をそのまま書く（拡大は VideoEncoder がする）
	hasPanel bool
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
	var composed *image.RGBA // 帯を足した画面。使い回す
	for f := range q.frames {
		if q.err == nil && !q.aborted.Load() {
			frame := &f.frame
			if f.hasPanel {
				composed = composeVideo(composed, &f.frame, &f.panel)
				frame = composed
			}
			if err := q.sink.WriteFrame(frame, f.audio); err != nil {
				q.err = fmt.Errorf("%w: %w", errVideoWrite, err)
				close(q.failed)
			}
		}
		q.free <- f
	}
}

// WriteFrame は 1 フレームの画面 frame と音 audio を写してためる。panel が nil でなければ、画面を VideoScale 倍にした下に足して書く。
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
	f.hasPanel = panel != nil
	if f.hasPanel {
		copyImage(&f.panel, panel)
	}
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

// composeVideo は frame を VideoScale 倍にして上に置き、その下に panel を置いた画面を返す。panel の幅は拡大した画面と同じにする（狭いと、残りの画素が決まらない）。
// dst があれば、その入れ物を使い回す。
func composeVideo(dst, frame, panel *image.RGBA) *image.RGBA {
	const s = VideoScale
	fw, fh := frame.Rect.Dx(), frame.Rect.Dy()
	if dst == nil {
		dst = &image.RGBA{}
	}
	resizeImage(dst, fw*s, fh*s+panel.Rect.Dy())
	// 1 行を横に s 倍にしてから、それを s 行に写す（ドットをぼかさない）
	for y := range fh {
		src := frame.Pix[y*frame.Stride:][:fw*4]
		rows := dst.Pix[y*s*dst.Stride:][:s*dst.Stride]
		top := rows[:dst.Stride]
		for x := range fw {
			px := binary.NativeEndian.Uint32(src[x*4:])
			out := top[x*s*4:][:s*4]
			for i := range s {
				binary.NativeEndian.PutUint32(out[i*4:], px)
			}
		}
		for i := 1; i < s; i++ {
			copy(rows[i*dst.Stride:], top)
		}
	}
	draw.Draw(dst, image.Rect(0, fh*s, fw*s, dst.Rect.Dy()), panel, panel.Rect.Min, draw.Src)
	return dst
}
