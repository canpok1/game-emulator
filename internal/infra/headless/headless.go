// Package headless は画面を出さずにエミュレータを全速で回し、画面を PNG に、画面と音を MP4 に、状態をファイルに書く
// （docs/development/architecture.md）。`game-emulator headless` が使う。
package headless

import (
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// VideoSampleRate は動画に入れる音のサンプルレート（Hz）。-video-file のときにハードを作る machine.Options.SampleRate に渡す。
const VideoSampleRate = 48000

// Options は Run の動かし方。
type Options struct {
	Frames int // Step を呼ぶ回数。0 なら動かさずに状態だけを保存する
	// StopWhenScriptEnds が true なら、Frames 回より前でも自動操作スクリプトの再生が終わったフレームで止める。
	// 長さの分からない（Lua の）スクリプトを最後まで動かすため
	StopWhenScriptEnds bool

	ShotFrames map[int]bool // PNG を保存するフレーム番号（Step を呼んだ回数。1 から数える）
	ShotEvery  int          // このフレーム数ごとに PNG を保存する（0 なら保存しない）
	OutDir     string       // PNG の保存先ディレクトリ

	SaveStatePath  string // 空でなければ、SaveStateFrame のフレームのあとに状態を保存する
	SaveStateFrame int    // 0 なら最後のフレーム

	Watch []uint32 // PNG を保存するときと最後に値を表示する CPU のアドレス

	// TracePath が空でなければ、TraceStartFrame〜TraceStopFrame のフレームの実行ログ（書くものは Trace）を書く。
	// フレームは Step を呼んだ回数（1 から数える）。TraceStopFrame が 0 なら最後のフレームまで
	TracePath       string
	Trace           machine.TraceOptions
	TraceStartFrame int
	TraceStopFrame  int

	// VideoPath が空でなければ、動かしたフレームすべての画面と音を Video で MP4 に保存する。
	// 音を入れるには、ハードを machine.Options.SampleRate に VideoSampleRate を渡して作っておく
	VideoPath  string
	VideoScale int                   // 動画の画面を何倍に拡大するか（1 以上）
	Video      emulator.VideoEncoder // 動画を書くもの（internal/infra/ffmpeg）。VideoPath を指定するときに要る

	Log io.Writer // 保存したファイルと Watch の値を 1 行ずつ書く
}

// errOptions は Options の組み合わせが正しくないときのエラー。
var errOptions = errors.New("invalid headless options")

// Validate は、指定が動かす前から誤りと分かる（保存されない・PNG が書けないなど）ときにエラーを返す。
func (o Options) Validate() error {
	switch {
	case o.Frames < 0 || (o.Frames == 0 && o.SaveStatePath == ""):
		return fmt.Errorf("failed to validate options, frames must be 1 or more, or 0 with save state path; frames: %v: %w", o.Frames, errOptions)
	case o.SaveStateFrame < 0 || o.SaveStateFrame > o.Frames:
		return fmt.Errorf("failed to validate options, save frame is out of frames; save frame: %v, frames: %v: %w", o.SaveStateFrame, o.Frames, errOptions)
	case o.SaveStateFrame != 0 && o.SaveStatePath == "":
		return fmt.Errorf("failed to validate options, save frame needs save state path; save frame: %v: %w", o.SaveStateFrame, errOptions)
	case o.TracePath != "" && o.Frames == 0:
		return fmt.Errorf("failed to validate options, trace needs frames to run; trace path: %v: %w", o.TracePath, errOptions)
	case o.TracePath != "" && !o.Trace.Instructions && len(o.Trace.MemoryAccess) == 0:
		return fmt.Errorf("failed to validate options, trace needs instructions or memory access; trace path: %v: %w", o.TracePath, errOptions)
	case o.TracePath == "" && (o.TraceStartFrame != 0 || o.TraceStopFrame != 0 || o.Trace.Instructions || len(o.Trace.MemoryAccess) > 0):
		return fmt.Errorf("failed to validate options, trace options need trace path; start: %v, stop: %v, instructions: %v, memory access: %v: %w",
			o.TraceStartFrame, o.TraceStopFrame, o.Trace.Instructions, o.Trace.MemoryAccess, errOptions)
	case o.TraceStartFrame < 0 || o.TraceStopFrame < 0 || (o.TraceStopFrame != 0 && o.TraceStopFrame < o.TraceStartFrame) || o.TraceStartFrame > o.Frames || o.TraceStopFrame > o.Frames:
		return fmt.Errorf("failed to validate options, trace frames are out of frames; start: %v, stop: %v, frames: %v: %w", o.TraceStartFrame, o.TraceStopFrame, o.Frames, errOptions)
	case o.VideoPath != "" && o.Frames == 0:
		return fmt.Errorf("failed to validate options, video needs frames to run; video path: %v: %w", o.VideoPath, errOptions)
	case o.VideoPath != "" && o.Video == nil:
		return fmt.Errorf("failed to validate options, video needs encoder; video path: %v: %w", o.VideoPath, errOptions)
	case o.VideoPath != "" && o.VideoScale < 1:
		return fmt.Errorf("failed to validate options, video scale must be 1 or more; video scale: %v: %w", o.VideoScale, errOptions)
	case o.ShotEvery < 0:
		return fmt.Errorf("failed to validate options, shot every is negative; shot every: %v: %w", o.ShotEvery, errOptions)
	}
	for f := range o.ShotFrames {
		if f < 1 || f > o.Frames {
			return fmt.Errorf("failed to validate options, shot frame is out of frames; shot frame: %v, frames: %v: %w", f, o.Frames, errOptions)
		}
	}
	if len(o.ShotFrames) > 0 || o.ShotEvery > 0 {
		if info, err := os.Stat(o.OutDir); err != nil || !info.IsDir() {
			return fmt.Errorf("failed to validate options, out dir is not a directory; out dir: %v: %w", o.OutDir, errOptions)
		}
	}
	return nil
}

// errScriptFailed は、自動操作スクリプトが誤りで止まったときのエラー。
var errScriptFailed = errors.New("autoplay script failed")

// errFramesNotReached は、StopWhenScriptEnds で止めたフレームが、保存や実行ログを頼んだフレームより前だったときのエラー。
var errFramesNotReached = errors.New("autoplay script ended before requested frames")

// Run は s を opts.Frames 回 Step し、指定のフレームで PNG と状態を保存する。入力は自動操作スクリプトだけを使う（手の入力は無い）。
// 自動操作スクリプトが終わったら、その理由を Log に書く。スクリプトの誤りで止まったときは、最後の保存などを済ませてからエラーを返す。
func Run(s *emulator.Session, opts Options) error {
	if err := opts.Validate(); err != nil {
		return err
	}

	if opts.Frames == 0 {
		if err := saveState(s, opts.SaveStatePath); err != nil {
			return err
		}
		return logf(opts.Log, "frame 0: state saved: %v%v\n", opts.SaveStatePath, watchValues(s, opts.Watch))
	}

	trace, err := openTrace(s, opts)
	if err != nil {
		return err
	}
	// エラーで抜けるときも閉じる（正常に終わるときは下で閉じてエラーを返す。2 回目の close は何もしない）
	defer func() { _ = trace.close() }()

	// ffmpeg が無いことを動かす前に知らせるため、ここで作る
	var video emulator.VideoSink
	if opts.VideoPath != "" {
		video, err = opts.Video.Start(opts.VideoPath, emulator.VideoOptions{Scale: opts.VideoScale, FPS: s.Machine().Info().FPS, SampleRate: VideoSampleRate})
		if err != nil {
			return fmt.Errorf("failed to start video: %w", err)
		}
		// 途中で失敗したときは、書きかけの動画で VideoPath を上書きせずに片付ける（正常に終わったときは下で Close 済みなので何もしない）
		defer video.Abort()
	}

	// 自動操作スクリプトの終わった理由は、終わったフレームで 1 度だけ書く（動かす前に終わっていたものは最初のフレームで書く）
	var reported *emulator.ScriptEnd
	for range opts.Frames {
		trace.beginFrame(s.Frames() + 1)
		out := s.Step(0)
		frame := s.Frames()
		if video != nil {
			if err := video.WriteFrame(out.Frame, nil, out.Audio); err != nil {
				return fmt.Errorf("failed to write video; frame: %v: %w", frame, err)
			}
		}
		if opts.ShotFrames[frame] || (opts.ShotEvery > 0 && frame%opts.ShotEvery == 0) {
			path := filepath.Join(opts.OutDir, fmt.Sprintf("frame%06d.png", frame))
			if err := writePNG(path, out.Frame); err != nil {
				return err
			}
			if err := logf(opts.Log, "frame %v: %v%v\n", frame, path, watchValues(s, opts.Watch)); err != nil {
				return err
			}
		}
		if opts.SaveStatePath != "" && opts.SaveStateFrame != 0 && frame == opts.SaveStateFrame {
			if err := saveStateAndLog(s, opts); err != nil {
				return err
			}
		}
		if end := s.ScriptEnd(); end != nil && end != reported {
			reported = end
			if err := logf(opts.Log, "frame %v: autoplay %v\n", frame, end); err != nil {
				return err
			}
		}
		if opts.StopWhenScriptEnds && !s.Playing() {
			break
		}
	}
	if opts.SaveStatePath != "" && opts.SaveStateFrame == 0 {
		if err := saveStateAndLog(s, opts); err != nil {
			return err
		}
	}
	if err := trace.close(); err != nil {
		return err
	}
	if video != nil {
		if err := video.Close(); err != nil {
			return fmt.Errorf("failed to save video; path: %v: %w", opts.VideoPath, err)
		}
		if err := logf(opts.Log, "frame %v: video saved: %v\n", s.Frames(), opts.VideoPath); err != nil {
			return err
		}
	}
	if err := logf(opts.Log, "frame %v: done%v\n", s.Frames(), watchValues(s, opts.Watch)); err != nil {
		return err
	}
	if end := s.ScriptEnd(); end != nil && end.Kind == emulator.ScriptFailed {
		return fmt.Errorf("failed to play autoplay script; frame: %v: %w: %w", s.Frames(), errScriptFailed, end.Err)
	}
	return checkReached(s.Frames(), opts)
}

// checkReached は、頼まれた保存・PNG・実行ログのフレームまで動いたかを確かめる。StopWhenScriptEnds で先に止まると、
// 黙って保存されないことになるのでエラーにする。
func checkReached(last int, opts Options) error {
	var missed []int
	if opts.SaveStateFrame > last {
		missed = append(missed, opts.SaveStateFrame)
	}
	for f := range opts.ShotFrames {
		if f > last {
			missed = append(missed, f)
		}
	}
	if opts.TracePath != "" && opts.TraceStartFrame > last {
		missed = append(missed, opts.TraceStartFrame)
	}
	if len(missed) == 0 {
		return nil
	}
	slices.Sort(missed)
	return fmt.Errorf("failed to run headless, autoplay script ended at frame %v; requested frames: %v: %w", last, missed, errFramesNotReached)
}

func saveStateAndLog(s *emulator.Session, opts Options) error {
	if err := saveState(s, opts.SaveStatePath); err != nil {
		return err
	}
	return logf(opts.Log, "frame %v: state saved: %v\n", s.Frames(), opts.SaveStatePath)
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
