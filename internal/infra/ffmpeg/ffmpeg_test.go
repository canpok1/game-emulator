package ffmpeg

import (
	"bytes"
	"errors"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestEncoder(t *testing.T) {
	t.Parallel()

	ffmpeg, _ := exec.LookPath("ffmpeg")
	falseCmd, _ := exec.LookPath("false")
	frame := func(w int) *image.RGBA { return image.NewRGBA(image.Rect(0, 0, w, 2)) }

	tests := []struct {
		name       string
		ffmpeg     string        // 空なら、その環境で飛ばす
		scale      int           // 0 なら 2
		frames     []*image.RGBA // 書くフレーム
		panels     []*image.RGBA // フレームごとの、画面の下に足す帯。足りない分は足さない
		samples    int           // 1 フレームあたりの音のサンプル数
		wantStream string        // ffprobe で見たストリーム（ffprobe が無ければ見ない）
		wantErr    error         // nil でなければ失敗し、前からあるファイルを変えない
		noDir      bool          // 保存先のフォルダが無い（書けない）
	}{
		{
			name: "when frames have sound, save video with sound", ffmpeg: ffmpeg, frames: []*image.RGBA{frame(2), frame(2), frame(2)}, samples: 800,
			wantStream: "codec_type=video,width=4,height=4,nb_read_frames=3;codec_type=audio,sample_rate=48000,channels=2;",
		},
		{
			name: "when frames have no sound, save video without sound", ffmpeg: ffmpeg, frames: []*image.RGBA{frame(2), frame(2), frame(2)},
			wantStream: "codec_type=video,width=4,height=4,nb_read_frames=3;",
		},
		{
			name: "when frames have panel, save scaled frame with panel under it", ffmpeg: ffmpeg, frames: []*image.RGBA{frame(2), frame(2)},
			panels:     []*image.RGBA{image.NewRGBA(image.Rect(0, 0, 4, 6)), image.NewRGBA(image.Rect(0, 0, 4, 6))},
			wantStream: "codec_type=video,width=4,height=10,nb_read_frames=2;",
		},
		{
			name: "when panel is not as wide as scaled frame, fail", ffmpeg: ffmpeg, frames: []*image.RGBA{frame(2)},
			panels: []*image.RGBA{image.NewRGBA(image.Rect(0, 0, 2, 6))}, wantErr: errAny,
		},
		{
			name: "when video with panel has odd height, fail", ffmpeg: ffmpeg, frames: []*image.RGBA{frame(2)},
			panels: []*image.RGBA{image.NewRGBA(image.Rect(0, 0, 4, 5))}, wantErr: errAny,
		},
		{
			name: "when panel disappears, fail", ffmpeg: ffmpeg, frames: []*image.RGBA{frame(2), frame(2)},
			panels: []*image.RGBA{image.NewRGBA(image.Rect(0, 0, 4, 6))}, wantErr: errAny,
		},
		{name: "when ffmpeg is not found, fail before writing", ffmpeg: filepath.Join(t.TempDir(), "missing-ffmpeg"), wantErr: emulator.ErrVideoEncoderNotFound},
		{name: "when folder cannot be written, fail before writing", ffmpeg: ffmpeg, noDir: true, wantErr: errAny},
		{name: "when scale is 0 or less, fail before writing", ffmpeg: ffmpeg, scale: -1, wantErr: errAny},
		{name: "when ffmpeg fails, fail", ffmpeg: falseCmd, frames: []*image.RGBA{frame(2), frame(2), frame(2)}, wantErr: errAny},
		{name: "when frame size changes, fail", ffmpeg: ffmpeg, frames: []*image.RGBA{frame(2), frame(4)}, wantErr: errAny},
		{name: "when no frames are written, fail", ffmpeg: ffmpeg, wantErr: errAny},
		{name: "when frame is nil, fail", ffmpeg: ffmpeg, frames: []*image.RGBA{nil}, wantErr: errAny},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.ffmpeg == "" {
				t.Skip("ffmpeg or false is not in PATH")
			}

			path := filepath.Join(t.TempDir(), "out.mp4")
			if tt.noDir {
				err := encode(Encoder{Path: tt.ffmpeg}, filepath.Join(t.TempDir(), "missing", "out.mp4"), 2, nil, nil, 0)
				if err == nil {
					t.Fatalf("wrong error\nwant:error\ngot :nil")
				}
				return
			}
			old := []byte("old video")
			if err := os.WriteFile(path, old, 0o644); err != nil {
				t.Fatalf("failed to write old video: %v", err)
			}
			scale := tt.scale
			if scale == 0 {
				scale = 2
			}
			err := encode(Encoder{Path: tt.ffmpeg}, path, scale, tt.frames, tt.panels, tt.samples)
			if tt.wantErr != nil {
				if err == nil || (!errors.Is(tt.wantErr, errAny) && !errors.Is(err, tt.wantErr)) {
					t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
				}
				if got, err := os.ReadFile(path); err != nil || !bytes.Equal(got, old) {
					t.Errorf("wrong video after failure\nwant:%q\ngot :%q (%v)", old, got, err)
				}
				assertNoTempFiles(t, filepath.Dir(path))
				return
			}
			if err != nil {
				t.Fatalf("failed to encode: %v", err)
			}
			assertNoTempFiles(t, filepath.Dir(path))
			info, err := os.Stat(path)
			if err != nil {
				t.Fatalf("failed to stat video: %v", err)
			}
			if got := info.Mode().Perm(); got != videoFileMode {
				t.Errorf("wrong file mode\nwant:%v\ngot :%v", os.FileMode(videoFileMode), got)
			}
			if got := probeStreams(t, path); got != "" && got != tt.wantStream {
				t.Errorf("wrong streams\nwant:%v\ngot :%v", tt.wantStream, got)
			}
		})
	}
}

// encode は e で path に、frames を、同じ番目の panels があればその帯を足して書き、保存する。途中で失敗したら Abort して、そのエラーを返す。
func encode(e Encoder, path string, scale int, frames, panels []*image.RGBA, samples int) error {
	sink, err := e.Start(path, emulator.VideoOptions{Scale: scale, FPS: 60, SampleRate: 48000})
	if err != nil {
		return err
	}
	defer sink.Abort()
	for i, f := range frames {
		var panel *image.RGBA
		if i < len(panels) {
			panel = panels[i]
		}
		if err := sink.WriteFrame(f, panel, make([]machine.StereoSample, samples)); err != nil {
			return err
		}
	}
	return sink.Close()
}

// assertNoTempFiles は、動画の一時ファイルが dir に残っていないことを確かめる。
func assertNoTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("failed to read dir: %v", err)
	}
	if len(entries) != 1 {
		t.Errorf("wrong files in dir\nwant:only out.mp4\ngot :%v", entries)
	}
}

// probeStreams は ffprobe で動画のストリームを「codec_type=video,width=4,...;」の形で返す。ffprobe が無ければ空。
// MP4 として読めなければテストを失敗させる。
func probeStreams(t *testing.T, path string) string {
	t.Helper()
	ffprobe, err := exec.LookPath("ffprobe")
	if err != nil {
		return ""
	}
	out, err := exec.Command(ffprobe, "-v", "error", "-count_frames", "-f", "mp4",
		"-show_entries", "stream=codec_type,width,height,nb_read_frames,sample_rate,channels",
		"-of", "compact=p=0:nk=0", path).Output()
	if err != nil {
		t.Fatalf("failed to probe video: %v", err)
	}
	var b strings.Builder
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		var fields []string
		for _, f := range strings.Split(line, "|") {
			// 音のストリームに無い項目（width など）や、映像に無い項目は空や N/A になるので除く。音の nb_read_frames は AAC の都合の数なので見ない
			k, v, _ := strings.Cut(f, "=")
			audioFrames := k == "nb_read_frames" && strings.Contains(line, "codec_type=audio")
			if v != "" && v != "N/A" && !audioFrames {
				fields = append(fields, f)
			}
		}
		b.WriteString(strings.Join(fields, ",") + ";")
	}
	return b.String()
}

// errAny は「何かのエラーで失敗する」ことだけを確かめるときの印。
var errAny = errors.New("any error")

func TestFFmpegDirs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		goos string
		want []string
	}{
		{name: "when macOS, search Homebrew and MacPorts", goos: "darwin", want: []string{"/opt/homebrew/bin", "/usr/local/bin", "/opt/local/bin"}},
		{name: "when not macOS, search only PATH", goos: "linux"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := ffmpegDirs(tt.goos); !slices.Equal(got, tt.want) {
				t.Errorf("wrong dirs\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}
