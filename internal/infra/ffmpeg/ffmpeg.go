// Package ffmpeg は ffmpeg を外部のコマンドとして動かし、画面と音を MP4（H.264・AAC）に書く（docs/development/architecture.md）。
// emulator.VideoEncoder の実装。ウィンドウ版の録画と、画面なし（headless）の -video-file が使う。
package ffmpeg

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// videoFileMode は保存する動画のファイルの権限。
const videoFileMode = 0o644

// Encoder は ffmpeg で動画を書く（emulator.VideoEncoder の実装）。
type Encoder struct {
	// Path は使う ffmpeg のコマンド。空なら findFFmpeg で探す（ふつうは空。テストで差し替えるのに使う）。
	Path string
}

// Start は path に書く動画を始める。動かす前に ffmpeg が無いと分かるよう、ここで探す（フレームが来るまで ffmpeg は起動しない）。
func (e Encoder) Start(path string, opts emulator.VideoOptions) (emulator.VideoSink, error) {
	if opts.Scale < 1 {
		return nil, fmt.Errorf("failed to start video, scale must be 1 or more; scale: %v", opts.Scale)
	}
	return newVideoWriter(e.Path, path, opts.Scale, opts.FPS, opts.SampleRate)
}

// videoWriter は画面と音を ffmpeg で MP4（H.264・AAC）に書く。
// 画面はフレームごとに ffmpeg の標準入力へ流して映像だけの一時ファイルにし、音は生のサンプル（32 ビット浮動小数・ステレオ）を一時ファイルに溜めて、
// Close で両方を 1 つの MP4 にまとめる。画面の大きさは最初のフレームで決める。
type videoWriter struct {
	path       string
	ffmpeg     string
	scale      int
	fps        float64
	sampleRate int

	tmpDir     string
	audioFile  *os.File
	audio      *bufio.Writer
	samples    int
	cmd        *exec.Cmd
	stdin      io.WriteCloser
	stderr     lockedBuffer
	waited     bool
	waitErr    error
	frameBytes []byte // ffmpeg へ流す 1 フレーム。帯を足すときは yuv.pix
	bounds     [2]int // 最初のフレームの幅と高さ

	// 画面の下に帯を足すときだけ使う。大きな画像を RGBA のまま流すと、流すのと ffmpeg の色の変換に時間がかかるので、
	// 拡大と帯の合成をここでして、yuv420p（RGBA の 3/8 の大きさ）で流す。帯は変わったときだけ変換する
	yuv         *yuvImage
	panel       *image.RGBA // yuv に描いてある帯
	panelBounds [2]int      // 最初のフレームの帯の幅と高さ。帯が無ければ 0

	frames   int
	finished bool
}

// lockedBuffer は ffmpeg の標準エラーを溜める。exec が別の goroutine で書き込むので、読み書きを排他する。
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p) //nolint:wrapcheck // bytes.Buffer の Write はエラーを返さない
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// macFFmpegDirs は macOS で、PATH に ffmpeg が無いときに探すフォルダ（Homebrew の Apple シリコン用と Intel 用、MacPorts）。
// Finder から開いたアプリはシェルの PATH を引き継がず、これらのフォルダが PATH に入らないため。
var macFFmpegDirs = []string{"/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin"}

// findFFmpeg は ffmpeg を PATH から探し、無ければ、macOS では macFFmpegDirs からも探す。
func findFFmpeg() (string, error) {
	return lookPath("ffmpeg", ffmpegDirs(runtime.GOOS))
}

// ffmpegDirs は goos で、PATH に ffmpeg が無いときに探すフォルダを返す。macOS のほかは無い。
func ffmpegDirs(goos string) []string {
	if goos == "darwin" {
		return macFFmpegDirs
	}
	return nil
}

// lookPath はコマンド name を PATH から探し、無ければ dirs から順に探す。どこにも無ければ、PATH から探したときのエラーを返す。
func lookPath(name string, dirs []string) (string, error) {
	found, err := exec.LookPath(name)
	if err == nil {
		return found, nil
	}
	for _, dir := range dirs {
		if found, dirErr := exec.LookPath(filepath.Join(dir, name)); dirErr == nil {
			return found, nil
		}
	}
	return "", fmt.Errorf("failed to find command; name: %v, extra dirs: %v: %w", name, dirs, err)
}

// newVideoWriter は path に書く videoWriter を作る。ffmpeg が空なら findFFmpeg で探す。
func newVideoWriter(ffmpeg, path string, scale int, fps float64, sampleRate int) (*videoWriter, error) {
	find := findFFmpeg
	if ffmpeg != "" {
		find = func() (string, error) { return lookPath(ffmpeg, nil) }
	}
	found, err := find()
	if err != nil {
		return nil, fmt.Errorf("failed to start video, install ffmpeg (macOS: brew install ffmpeg, Ubuntu: sudo apt install ffmpeg): %w: %w", emulator.ErrVideoEncoderNotFound, err)
	}
	// 書き終えたあとで保存できないと分かって、それまでの録画を失わないように、保存先のフォルダに書けるかを先に確かめる
	if err := checkWritable(filepath.Dir(path)); err != nil {
		return nil, err
	}
	tmpDir, err := os.MkdirTemp("", "game-emulator-video-")
	if err != nil {
		return nil, fmt.Errorf("failed to create temp dir for video: %w", err)
	}
	v := &videoWriter{path: path, ffmpeg: found, scale: scale, fps: fps, sampleRate: sampleRate, tmpDir: tmpDir}
	v.audioFile, err = os.Create(v.audioPath())
	if err != nil {
		_ = os.RemoveAll(tmpDir)
		return nil, fmt.Errorf("failed to create temp audio for video: %w", err)
	}
	v.audio = bufio.NewWriter(v.audioFile)
	return v, nil
}

// checkWritable は dir にファイルを作れるかを、一時ファイルを作って消して確かめる。
func checkWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".game-emulator-video-check-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to start video, folder cannot be written; dir: %v: %w", dir, err)
	}
	name := f.Name()
	if err := errors.Join(f.Close(), os.Remove(name)); err != nil {
		return fmt.Errorf("failed to remove temp file for video; path: %v: %w", name, err)
	}
	return nil
}

func (v *videoWriter) videoPath() string { return filepath.Join(v.tmpDir, "video.mp4") }
func (v *videoWriter) audioPath() string { return filepath.Join(v.tmpDir, "audio.f32") }

// start は最初のフレーム（w×h の画面と、panelW×panelH の帯。帯が無ければ 0）の大きさで映像の ffmpeg を起動する。
func (v *videoWriter) start(w, h, panelW, panelH int) error {
	var args []string
	if panelW > 0 {
		vw, vh := w*v.scale, h*v.scale+panelH
		if panelW != vw || vw%2 != 0 || vh%2 != 0 {
			return fmt.Errorf("failed to start video, panel must be as wide as scaled frame and video size must be even; panel width: %v, video: %vx%v", panelW, vw, vh)
		}
		v.yuv = newYUVImage(vw, vh)
		v.frameBytes = v.yuv.pix
		args = v.encodeYUVArgs(vw, vh)
	} else {
		v.frameBytes = make([]byte, w*h*4)
		args = v.encodeArgs(w, h)
	}
	v.bounds, v.panelBounds = [2]int{w, h}, [2]int{panelW, panelH}
	cmd := exec.Command(v.ffmpeg, args...) //nolint:gosec // ffmpeg は利用者の環境のもの。引数はこのパッケージで組み立てる
	cmd.Stderr = &v.stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("failed to open stdin of ffmpeg: %w", err)
	}
	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return fmt.Errorf("failed to start ffmpeg; command: %v: %w", v.ffmpeg, err)
	}
	// 起動できてから覚える（wait と Abort は、v.cmd があれば標準入力もあるものとして扱う）
	v.cmd, v.stdin = cmd, stdin
	return nil
}

// encodeArgs は標準入力の RGBA の生データを H.264 の映像だけの MP4 にする ffmpeg の引数。拡大は最近傍で、ドットをぼかさない。
func (v *videoWriter) encodeArgs(w, h int) []string {
	return v.rawVideoArgs("rgba", w, h, "-vf", fmt.Sprintf("scale=%d:%d:flags=neighbor", w*v.scale, h*v.scale))
}

// encodeYUVArgs は encodeArgs と同じ動画を、拡大も色の変換も済んだ w×h の yuv420p の生データから作る ffmpeg の引数。
func (v *videoWriter) encodeYUVArgs(w, h int) []string {
	return v.rawVideoArgs("yuv420p", w, h)
}

// rawVideoArgs は標準入力の、画素の形式が pixFmt で w×h の生データを、filter（無ければ空）を通して H.264 の映像だけの MP4 にする ffmpeg の引数。
func (v *videoWriter) rawVideoArgs(pixFmt string, w, h int, filter ...string) []string {
	args := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-f", "rawvideo", "-pix_fmt", pixFmt,
		"-s", fmt.Sprintf("%dx%d", w, h),
		"-framerate", strconv.FormatFloat(v.fps, 'f', -1, 64),
		"-i", "-",
	}
	args = append(args, filter...)
	return append(args, "-c:v", "libx264", "-preset", "veryfast", "-crf", "18", "-pix_fmt", "yuv420p", v.videoPath())
}

// muxArgs は映像と音を 1 つの MP4 にして out に書く ffmpeg の引数。音が無ければ映像だけにする。
// 形式は拡張子に頼らず MP4 に決める。
func (v *videoWriter) muxArgs(out string) []string {
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-i", v.videoPath()}
	if v.samples > 0 {
		args = append(args, "-f", "f32le", "-ar", strconv.Itoa(v.sampleRate), "-ac", "2", "-i", v.audioPath(), "-c:a", "aac", "-b:a", "192k")
	}
	return append(args, "-c:v", "copy", "-movflags", "+faststart", "-f", "mp4", out)
}

// WriteFrame は 1 フレームの画面（panel があれば、その下に足したもの）を ffmpeg へ流し、音を一時ファイルに足す。
func (v *videoWriter) WriteFrame(frame, panel *image.RGBA, audio []machine.StereoSample) error {
	if v.finished || v.waited {
		return errors.New("failed to write video frame, video is already finished")
	}
	if frame == nil {
		return errors.New("failed to write video frame, frame is nil")
	}
	w, h := frame.Rect.Dx(), frame.Rect.Dy()
	var pw, ph int
	if panel != nil {
		pw, ph = panel.Rect.Dx(), panel.Rect.Dy()
	}
	if v.frameBytes == nil {
		if err := v.start(w, h, pw, ph); err != nil {
			return err
		}
	}
	if w != v.bounds[0] || h != v.bounds[1] {
		return fmt.Errorf("failed to write video frame, frame size changed; first: %vx%v, now: %vx%v", v.bounds[0], v.bounds[1], w, h)
	}
	if now := [2]int{pw, ph}; now != v.panelBounds {
		return fmt.Errorf("failed to write video frame, panel size changed; first: %vx%v, now: %vx%v", v.panelBounds[0], v.panelBounds[1], pw, ph)
	}
	v.fillFrameBytes(frame, panel)
	if _, err := v.stdin.Write(v.frameBytes); err != nil {
		// ffmpeg が先に終わっている。終わるのを待ってから、ffmpeg が出したメッセージを添える
		werr := v.wait()
		return fmt.Errorf("failed to write video frame to ffmpeg; frame: %v, ffmpeg: %v: %w", v.frames+1, v.stderr.String(), errors.Join(err, werr))
	}
	v.frames++

	var buf [8]byte
	for _, s := range audio {
		binary.LittleEndian.PutUint32(buf[0:4], math.Float32bits(s.L))
		binary.LittleEndian.PutUint32(buf[4:8], math.Float32bits(s.R))
		if _, err := v.audio.Write(buf[:]); err != nil {
			return fmt.Errorf("failed to write audio for video: %w", err)
		}
	}
	v.samples += len(audio)
	return nil
}

// fillFrameBytes は frame と panel を、ffmpeg へ流す形で frameBytes に入れる。
func (v *videoWriter) fillFrameBytes(frame, panel *image.RGBA) {
	if panel == nil {
		w := frame.Rect.Dx() * 4
		for y := range frame.Rect.Dy() {
			copy(v.frameBytes[y*w:][:w], frame.Pix[y*frame.Stride:])
		}
		return
	}
	v.yuv.draw(frame, 0, v.scale)
	// 渡された帯は書き換えられない約束（emulator.VideoSink）なので、同じ画像なら、描いてあるものがそのまま使える
	if panel != v.panel {
		v.yuv.draw(panel, frame.Rect.Dy()*v.scale, 1)
		v.panel = panel
	}
}

// wait は映像の ffmpeg の標準入力を閉じ、終わるのを待つ。2 回目からは 1 回目の結果を返す。
func (v *videoWriter) wait() error {
	if v.waited {
		return v.waitErr
	}
	v.waited = true
	cerr := v.stdin.Close()
	if errors.Is(cerr, os.ErrClosed) {
		cerr = nil
	}
	v.waitErr = errors.Join(cerr, v.cmd.Wait())
	return v.waitErr
}

// Close は映像の ffmpeg を終わらせ、音とまとめて path に書く。一時ファイルは消す。2 回目からは何もしない。
func (v *videoWriter) Close() (err error) {
	if v.finished {
		return nil
	}
	v.finished = true
	defer func() { err = errors.Join(err, v.cleanup()) }()

	if v.cmd == nil {
		return errors.New("failed to save video, no frames were written")
	}
	if err := v.wait(); err != nil {
		return fmt.Errorf("failed to encode video; ffmpeg: %v: %w", v.stderr.String(), err)
	}
	if err := v.audio.Flush(); err != nil {
		return fmt.Errorf("failed to write audio for video: %w", err)
	}
	return v.mux()
}

// mux は映像と音をまとめる。失敗したときに path にある前のファイルを壊さないよう、path と同じディレクトリの一時ファイルに書いてから置き換える。
// 一時ファイルの名前は「.」で始まるので、ffmpeg が「-」で始まるオプションと読み違えることもない。
func (v *videoWriter) mux() error {
	f, err := os.CreateTemp(filepath.Dir(v.path), "."+filepath.Base(v.path)+"-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp file for video; path: %v: %w", v.path, err)
	}
	tmp := f.Name()
	// CreateTemp は持ち主だけが読める権限で作るので、ふつうのファイルと同じ権限にする
	if err := f.Chmod(videoFileMode); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return fmt.Errorf("failed to set mode of temp file for video; path: %v: %w", tmp, err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("failed to close temp file for video; path: %v: %w", tmp, err)
	}
	var stderr bytes.Buffer
	mux := exec.Command(v.ffmpeg, v.muxArgs(tmp)...) //nolint:gosec // encodeArgs と同じ
	mux.Stderr = &stderr
	if err := mux.Run(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("failed to mux video and audio; ffmpeg: %v: %w", stderr.String(), err)
	}
	if err := os.Rename(tmp, v.path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("failed to save video; path: %v: %w", v.path, err)
	}
	return nil
}

// Abort は path に書かずに終わる。ffmpeg を止めて一時ファイルを消す。途中で失敗したときの片付けに使う。Close の後は何もしない。
func (v *videoWriter) Abort() {
	if v.finished {
		return
	}
	v.finished = true
	if v.cmd != nil && !v.waited && v.cmd.Process != nil {
		_ = v.cmd.Process.Kill()
	}
	if v.cmd != nil {
		_ = v.wait() // 止めたので失敗が返るが、片付けが目的なので見ない
	}
	_ = v.cleanup()
}

func (v *videoWriter) cleanup() error {
	cerr := v.audioFile.Close()
	if errors.Is(cerr, os.ErrClosed) {
		cerr = nil
	}
	if err := errors.Join(cerr, os.RemoveAll(v.tmpDir)); err != nil {
		return fmt.Errorf("failed to remove temp files for video; dir: %v: %w", v.tmpDir, err)
	}
	return nil
}
