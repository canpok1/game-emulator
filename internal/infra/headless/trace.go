package headless

import (
	"bufio"
	"errors"
	"fmt"
	"os"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// errTraceUnsupported は実行ログを書けないハードで -trace-file を指定したときのエラー。
var errTraceUnsupported = errors.New("machine does not support trace")

// traceFile は実行ログのファイル。決めたフレームのあいだだけハードの実行ログを書かせる。
type traceFile struct {
	tracer      machine.Tracer // nil なら実行ログを書かない
	file        *os.File
	w           *bufio.Writer
	opts        machine.TraceOptions
	start, stop int
	closed      bool
}

// openTrace は opts.TracePath が空でなければ、実行ログのファイルを作る。空なら何もしない traceFile を返す。
func openTrace(s *emulator.Session, opts Options) (*traceFile, error) {
	if opts.TracePath == "" {
		return &traceFile{}, nil
	}
	tracer, ok := s.Machine().(machine.Tracer)
	if !ok {
		return nil, fmt.Errorf("failed to open trace; path: %v: %w", opts.TracePath, errTraceUnsupported)
	}
	f, err := os.Create(opts.TracePath)
	if err != nil {
		return nil, fmt.Errorf("failed to create trace; path: %v: %w", opts.TracePath, err)
	}
	start := max(opts.TraceStartFrame, 1)
	stop := opts.TraceStopFrame
	if stop == 0 {
		stop = opts.Frames
	}
	return &traceFile{tracer: tracer, file: f, w: bufio.NewWriter(f), opts: opts.Trace, start: start, stop: stop}, nil
}

// beginFrame は frame 番目のフレームを動かす前に呼ぶ。範囲の初めで書き始め、範囲を過ぎたら止める。
func (t *traceFile) beginFrame(frame int) error {
	if t.tracer == nil {
		return nil
	}
	switch frame {
	case t.start:
		t.tracer.SetTrace(t.w, t.opts)
	case t.stop + 1:
		t.tracer.SetTrace(nil, machine.TraceOptions{})
	}
	if frame >= t.start && frame <= t.stop {
		if _, err := fmt.Fprintf(t.w, "--- frame %v ---\n", frame); err != nil {
			return fmt.Errorf("failed to write trace; frame: %v: %w", frame, err)
		}
	}
	return nil
}

// close は実行ログを止めてファイルを閉じる。2 回目からは何もしない。
func (t *traceFile) close() error {
	if t.tracer == nil || t.closed {
		return nil
	}
	t.closed = true
	t.tracer.SetTrace(nil, machine.TraceOptions{})
	if err := t.w.Flush(); err != nil {
		_ = t.file.Close()
		return fmt.Errorf("failed to write trace; path: %v: %w", t.file.Name(), err)
	}
	if err := t.file.Close(); err != nil {
		return fmt.Errorf("failed to close trace; path: %v: %w", t.file.Name(), err)
	}
	return nil
}
