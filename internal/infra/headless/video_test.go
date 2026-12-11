package headless

import (
	"bytes"
	"errors"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// soundMachine は 2×2 の画面と、1 フレームに 800 サンプルの音を返すハード。
type soundMachine struct{ fakeMachine }

func (soundMachine) RunFrame(machine.Input) machine.Output {
	return machine.Output{Frame: image.NewRGBA(image.Rect(0, 0, 2, 2)), Audio: make([]machine.StereoSample, 800)}
}

// sizeChangingMachine は 2 フレーム目から画面の大きさが変わるハード。
type sizeChangingMachine struct {
	fakeMachine
	frames int
}

func (m *sizeChangingMachine) RunFrame(machine.Input) machine.Output {
	m.frames++
	return machine.Output{Frame: image.NewRGBA(image.Rect(0, 0, 2*m.frames, 2))}
}

func TestRunVideo(t *testing.T) {
	t.Parallel()

	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not in PATH")
	}
	falseCmd, err := exec.LookPath("false")
	if err != nil {
		t.Skip("false is not in PATH")
	}

	tests := []struct {
		name    string
		machine machine.Machine
		ffmpeg  string
		wantLog string // <path> は動画のパス
		wantErr error  // nil でなければ失敗し、動画を作らない
	}{
		{name: "when machine makes sound, save video with sound", machine: soundMachine{}, ffmpeg: ffmpeg, wantLog: "frame 3: video saved: <path>\nframe 3: done\n"},
		{name: "when machine makes no sound, save video without sound", machine: fakeMachine{}, ffmpeg: ffmpeg, wantLog: "frame 3: video saved: <path>\nframe 3: done\n"},
		{name: "when ffmpeg is not found, fail before running", machine: fakeMachine{}, ffmpeg: filepath.Join(t.TempDir(), "missing-ffmpeg"), wantErr: errFFmpegNotFound},
		{name: "when ffmpeg fails, fail", machine: fakeMachine{}, ffmpeg: falseCmd, wantErr: errAny},
		{name: "when frame size changes, fail", machine: &sizeChangingMachine{}, ffmpeg: ffmpeg, wantErr: errAny},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "out.mp4")
			var log bytes.Buffer
			opts := Options{Frames: 3, VideoPath: path, VideoScale: 2, FFmpegPath: tt.ffmpeg, Log: &log}
			err := Run(emulator.NewSession(tt.machine, []byte("rom")), opts)
			if tt.wantErr != nil {
				if err == nil || (!errors.Is(tt.wantErr, errAny) && !errors.Is(err, tt.wantErr)) {
					t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
				}
				if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("wrong video\nwant:not exist\ngot :%v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("failed to run: %v", err)
			}
			if want := bytes.ReplaceAll([]byte(tt.wantLog), []byte("<path>"), []byte(path)); !bytes.Equal(want, log.Bytes()) {
				t.Errorf("wrong log\nwant:%q\ngot :%q", want, log.String())
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("failed to read video: %v", err)
			}
			// MP4 は 4 バイト目から「ftyp」の箱で始まる
			if len(got) < 8 || string(got[4:8]) != "ftyp" {
				t.Errorf("wrong video\nwant:MP4 starting with ftyp box\ngot :%q", got[:min(len(got), 8)])
			}
		})
	}
}

// errAny は「何かのエラーで失敗する」ことだけを確かめるときの印。
var errAny = errors.New("any error")
