// Package headless は画面を出さずにエミュレータを全速で回し、画面を PNG に、状態をファイルに書く
// （docs/development/architecture.md）。`game-emulator headless` が使う。
package headless

import (
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// Options は Run の動かし方。
type Options struct {
	Frames int // Step を呼ぶ回数。0 なら動かさずに状態だけを保存する（nes-go の状態のファイルを新しい形式に移すときなど）

	ShotFrames map[int]bool // PNG を保存するフレーム番号（Step を呼んだ回数。1 から数える）
	ShotEvery  int          // このフレーム数ごとに PNG を保存する（0 なら保存しない）
	OutDir     string       // PNG の保存先ディレクトリ

	SaveStatePath  string // 空でなければ、SaveStateFrame のフレームのあとに状態を保存する
	SaveStateFrame int    // 0 なら最後のフレーム

	Watch []uint32 // PNG を保存するときと最後に値を表示する CPU のアドレス

	Log io.Writer // 保存したファイルと Watch の値を 1 行ずつ書く
}

// Run は s を opts.Frames 回 Step し、指定のフレームで PNG と状態を保存する。入力は入力スクリプトだけを使う（手の入力は無い）。
func Run(s *emulator.Session, opts Options) error {
	if opts.Frames < 0 || (opts.Frames == 0 && opts.SaveStatePath == "") {
		return fmt.Errorf("failed to run headless, frames must be 1 or more, or 0 with save state path; frames: %v", opts.Frames)
	}
	saveFrame := opts.SaveStateFrame
	if saveFrame == 0 {
		saveFrame = opts.Frames
	}

	if opts.Frames == 0 {
		if err := saveState(s, opts.SaveStatePath); err != nil {
			return err
		}
		return logf(opts.Log, "frame 0: state saved: %v\n", opts.SaveStatePath)
	}

	for range opts.Frames {
		out := s.Step(0)
		frame := s.Frames()
		if opts.ShotFrames[frame] || (opts.ShotEvery > 0 && frame%opts.ShotEvery == 0) {
			path := filepath.Join(opts.OutDir, fmt.Sprintf("frame%06d.png", frame))
			if err := writePNG(path, out.Frame); err != nil {
				return err
			}
			if err := logf(opts.Log, "frame %v: %v%v\n", frame, path, watchValues(s, opts.Watch)); err != nil {
				return err
			}
		}
		if opts.SaveStatePath != "" && frame == saveFrame {
			if err := saveState(s, opts.SaveStatePath); err != nil {
				return err
			}
			if err := logf(opts.Log, "frame %v: state saved: %v\n", frame, opts.SaveStatePath); err != nil {
				return err
			}
		}
	}
	return logf(opts.Log, "frame %v: done%v\n", s.Frames(), watchValues(s, opts.Watch))
}

// watchValues は Watch のアドレスの値を「 0770=01 075F=00」の形にする。ハードがメモリを読めなければ空。
func watchValues(s *emulator.Session, addrs []uint32) string {
	mem, ok := s.Machine().(machine.MemoryReader)
	if !ok || len(addrs) == 0 {
		return ""
	}
	var b strings.Builder
	for _, a := range addrs {
		fmt.Fprintf(&b, " %04X=%02X", a, mem.ReadMemory(a))
	}
	return b.String()
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("failed to create PNG; path: %v: %w", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return fmt.Errorf("failed to encode PNG; path: %v: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("failed to close PNG; path: %v: %w", path, err)
	}
	return nil
}

func saveState(s *emulator.Session, path string) error {
	data, err := s.SaveState()
	if err != nil {
		return fmt.Errorf("failed to save state; path: %v: %w", path, err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("failed to write state; path: %v: %w", path, err)
	}
	return nil
}

func logf(w io.Writer, format string, args ...any) error {
	if w == nil {
		return nil
	}
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		return fmt.Errorf("failed to write log: %w", err)
	}
	return nil
}
