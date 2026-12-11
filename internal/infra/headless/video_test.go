package headless

import (
	"bytes"
	"errors"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

	ffmpeg, _ := exec.LookPath("ffmpeg")
	falseCmd, _ := exec.LookPath("false")

	tests := []struct {
		name       string
		machine    machine.Machine
		ffmpeg     string // 空なら、その環境で飛ばす
		wantLog    string // <path> は動画のパス
		wantStream string // ffprobe で見たストリーム（ffprobe が無ければ見ない）
		wantErr    error  // nil でなければ失敗し、前からあるファイルを変えない
	}{
		{
			name: "when machine makes sound, save video with sound", machine: soundMachine{}, ffmpeg: ffmpeg,
			wantLog:    "frame 3: video saved: <path>\nframe 3: done\n",
			wantStream: "codec_type=video,width=4,height=4,nb_read_frames=3;codec_type=audio,sample_rate=48000,channels=2;",
		},
		{
			name: "when machine makes no sound, save video without sound", machine: fakeMachine{}, ffmpeg: ffmpeg,
			wantLog:    "frame 3: video saved: <path>\nframe 3: done\n",
			wantStream: "codec_type=video,width=4,height=4,nb_read_frames=3;",
		},
		{name: "when ffmpeg is not found, fail before running", machine: fakeMachine{}, ffmpeg: filepath.Join(t.TempDir(), "missing-ffmpeg"), wantErr: errFFmpegNotFound},
		{name: "when ffmpeg fails, fail", machine: fakeMachine{}, ffmpeg: falseCmd, wantErr: errAny},
		{name: "when frame size changes, fail", machine: &sizeChangingMachine{}, ffmpeg: ffmpeg, wantErr: errAny},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.ffmpeg == "" {
				t.Skip("ffmpeg or false is not in PATH")
			}

			path := filepath.Join(t.TempDir(), "out.mp4")
			old := []byte("old video")
			if err := os.WriteFile(path, old, 0o644); err != nil {
				t.Fatalf("failed to write old video: %v", err)
			}
			var log bytes.Buffer
			opts := Options{Frames: 3, VideoPath: path, VideoScale: 2, FFmpegPath: tt.ffmpeg, Log: &log}
			err := Run(emulator.NewSession(tt.machine, []byte("rom")), opts)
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
				t.Fatalf("failed to run: %v", err)
			}
			if want := bytes.ReplaceAll([]byte(tt.wantLog), []byte("<path>"), []byte(path)); !bytes.Equal(want, log.Bytes()) {
				t.Errorf("wrong log\nwant:%q\ngot :%q", want, log.String())
			}
			assertNoTempFiles(t, filepath.Dir(path))
			if got := probeStreams(t, path); got != "" && got != tt.wantStream {
				t.Errorf("wrong streams\nwant:%v\ngot :%v", tt.wantStream, got)
			}
		})
	}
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
