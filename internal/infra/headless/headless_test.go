package headless

import (
	"bytes"
	"errors"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// fakeMachine は 2×2 の画面を返すだけのハード。メモリは読めない（machine.MemoryReader を満たさない）。
type fakeMachine struct{}

func (fakeMachine) RunFrame(machine.Input) machine.Output {
	return machine.Output{Frame: image.NewRGBA(image.Rect(0, 0, 2, 2))}
}
func (fakeMachine) Info() machine.Info         { return machine.Info{System: machine.SystemNES, FPS: 60} }
func (fakeMachine) SaveState() ([]byte, error) { return []byte("0"), nil }
func (fakeMachine) LoadState([]byte) error     { return nil }

func TestRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		opts      Options
		wantLog   string // <dir> は保存先
		wantFiles []string
		outDir    string // 空でなければ一時ディレクトリの下のこの名前（作らない）を PNG の保存先にする
		wantErr   error
	}{
		{
			name:      "when shot every 2 frames, save PNG at even frames",
			opts:      Options{Frames: 4, ShotEvery: 2, Watch: []uint32{0x10}},
			wantLog:   "frame 2: <dir>/frame000002.png\nframe 4: <dir>/frame000004.png\nframe 4: done\n",
			wantFiles: []string{"frame000002.png", "frame000004.png"},
		},
		{
			name:      "when save frame is 0, save state at last frame",
			opts:      Options{Frames: 2, SaveStatePath: "s.state"},
			wantLog:   "frame 2: state saved: <dir>/s.state\nframe 2: done\n",
			wantFiles: []string{"s.state"},
		},
		{
			name:      "when frames is 0 with save state path, save without running",
			opts:      Options{Frames: 0, SaveStatePath: "s.state"},
			wantLog:   "frame 0: state saved: <dir>/s.state\n",
			wantFiles: []string{"s.state"},
		},
		{
			name:    "when frames is 0 and machine cannot read memory, print no watch values",
			opts:    Options{Frames: 0, SaveStatePath: "s.state", Watch: []uint32{1}},
			wantLog: "frame 0: state saved: <dir>/s.state\n", wantFiles: []string{"s.state"},
		},
		{name: "when frames is 0 without save state path, fail", opts: Options{Frames: 0}, wantErr: errOptions},
		{name: "when frames is negative, fail", opts: Options{Frames: -1, SaveStatePath: "s.state"}, wantErr: errOptions},
		{name: "when save frame is after last frame, fail", opts: Options{Frames: 2, SaveStatePath: "s.state", SaveStateFrame: 3}, wantErr: errOptions},
		{name: "when save frame is given without path, fail", opts: Options{Frames: 2, SaveStateFrame: 1}, wantErr: errOptions},
		{name: "when shot frame is after last frame, fail", opts: Options{Frames: 2, ShotFrames: map[int]bool{3: true}}, wantErr: errOptions},
		{name: "when shot every is negative, fail", opts: Options{Frames: 2, ShotEvery: -1}, wantErr: errOptions},
		{name: "when out dir does not exist, fail", opts: Options{Frames: 2, ShotEvery: 1}, outDir: "missing", wantErr: errOptions},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			dir := t.TempDir()
			var log bytes.Buffer
			opts := tt.opts
			opts.OutDir = dir
			if tt.outDir != "" {
				opts.OutDir = filepath.Join(dir, tt.outDir)
			}
			opts.Log = &log
			if opts.SaveStatePath != "" {
				opts.SaveStatePath = filepath.Join(dir, opts.SaveStatePath)
			}
			err := Run(emulator.NewSession(fakeMachine{}, []byte("rom")), opts)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if want := bytes.ReplaceAll([]byte(tt.wantLog), []byte("<dir>"), []byte(dir)); !bytes.Equal(want, log.Bytes()) {
				t.Errorf("wrong log\nwant:%q\ngot :%q", want, log.String())
			}
			for _, f := range tt.wantFiles {
				if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
					t.Errorf("wrong files\nwant:%v exists\ngot :%v", f, err)
				}
			}
		})
	}
}
