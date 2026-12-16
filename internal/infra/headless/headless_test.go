package headless

import (
	"bytes"
	"errors"
	"image"
	"io"
	"io/fs"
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

// traceInstructions は命令だけを書く実行ログの指定。
var traceInstructions = machine.TraceOptions{Instructions: true}

func TestRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		opts      Options
		wantLog   string // <dir> は保存先
		wantFiles []string
		outDir    string // 空でなければ一時ディレクトリの下のこの名前（作らない）を PNG の保存先にする
		tracer    bool   // 実行ログを書けるハードで動かす
		program   *fakeProgram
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
		{
			name:      "when program ends with stop when script ends, stop at that frame, log the reason once and save state",
			opts:      Options{Frames: 100, StopWhenScriptEnds: true, SaveStatePath: "s.state"},
			program:   &fakeProgram{frames: 3, end: emulator.ScriptEnd{Kind: emulator.ScriptStopped, Reason: "倒れた", Where: "play.lua:4"}},
			wantLog:   "frame 3: autoplay stopped: 倒れた (play.lua:4)\nframe 3: state saved: <dir>/s.state\nframe 3: done\n",
			wantFiles: []string{"s.state"},
		},
		{
			name:    "when program ends without stop when script ends, run all frames",
			opts:    Options{Frames: 5},
			program: &fakeProgram{frames: 2, end: emulator.ScriptEnd{Kind: emulator.ScriptFinished}},
			wantLog: "frame 2: autoplay finished\nframe 5: done\n",
		},
		{
			name:      "when program fails, save state and fail after done",
			opts:      Options{Frames: 100, StopWhenScriptEnds: true, SaveStatePath: "s.state"},
			program:   &fakeProgram{frames: 1, end: emulator.ScriptEnd{Kind: emulator.ScriptFailed, Err: errors.New("bad")}},
			wantLog:   "frame 1: autoplay failed: bad\nframe 1: state saved: <dir>/s.state\nframe 1: done\n",
			wantFiles: []string{"s.state"},
			wantErr:   errScriptFailed,
		},
		{
			name:    "when program ends before the save frame, fail",
			opts:    Options{Frames: 100, StopWhenScriptEnds: true, SaveStatePath: "s.state", SaveStateFrame: 50, ShotFrames: map[int]bool{60: true}},
			program: &fakeProgram{frames: 3, end: emulator.ScriptEnd{Kind: emulator.ScriptFinished}},
			wantLog: "frame 3: autoplay finished\nframe 3: done\n",
			wantErr: errFramesNotReached,
		},
		{
			name:    "when program ends before the trace start frame, fail",
			opts:    Options{Frames: 100, StopWhenScriptEnds: true, TracePath: "t.log", Trace: traceInstructions, TraceStartFrame: 10},
			tracer:  true,
			program: &fakeProgram{frames: 3, end: emulator.ScriptEnd{Kind: emulator.ScriptFinished}},
			wantLog: "frame 3: autoplay finished\nframe 3: done\n",
			wantErr: errFramesNotReached,
		},
		{name: "when frames is 0 without save state path, fail", opts: Options{Frames: 0}, wantErr: errOptions},
		{name: "when frames is negative, fail", opts: Options{Frames: -1, SaveStatePath: "s.state"}, wantErr: errOptions},
		{name: "when save frame is after last frame, fail", opts: Options{Frames: 2, SaveStatePath: "s.state", SaveStateFrame: 3}, wantErr: errOptions},
		{name: "when save frame is given without path, fail", opts: Options{Frames: 2, SaveStateFrame: 1}, wantErr: errOptions},
		{name: "when shot frame is after last frame, fail", opts: Options{Frames: 2, ShotFrames: map[int]bool{3: true}}, wantErr: errOptions},
		{name: "when shot every is negative, fail", opts: Options{Frames: 2, ShotEvery: -1}, wantErr: errOptions},
		{name: "when trace frames are given without trace path, fail", opts: Options{Frames: 2, TraceStartFrame: 1}, wantErr: errOptions},
		{name: "when trace stop frame is before start frame, fail", opts: Options{Frames: 4, TracePath: "t.log", Trace: traceInstructions, TraceStartFrame: 3, TraceStopFrame: 2}, wantErr: errOptions},
		{name: "when trace start frame is after last frame, fail", opts: Options{Frames: 2, TracePath: "t.log", Trace: traceInstructions, TraceStartFrame: 3}, wantErr: errOptions},
		{name: "when trace path is given with frames 0, fail", opts: Options{Frames: 0, SaveStatePath: "s.state", TracePath: "t.log", Trace: traceInstructions}, wantErr: errOptions},
		{name: "when trace stop frame is after last frame, fail", opts: Options{Frames: 2, TracePath: "t.log", Trace: traceInstructions, TraceStopFrame: 3}, wantErr: errOptions},
		{name: "when trace path is given without things to trace, fail", opts: Options{Frames: 2, TracePath: "t.log"}, wantErr: errOptions},
		{name: "when trace options are given without trace path, fail", opts: Options{Frames: 2, Trace: traceInstructions}, wantErr: errOptions},
		{name: "when trace file cannot be created, fail", opts: Options{Frames: 2, TracePath: "missing/t.log", Trace: traceInstructions}, tracer: true, wantErr: fs.ErrNotExist},
		{name: "when machine cannot trace, fail", opts: Options{Frames: 2, TracePath: "t.log", Trace: traceInstructions}, wantErr: errTraceUnsupported},
		{name: "when video path is given with frames 0, fail", opts: Options{Frames: 0, SaveStatePath: "s.state", VideoPath: "v.mp4", VideoScale: 1}, wantErr: errOptions},
		{name: "when video scale is 0, fail", opts: Options{Frames: 2, VideoPath: "v.mp4", Video: &fakeEncoder{}}, wantErr: errOptions},
		{name: "when video path is given without encoder, fail", opts: Options{Frames: 2, VideoPath: "v.mp4", VideoScale: 1}, wantErr: errOptions},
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
			if opts.TracePath != "" {
				opts.TracePath = filepath.Join(dir, opts.TracePath)
			}
			var m machine.Machine = fakeMachine{}
			if tt.tracer {
				m = &fakeTracer{}
			}
			session := emulator.NewSession(m, []byte("rom"))
			if tt.program != nil {
				// 電源投入の直後は 1 Step 遅れるので、先に 1 回進めてからフレームを数え直す（ステートを読み込んだのと同じ）
				session.Step(0)
				state, err := session.SaveState()
				if err != nil {
					t.Fatal(err)
				}
				if err := session.LoadState(state); err != nil {
					t.Fatal(err)
				}
				session.PlayProgram(tt.program)
			}
			err := Run(session, opts)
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

// fakeProgram は frames フレームのあいだ何も押さず、そのあと end で終わるプログラムの自動操作スクリプト。
type fakeProgram struct {
	frames int
	end    emulator.ScriptEnd
}

func (p *fakeProgram) Next(image.Image) (machine.Buttons, *emulator.ScriptEnd) {
	if p.frames == 0 {
		end := p.end
		return 0, &end
	}
	p.frames--
	return 0, nil
}

func (p *fakeProgram) Close() {}

// fakeTracer は実行ログを書けるハード。実行ログを取っているあいだは、フレームごとに「run」と書く。
type fakeTracer struct {
	fakeMachine
	w io.Writer
}

func (m *fakeTracer) RunFrame(in machine.Input) machine.Output {
	if m.w != nil {
		_, _ = io.WriteString(m.w, "run\n")
	}
	return m.fakeMachine.RunFrame(in)
}

func (m *fakeTracer) SetTrace(w io.Writer, _ machine.TraceOptions) { m.w = w }

func TestRunTrace(t *testing.T) {
	t.Parallel()

	// 実行ログは決めたフレームのあいだだけ書き、フレームの頭に区切りの行を入れる
	tests := []struct {
		name        string
		start, stop int
		want        string
	}{
		{name: "when no frames are given, trace all frames", want: "--- frame 1 ---\nrun\n--- frame 2 ---\nrun\n--- frame 3 ---\nrun\n"},
		{name: "when start and stop are given, trace only those frames", start: 2, stop: 2, want: "--- frame 2 ---\nrun\n"},
		{name: "when only start is given, trace to last frame", start: 3, want: "--- frame 3 ---\nrun\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "t.log")
			m := &fakeTracer{}
			opts := Options{Frames: 3, TracePath: path, Trace: machine.TraceOptions{Instructions: true}, TraceStartFrame: tt.start, TraceStopFrame: tt.stop, Log: io.Discard}
			if err := Run(emulator.NewSession(m, []byte("rom")), opts); err != nil {
				t.Fatalf("failed to run: %v", err)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("failed to read trace: %v", err)
			}
			if string(got) != tt.want {
				t.Errorf("wrong trace\nwant:%q\ngot :%q", tt.want, got)
			}
			if m.w != nil {
				t.Errorf("wrong tracer after run\nwant:stopped\ngot :still tracing")
			}
		})
	}
}
