package headless

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"reflect"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// soundMachine は 2×2 の画面と、1 フレームに 800 サンプルの音を返すハード。
type soundMachine struct{ fakeMachine }

func (soundMachine) RunFrame(machine.Input) machine.Output {
	return machine.Output{Frame: image.NewRGBA(image.Rect(0, 0, 2, 2)), Audio: make([]machine.StereoSample, 800)}
}

// fakeEncoder は動画を書いたことにして、渡されたものを覚える。startErr・writeErr・closeErr があれば返す。
type fakeEncoder struct {
	startErr, writeErr, closeErr error

	path    string
	opts    emulator.VideoOptions
	frames  int
	samples int
	closed  bool
	aborted bool
}

func (e *fakeEncoder) Start(path string, opts emulator.VideoOptions) (emulator.VideoSink, error) {
	if e.startErr != nil {
		return nil, e.startErr
	}
	e.path, e.opts = path, opts
	return e, nil
}

func (e *fakeEncoder) WriteFrame(_, _ *image.RGBA, audio []machine.StereoSample) error {
	if e.writeErr != nil {
		return e.writeErr
	}
	e.frames++
	e.samples += len(audio)
	return nil
}

func (e *fakeEncoder) Close() error {
	if e.closed || e.aborted {
		return nil
	}
	e.closed = true
	return e.closeErr
}

func (e *fakeEncoder) Abort() {
	if !e.closed {
		e.aborted = true
	}
}

func TestRunVideo(t *testing.T) {
	t.Parallel()

	errFake := errors.New("fake error")
	tests := []struct {
		name    string
		enc     *fakeEncoder
		wantLog string
		wantErr error
		want    fakeEncoder // 動かしたあとの enc（エラーは見ない）
	}{
		{
			name:    "when video is written, pass frames and sound and save",
			enc:     &fakeEncoder{},
			wantLog: "frame 3: video saved: out.mp4\nframe 3: done\n",
			want:    fakeEncoder{path: "out.mp4", opts: emulator.VideoOptions{Scale: 2, FPS: 60, SampleRate: VideoSampleRate}, frames: 3, samples: 2400, closed: true},
		},
		{
			name:    "when encoder cannot start, fail before running",
			enc:     &fakeEncoder{startErr: fmt.Errorf("no ffmpeg: %w", emulator.ErrVideoEncoderNotFound)},
			wantErr: emulator.ErrVideoEncoderNotFound,
		},
		{
			name:    "when frame cannot be written, abort",
			enc:     &fakeEncoder{writeErr: errFake},
			wantErr: errFake,
			want:    fakeEncoder{path: "out.mp4", opts: emulator.VideoOptions{Scale: 2, FPS: 60, SampleRate: VideoSampleRate}, aborted: true},
		},
		{
			name:    "when video cannot be saved, fail",
			enc:     &fakeEncoder{closeErr: errFake},
			wantErr: errFake,
			want:    fakeEncoder{path: "out.mp4", opts: emulator.VideoOptions{Scale: 2, FPS: 60, SampleRate: VideoSampleRate}, frames: 3, samples: 2400, closed: true},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var log bytes.Buffer
			opts := Options{Frames: 3, VideoPath: "out.mp4", VideoScale: 2, Video: tt.enc, Log: &log}
			err := Run(emulator.NewSession(soundMachine{}, []byte("rom")), opts)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if tt.wantErr == nil && log.String() != tt.wantLog {
				t.Errorf("wrong log\nwant:%q\ngot :%q", tt.wantLog, log.String())
			}
			got := *tt.enc
			got.startErr, got.writeErr, got.closeErr = nil, nil, nil
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong encoder\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}
