package emulator

import (
	"errors"
	"image"
	"image/color"
	"reflect"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// flushVideoQueue は q にためたフレームがすべて書き終わるのを待つ（入れ物がすべて戻るのを待つ）。
func flushVideoQueue(q *videoQueue) {
	var frames []*videoFrame
	for range videoQueueFrames {
		frames = append(frames, <-q.free)
	}
	for _, f := range frames {
		q.free <- f
	}
}

// writtenFrame は copySink が書いたフレーム。
type writtenFrame struct {
	rect  image.Rectangle
	pix   []byte
	audio []machine.StereoSample
}

// copySink は書いたフレームの中身を写して覚える（VideoSink の偽物）。gate があれば、1 フレームごとに gate から受け取るまで待つ。
type copySink struct {
	gate     chan struct{}
	started  chan struct{} // あれば、書き始めるたびに送る
	writeErr error
	written  []writtenFrame
	closed   bool
	aborted  bool
}

func (s *copySink) WriteFrame(frame *image.RGBA, audio []machine.StereoSample) error {
	if s.started != nil {
		s.started <- struct{}{}
	}
	if s.gate != nil {
		<-s.gate
	}
	if s.writeErr != nil {
		return s.writeErr
	}
	s.written = append(s.written, writtenFrame{rect: frame.Rect, pix: append([]byte(nil), frame.Pix...), audio: append([]machine.StereoSample(nil), audio...)})
	return nil
}

func (s *copySink) Close() error { s.closed = true; return nil }

func (s *copySink) Abort() { s.aborted = true }

func TestVideoQueueWriteFrame(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		n    int // 書くフレームの数
	}{
		{name: "when frame and audio are reused by caller, write them as they were", n: 2},
		{name: "when more frames than queue size are written, write all in order", n: videoQueueFrames*2 + 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sink := &copySink{}
			q := newVideoQueue(sink)
			// ハードと同じように、同じ画面と音の入れ物を使い回す。画面は、端を切ったもの（SubImage）を渡す
			frame := image.NewRGBA(image.Rect(0, 0, 3, 3))
			audio := make([]machine.StereoSample, 2)
			var want []writtenFrame
			for i := range tt.n {
				for j := range frame.Pix {
					frame.Pix[j] = byte(i + j)
				}
				audio[0].L, audio[1].R = float32(i), float32(-i)
				if err := q.WriteFrame(frame.SubImage(image.Rect(1, 1, 3, 3)).(*image.RGBA), nil, audio); err != nil {
					t.Fatalf("wrong error\nwant:nil\ngot :%v", err)
				}
				var pix []byte
				for _, start := range []int{16, 28} { // (1, 1) と (1, 2) から 2 画素ずつ
					pix = append(pix, frame.Pix[start:start+8]...)
				}
				want = append(want, writtenFrame{rect: image.Rect(0, 0, 2, 2), pix: pix, audio: append([]machine.StereoSample(nil), audio...)})
			}
			if err := q.Close(); err != nil {
				t.Fatalf("wrong error\nwant:nil\ngot :%v", err)
			}
			if !reflect.DeepEqual(sink.written, want) {
				t.Errorf("wrong frames\nwant:%#v\ngot :%#v", want, sink.written)
			}
			if !sink.closed {
				t.Errorf("wrong closed\nwant:true\ngot :false")
			}
		})
	}
}

func TestVideoQueueWritePanel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		colors []byte // フレームごとの帯の色（画素のすべてのバイト）
	}{
		{name: "when panel is reused by caller, write it as it was under frame", colors: []byte{10, 20, 30}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sink := &copySink{gate: make(chan struct{})} // すべてためてから書く
			q := newVideoQueue(sink)
			frame := image.NewRGBA(image.Rect(0, 0, 1, 1))
			panel := image.NewRGBA(image.Rect(0, 0, VideoScale, 1))
			for _, c := range tt.colors {
				for i := range panel.Pix {
					panel.Pix[i] = c
				}
				if err := q.WriteFrame(frame, panel, nil); err != nil {
					t.Fatalf("wrong error\nwant:nil\ngot :%v", err)
				}
			}
			close(sink.gate)
			if err := q.Close(); err != nil {
				t.Fatalf("wrong error\nwant:nil\ngot :%v", err)
			}
			var got []byte
			for _, w := range sink.written {
				got = append(got, w.pix[len(w.pix)-1])
			}
			if !reflect.DeepEqual(got, tt.colors) {
				t.Errorf("wrong panels\nwant:%#v\ngot :%#v", tt.colors, got)
			}
		})
	}
}

func TestVideoQueueLimit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		limit int
	}{
		{name: "when queue is full, wait until one frame is written", limit: videoQueueFrames},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sink := &copySink{gate: make(chan struct{})}
			q := newVideoQueue(sink)
			frame := image.NewRGBA(image.Rect(0, 0, 1, 1))
			// 書くほうが止まっていても、上限までは待たずにためられる
			for range tt.limit {
				if err := q.WriteFrame(frame, nil, nil); err != nil {
					t.Fatalf("wrong error\nwant:nil\ngot :%v", err)
				}
			}
			queued := make(chan error, 1)
			go func() { queued <- q.WriteFrame(frame, nil, nil) }()
			select {
			case <-queued:
				t.Fatalf("wrong queue\nwant:wait when full\ngot :no wait")
			case <-time.After(50 * time.Millisecond):
			}
			// 1 フレーム書き終われば、続きをためられる
			sink.gate <- struct{}{}
			if err := <-queued; err != nil {
				t.Fatalf("wrong error\nwant:nil\ngot :%v", err)
			}
			close(sink.gate)
			if err := q.Close(); err != nil {
				t.Fatalf("wrong error\nwant:nil\ngot :%v", err)
			}
			if got, want := len(sink.written), tt.limit+1; got != want {
				t.Errorf("wrong frames\nwant:%d\ngot :%d", want, got)
			}
		})
	}
}

func TestVideoQueueFailure(t *testing.T) {
	t.Parallel()

	errFake := errors.New("fake error")
	frame := image.NewRGBA(image.Rect(0, 0, 1, 1))
	tests := []struct {
		name        string
		writeErr    error
		do          func(q *videoQueue) error
		want        error
		wantWritten int
		wantAborted bool
	}{
		{
			name:     "when frame could not be written, fail on next write",
			writeErr: errFake,
			do: func(q *videoQueue) error {
				_ = q.WriteFrame(frame, nil, nil)
				flushVideoQueue(q)
				err := q.WriteFrame(frame, nil, nil)
				q.Abort()
				return err
			},
			want:        errFake,
			wantAborted: true,
		},
		{
			name:     "when frame could not be written, fail to close and abort",
			writeErr: errFake,
			do: func(q *videoQueue) error {
				_ = q.WriteFrame(frame, nil, nil)
				return q.Close()
			},
			want:        errFake,
			wantAborted: true,
		},
		{
			name: "when frame is nil, fail",
			do: func(q *videoQueue) error {
				defer q.Abort()
				return q.WriteFrame(nil, nil, nil)
			},
			want:        errNilVideoFrame,
			wantAborted: true,
		},
		{
			name: "when aborted, clean up without error",
			do: func(q *videoQueue) error {
				_ = q.WriteFrame(frame, nil, nil)
				flushVideoQueue(q)
				q.Abort()
				return nil
			},
			wantWritten: 1,
			wantAborted: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sink := &copySink{writeErr: tt.writeErr}
			if got := tt.do(newVideoQueue(sink)); !errors.Is(got, tt.want) {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.want, got)
			}
			if len(sink.written) != tt.wantWritten || sink.aborted != tt.wantAborted || sink.closed {
				t.Errorf("wrong sink\nwant:written %d, aborted %v, closed false\ngot :written %d, aborted %v, closed %v",
					tt.wantWritten, tt.wantAborted, len(sink.written), sink.aborted, sink.closed)
			}
		})
	}
}

func TestVideoQueueAbort(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		queued      int
		wantWritten int
	}{
		{name: "when frames are queued, drop all but one being written", queued: 5, wantWritten: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			sink := &copySink{gate: make(chan struct{}), started: make(chan struct{}, tt.queued)}
			q := newVideoQueue(sink)
			for range tt.queued {
				if err := q.WriteFrame(image.NewRGBA(image.Rect(0, 0, 1, 1)), nil, nil); err != nil {
					t.Fatalf("wrong error\nwant:nil\ngot :%v", err)
				}
			}
			<-sink.started
			done := make(chan struct{})
			go func() { q.Abort(); close(done) }()
			for !q.aborted.Load() {
				time.Sleep(time.Millisecond)
			}
			close(sink.gate)
			<-done
			if len(sink.written) != tt.wantWritten || !sink.aborted {
				t.Errorf("wrong sink\nwant:written %d, aborted true\ngot :written %d, aborted %v", tt.wantWritten, len(sink.written), sink.aborted)
			}
		})
	}
}

func TestComposeVideo(t *testing.T) {
	t.Parallel()

	const s = VideoScale
	// 2×10 の画面。左の列は赤、右の列は緑。下に青い帯を足す
	red, green, blue := color.RGBA{R: 0xff, A: 0xff}, color.RGBA{G: 0xff, A: 0xff}, color.RGBA{B: 0xff, A: 0xff}
	frame := image.NewRGBA(image.Rect(0, 0, 2, 10))
	for y := range 10 {
		frame.SetRGBA(0, y, red)
		frame.SetRGBA(1, y, green)
	}
	panel := image.NewRGBA(image.Rect(0, 0, 2*s, 4))
	for i := 0; i < len(panel.Pix); i += 4 {
		copy(panel.Pix[i:], []byte{0, 0, 0xff, 0xff})
	}
	old := image.NewRGBA(image.Rect(0, 0, 50, 50))
	for i := range old.Pix {
		old.Pix[i] = 0x55
	}

	tests := []struct {
		name string
		dst  *image.RGBA
	}{
		{name: "when no image to reuse, make scaled frame with panel under it"},
		{name: "when image is reused, leave nothing of old one", dst: old},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := composeVideo(tt.dst, frame, panel)
			if want := image.Rect(0, 0, 2*s, 10*s+4); got.Rect != want {
				t.Fatalf("wrong size\nwant:%v\ngot :%v", want, got.Rect)
			}
			for y := range got.Rect.Dy() {
				for x := range got.Rect.Dx() {
					want := red
					switch {
					case y >= 10*s:
						want = blue
					case x >= s:
						want = green
					}
					if c := got.RGBAAt(x, y); c != want {
						t.Fatalf("wrong pixel at (%v, %v)\nwant:%#v\ngot :%#v", x, y, want, c)
					}
				}
			}
		})
	}
}
