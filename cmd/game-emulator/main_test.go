package main

import (
	"bytes"
	"image"
	"image/png"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// testROM は通しで動かすのに使う、同梱の AccuracyCoin（MIT）。
const testROM = "../../test/roms/accuracycoin/AccuracyCoin.nes"

// gbTestROM は GB と判定して開けるかを確かめる ROM（自作の CPU テスト ROM）。GB の CPU はまだ無いので実行はせず、
// ヘッダの入口 $0101 にある JP のオペコード $C3（common.inc の header で置く）を読んで確かめる。
const gbTestROM = "../../test/roms/gb-cpu-test/nop.gb"

// gbaTestROM は GBA と判定して開けるかを確かめる ROM。
const gbaTestROM = "../../test/roms/gba-tests/arm.gba"

// ウィンドウを開く場合（引数なし・ROM を開けたとき）は画面が要るので、ここでは確かめない。ウィンドウを開く前に失敗する場合だけを確かめる。
func TestRun(t *testing.T) {
	t.Parallel()

	emptyDir := t.TempDir() // ROM の無いフォルダ
	// コメントだけで、押すフレームの無い自動操作スクリプト
	emptyScript := filepath.Join(t.TempDir(), "empty.txt")
	if err := os.WriteFile(emptyScript, []byte("# no frames\n"), 0o644); err != nil {
		t.Fatalf("failed to write script: %v", err)
	}

	tests := []struct {
		name       string
		args       []string
		wantCode   int
		wantStdout string
	}{
		{
			name:       "when headless runs frames, print last frame and watch values",
			args:       []string{"headless", "-stop-frame", "3", "-print-memory", "0x0001,37", testROM},
			wantCode:   0,
			wantStdout: "frame 3: done 0001=04 0037=00\n",
		},
		{
			name:       "when headless opens GB ROM, detect GB and read its ROM",
			args:       []string{"headless", "-stop-frame", "2", "-print-memory", "0x0101", gbTestROM},
			wantCode:   0,
			wantStdout: "frame 2: done 0101=C3\n",
		},
		{
			// $0003 は BIOS の場所で、外から読むと起動の直後の命令（$E129F000）の上位の 1 バイトが返る
			name:       "when headless opens GBA ROM, detect GBA and read BIOS latch",
			args:       []string{"headless", "-stop-frame", "2", "-print-memory", "0x0003", gbaTestROM},
			wantCode:   0,
			wantStdout: "frame 2: done 0003=E1\n",
		},
		{
			name:       "when headless has no ROM, fail",
			args:       []string{"headless", "-stop-frame", "3"},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when headless autoplay script has no frames, run 1 frame",
			args:       []string{"headless", "-autoplay", emptyScript, testROM},
			wantCode:   0,
			wantStdout: "frame 1: autoplay finished\nframe 1: done\n",
		},
		{
			name:       "when headless has neither stop-frame nor autoplay, fail",
			args:       []string{"headless", testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when headless ROM does not exist, fail",
			args:       []string{"headless", "-stop-frame", "1", "missing.nes"},
			wantCode:   1,
			wantStdout: "",
		},
		{
			name:       "when headless ROM is unknown, fail",
			args:       []string{"headless", "-stop-frame", "1", "main.go"},
			wantCode:   1,
			wantStdout: "",
		},
		{
			name:       "when headless trace frame is given without trace file, fail with usage error",
			args:       []string{"headless", "-stop-frame", "2", "-trace-start-frame", "1", testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when headless trace memory access range is reversed, fail with usage error",
			args:       []string{"headless", "-stop-frame", "2", "-trace-file", "t.log", "-trace-memory-access", "0x4000-0x2000", testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when headless frames is negative, fail with usage error",
			args:       []string{"headless", "-stop-frame", "-1", testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when headless save frame is after last frame, fail with usage error",
			args:       []string{"headless", "-stop-frame", "3", "-save-state", "x.state", "-save-state-frame", "4", testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when headless shot frame is after last frame, fail with usage error",
			args:       []string{"headless", "-stop-frame", "3", "-screenshot-frames", "4", testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when headless out dir does not exist, fail with usage error",
			args:       []string{"headless", "-stop-frame", "3", "-screenshot-frames", "1", "-screenshot-dir", "missing-dir", testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when headless video scale is 0, fail with usage error",
			args:       []string{"headless", "-stop-frame", "3", "-video-file", "out.mp4", "-video-scale", "0", testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when headless watch address is over 16 bits, fail with usage error",
			args:       []string{"headless", "-stop-frame", "1", "-print-memory", "0x10000", testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when headless autoplay script does not exist, fail",
			args:       []string{"headless", "-autoplay", "missing.txt", testROM},
			wantCode:   1,
			wantStdout: "",
		},
		{
			name:       "when headless autoplay script is broken, fail",
			args:       []string{"headless", "-autoplay", "main.go", testROM},
			wantCode:   1,
			wantStdout: "",
		},
		{
			name:       "when headless sav is given for ROM without battery, fail",
			args:       []string{"headless", "-load-battery-sav", "main.go", "-stop-frame", "1", testROM},
			wantCode:   1,
			wantStdout: "",
		},
		{
			name:       "when headless state does not exist, fail",
			args:       []string{"headless", "-load-state", "missing.state", "-stop-frame", "1", testROM},
			wantCode:   1,
			wantStdout: "",
		},
		{
			name:       "when headless state is not a state file, fail",
			args:       []string{"headless", "-load-state", "main.go", "-stop-frame", "1", testROM},
			wantCode:   1,
			wantStdout: "",
		},
		{
			name:       "when headless watch address is invalid, fail",
			args:       []string{"headless", "-stop-frame", "1", "-print-memory", "xyz", testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when headless shot frame is invalid, fail",
			args:       []string{"headless", "-stop-frame", "1", "-screenshot-frames", "0", testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when -version, print version",
			args:       []string{"-version"},
			wantCode:   0,
			wantStdout: "dev\n",
		},
		{
			name:       "when -h, print usage and succeed",
			args:       []string{"-h"},
			wantCode:   0,
			wantStdout: "",
		},
		{
			name:       "when -version has extra arg, fail with usage error",
			args:       []string{"-version", "extra"},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when headless -h, print usage and succeed",
			args:       []string{"headless", "-h"},
			wantCode:   0,
			wantStdout: "",
		},
		{
			name:       "when headless has unknown flag, fail with usage error",
			args:       []string{"headless", "-unknown"},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when window ROM does not exist, fail",
			args:       []string{"missing.nes"},
			wantCode:   1,
			wantStdout: "",
		},
		{
			name:       "when window ROM does not exist with -disable-sound, fail",
			args:       []string{"-disable-sound", "missing.nes"},
			wantCode:   1,
			wantStdout: "",
		},
		{
			name:       "when window ROM is unknown, fail",
			args:       []string{"main.go"},
			wantCode:   1,
			wantStdout: "",
		},
		{
			name:       "when window folder has no ROM, fail",
			args:       []string{emptyDir},
			wantCode:   1,
			wantStdout: "",
		},
		{
			name:       "when window has two ROMs, fail with usage error",
			args:       []string{testROM, testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when headless has extra arg, fail",
			args:       []string{"headless", "-stop-frame", "1", testROM, "extra"},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when mcp address is not localhost, fail with usage error",
			args:       []string{"-mcp-listen-addr", "example.com:8765", testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when mcp address has no port, fail with usage error",
			args:       []string{"-mcp-listen-addr", "localhost", testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when link cable address is not localhost, fail with usage error",
			args:       []string{"-link-cable-addr", "example.com:8770", testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when link cable is plugged without ROM, fail before opening window",
			args:       []string{"-plug-link-cable"},
			wantCode:   1,
			wantStdout: "",
		},
		{
			name:       "when flag comes after ROM, fail with usage error",
			args:       []string{testROM, "-mcp-listen-addr", "localhost:8765"},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when window ROM does not exist with mcp listen addr, fail before listening",
			args:       []string{"-mcp-listen-addr", "127.0.0.1:0", "missing.nes"},
			wantCode:   1,
			wantStdout: "",
		},
		{
			name:       "when window scale is out of range, fail with usage error",
			args:       []string{"-window-scale", "5", testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when window scale is zero, fail with usage error",
			args:       []string{"-window-scale", "0", testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when always record minutes is not a choice, fail with usage error",
			args:       []string{"-always-record-minutes", "2", testROM},
			wantCode:   2,
			wantStdout: "",
		},
		{
			name:       "when unknown flag, fail with usage error",
			args:       []string{"-unknown"},
			wantCode:   2,
			wantStdout: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer
			got := run(tt.args, &stdout, &stderr)
			if got != tt.wantCode {
				t.Errorf("wrong exit code\nwant:%d\ngot :%d\nstderr:%s", tt.wantCode, got, stderr.String())
			}
			if stdout.String() != tt.wantStdout {
				t.Errorf("wrong stdout\nwant:%q\ngot :%q", tt.wantStdout, stdout.String())
			}
		})
	}
}

// TestRunMCPPortInUse は、-mcp-listen-addr のポートを使えないときに、ウィンドウを開く前に失敗するかを確かめる。
func TestRunMCPPortInUse(t *testing.T) {
	t.Parallel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer func() { _ = ln.Close() }()
	var stdout, stderr bytes.Buffer
	if got := run([]string{"-mcp-listen-addr", ln.Addr().String(), testROM}, &stdout, &stderr); got != 1 {
		t.Errorf("wrong exit code\nwant:%d\ngot :%d\nstderr:%s", 1, got, stderr.String())
	}
	if !strings.Contains(stderr.String(), "failed to listen for mcp") {
		t.Errorf("wrong stderr\nwant:%q in it\ngot :%s", "failed to listen for mcp", stderr.String())
	}
}

// TestRunHeadlessFiles は、headless で自動操作スクリプトを再生して PNG と状態を保存し、その状態から続きを動かせるかを確かめる。
// 後の手順は前の手順が保存した状態を使う通しのテストなので、テーブルの手順を t.Run に分けずに順に動かす。
func TestRunHeadlessFiles(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	script := filepath.Join(dir, "play.txt")
	// AccuracyCoin のメニューで START を押して、全項目を実行し始める
	if err := os.WriteFile(script, []byte("120 -\n5 START\n75 -\n"), 0o644); err != nil {
		t.Fatalf("failed to write script: %v", err)
	}
	state := filepath.Join(dir, "mid.state")

	tests := []struct {
		name       string
		args       []string
		wantStdout []string // 標準出力の行（dir は <dir> と書く）
		wantFiles  []string // dir に作られるファイル
	}{
		{
			name: "when script is played, save PNG and state at given frames",
			args: []string{"headless", "-autoplay", script, "-screenshot-frames", "1,200", "-screenshot-dir", dir, "-save-state", state, "-save-state-frame", "150", testROM},
			wantStdout: []string{
				"frame 1: <dir>/frame000001.png",
				"frame 150: state saved: " + state,
				"frame 200: <dir>/frame000200.png",
				"frame 201: autoplay finished",
				"frame 201: done",
			},
			wantFiles: []string{"frame000001.png", "frame000200.png", "mid.state"},
		},
		{
			name:       "when state is loaded, count frames from it",
			args:       []string{"headless", "-load-state", state, "-stop-frame", "2", testROM},
			wantStdout: []string{"frame 2: done"},
		},
		{
			name:       "when trace file is given, write trace of given frame",
			args:       []string{"headless", "-load-state", state, "-stop-frame", "2", "-trace-file", filepath.Join(dir, "trace.log"), "-trace-instructions", "-trace-memory-access", "0x2000-0x401F", "-trace-start-frame", "2", testROM},
			wantStdout: []string{"frame 2: done"},
			wantFiles:  []string{"trace.log"},
		},
		{
			name:       "when frames is 0 with save state, save without running",
			args:       []string{"headless", "-load-state", state, "-save-state", filepath.Join(dir, "copy.state"), testROM},
			wantStdout: []string{"frame 0: state saved: " + filepath.Join(dir, "copy.state")},
			wantFiles:  []string{"copy.state"},
		},
	}

	for _, tt := range tests {
		var stdout, stderr bytes.Buffer
		if code := run(tt.args, &stdout, &stderr); code != 0 {
			t.Fatalf("wrong exit code; case: %v\nwant:0\ngot :%d\nstderr:%s", tt.name, code, stderr.String())
		}
		want := strings.ReplaceAll(strings.Join(tt.wantStdout, "\n")+"\n", "<dir>", dir)
		if stdout.String() != want {
			t.Errorf("wrong stdout; case: %v\nwant:%q\ngot :%q", tt.name, want, stdout.String())
		}
		for _, f := range tt.wantFiles {
			if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
				t.Errorf("wrong files; case: %v\nwant:%v exists\ngot :%v", tt.name, f, err)
			}
		}
	}
}

// transparentPNG は 1 × 1 の透明な PNG を作る（match で比べる点が無いので、どの画面とも一致する）。
func transparentPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatalf("failed to encode png: %v", err)
	}
	return buf.Bytes()
}

// TestRunHeadlessLua は、headless で Lua の自動操作スクリプトを再生し、終わったフレームで止めて理由を書くかを確かめる。
func TestRunHeadlessLua(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		script     string
		args       []string          // -autoplay と ROM の間に入れるもの
		files      map[string][]byte // スクリプトと同じフォルダに置くファイル（フォルダからの相対パス）
		wantCode   int
		wantStdout []string // 標準出力の行（dir は <dir> と書く）
		wantStderr string   // 標準エラーに含まれるはずの文字列（空なら標準エラーに何も出ないこと）
	}{
		{
			name: "when lua script stops, stop at that frame and write the reason",
			script: `idle(10)
local r, g, b = rgb(0, 0)
log("color", r >= 0 and g >= 0 and b >= 0)
local ok = wait_until(function() return frame_count() >= 30 end, 100, function()
  while true do press("A", 4); idle(4) end
end)
log("waited", ok, frame_count())
stop("done")`,
			args: []string{"-save-state", "<dir>/stopped.state"},
			wantStdout: []string{
				"frame 11: log: color\ttrue",
				"frame 31: log: waited\ttrue\t30",
				"frame 31: autoplay stopped: done (play.lua:8)",
				"frame 31: state saved: <dir>/stopped.state",
				"frame 31: done",
			},
		},
		{
			name:       "when lua script is given with stop-frame, run to that frame",
			script:     `press("START", 5)`,
			args:       []string{"-stop-frame", "20"},
			wantStdout: []string{"frame 6: autoplay finished", "frame 20: done"},
		},
		{
			name:       "when lua script has an error, fail with it",
			script:     "idle(3)\npress(\"Z\", 1)",
			wantCode:   1,
			wantStdout: []string{"frame 4: autoplay failed: failed to run lua script: play.lua:2: press: unknown button: \"Z\"", "frame 4: done"},
			wantStderr: "autoplay script failed",
		},
		{
			name:       "when lua script ends before the save frame, fail",
			script:     `idle(5)`,
			args:       []string{"-save-state", "<dir>/late.state", "-save-state-frame", "100"},
			wantCode:   1,
			wantStdout: []string{"frame 6: autoplay finished", "frame 6: done"},
			wantStderr: "autoplay script ended before requested frames",
		},
		{
			name:       "when lua script uses match, read image from script folder",
			script:     `idle(1) if match("img/any.png", 0, 0) then log("matched") end`,
			files:      map[string][]byte{"img/any.png": transparentPNG(t)},
			wantStdout: []string{"frame 2: log: matched", "frame 2: autoplay finished", "frame 2: done"},
		},
		{
			name:       "when image for match does not exist, fail with its path",
			script:     `idle(1) match("missing.png", 0, 0)`,
			wantCode:   1,
			wantStdout: []string{"frame 2: autoplay failed: failed to run lua script: play.lua:1: failed to read image; image: missing.png: failed to read file for autoplay script; path: <dir>/missing.png: failed to read file; path: <dir>/missing.png: open <dir>/missing.png: no such file or directory", "frame 2: done"},
			wantStderr: "autoplay script failed",
		},
		{
			name:       "when lua script has a syntax error, fail before running",
			script:     `press("A", 1`,
			wantCode:   1,
			wantStderr: "failed to load lua autoplay script",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// エラーの場所に出るスクリプトの名前をそろえるため、ケースごとのフォルダに play.lua の名前で置く
			sub := t.TempDir()
			play := filepath.Join(sub, "play.lua")
			if err := os.WriteFile(play, []byte(tt.script), 0o644); err != nil {
				t.Fatalf("failed to write script: %v", err)
			}
			for name, data := range tt.files {
				path := filepath.Join(sub, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatalf("failed to make folder: %v", err)
				}
				if err := os.WriteFile(path, data, 0o644); err != nil {
					t.Fatalf("failed to write file: %v", err)
				}
			}
			args := []string{"headless", "-autoplay", play}
			for _, a := range tt.args {
				args = append(args, strings.ReplaceAll(a, "<dir>", sub))
			}
			args = append(args, testROM)
			var stdout, stderr bytes.Buffer
			if code := run(args, &stdout, &stderr); code != tt.wantCode {
				t.Fatalf("wrong exit code\nwant:%d\ngot :%d\nstderr:%s", tt.wantCode, code, stderr.String())
			}
			want := ""
			if len(tt.wantStdout) > 0 {
				want = strings.ReplaceAll(strings.Join(tt.wantStdout, "\n")+"\n", "<dir>", sub)
			}
			if stdout.String() != want {
				t.Errorf("wrong stdout\nwant:%q\ngot :%q", want, stdout.String())
			}
			if (tt.wantStderr == "" && stderr.Len() != 0) || !strings.Contains(stderr.String(), tt.wantStderr) {
				t.Errorf("wrong stderr\nwant:%q in it\ngot :%s", tt.wantStderr, stderr.String())
			}
		})
	}
}

// TestRunHeadlessLuaSameAsText は、同じボタンを押す Lua とテキストの自動操作スクリプトを電源投入から再生すると、
// 同じフレームで止まり、同じ状態になるかを確かめる（Lua も電源投入の最初のフレームでは入力を読まない扱いになる）。
func TestRunHeadlessLuaSameAsText(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	scripts := map[string]string{
		"play.txt": "120 -\n5 START\n10 -\n3 DOWN\n",
		"play.lua": `idle(120); press("START", 5); idle(10); press("DOWN", 3)`,
	}
	var states [][]byte
	for _, name := range []string{"play.txt", "play.lua"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(scripts[name]), 0o644); err != nil {
			t.Fatal(err)
		}
		state := path + ".state"
		var stdout, stderr bytes.Buffer
		if code := run([]string{"headless", "-autoplay", path, "-save-state", state, testROM}, &stdout, &stderr); code != 0 {
			t.Fatalf("wrong exit code; script: %v\nwant:0\ngot :%d\nstderr:%s", name, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "frame 139: done") {
			t.Errorf("wrong stdout; script: %v\nwant:%q in it\ngot :%q", name, "frame 139: done", stdout.String())
		}
		data, err := os.ReadFile(state)
		if err != nil {
			t.Fatal(err)
		}
		states = append(states, data)
	}
	if !bytes.Equal(states[0], states[1]) {
		t.Errorf("wrong state of lua script\nwant: same as text script\ngot : different")
	}
}

// TestRunHeadlessScriptChain は、スクリプトを 2 つに分けて「電源投入から 1 つ目を再生して保存」「そのステートから 2 つ目を
// 再生」したときと、2 つをつないだスクリプトを電源投入から再生したときとで、最後の状態が同じになるかを確かめる。
// -stop-frame を省いたときに、どちらもスクリプトを使い終えたフレームで止めることを見る。
func TestRunHeadlessScriptChain(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	first, second := "120 -\n5 START\n", "10 -\n3 DOWN\n7 -\n"
	whole := first + second
	write := func(name, body string) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatalf("failed to write file: %v", err)
		}
		return p
	}
	firstPath, secondPath, wholePath := write("first.txt", first), write("second.txt", second), write("whole.txt", whole)
	mid, chained, direct := filepath.Join(dir, "mid.state"), filepath.Join(dir, "chained.state"), filepath.Join(dir, "direct.state")

	steps := []struct {
		name       string
		args       []string
		wantStdout string // 最後の行
	}{
		{
			// 電源投入からは、最初のフレームで入力を読まないので、スクリプトの長さ（125）+ 1 で止める
			name:       "when first script is played from power-on, stop at its length + 1",
			args:       []string{"headless", "-autoplay", firstPath, "-save-state", mid, testROM},
			wantStdout: "frame 126: done",
		},
		{
			name:       "when second script is played from state, stop at its length",
			args:       []string{"headless", "-load-state", mid, "-autoplay", secondPath, "-save-state", chained, testROM},
			wantStdout: "frame 20: done",
		},
		{
			name:       "when joined script is played from power-on, stop at its length + 1",
			args:       []string{"headless", "-autoplay", wholePath, "-save-state", direct, testROM},
			wantStdout: "frame 146: done",
		},
	}
	for _, st := range steps {
		var stdout, stderr bytes.Buffer
		if code := run(st.args, &stdout, &stderr); code != 0 {
			t.Fatalf("wrong exit code; case: %v\nwant:0\ngot :%d\nstderr:%s", st.name, code, stderr.String())
		}
		lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
		if got := lines[len(lines)-1]; got != st.wantStdout {
			t.Errorf("wrong last line; case: %v\nwant:%q\ngot :%q", st.name, st.wantStdout, got)
		}
	}
	got, err := os.ReadFile(chained)
	if err != nil {
		t.Fatalf("failed to read state: %v", err)
	}
	want, err := os.ReadFile(direct)
	if err != nil {
		t.Fatalf("failed to read state: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("wrong chained state\nwant:same as %v\ngot :differs (%d bytes, %d bytes)", direct, len(got), len(want))
	}
}

func TestParseAddrRanges(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		s       string
		want    []machine.AddressRange
		wantErr bool
	}{
		{name: "when empty, return no ranges", s: "", want: nil},
		{name: "when range is given, return it", s: "0x2000-0x401F", want: []machine.AddressRange{{First: 0x2000, Last: 0x401F}}},
		{name: "when single address without 0x is given, return one-address range", s: "770", want: []machine.AddressRange{{First: 0x0770, Last: 0x0770}}},
		{name: "when several are given, return all", s: "0x2000-0x2007, 0x4016", want: []machine.AddressRange{{First: 0x2000, Last: 0x2007}, {First: 0x4016, Last: 0x4016}}},
		{name: "when range is reversed, fail", s: "0x4000-0x2000", wantErr: true},
		{name: "when address is not hex, fail", s: "0x20G0", wantErr: true},
		{name: "when address is over 16 bits, fail", s: "0x10000", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseAddrRanges(tt.s)
			if (err != nil) != tt.wantErr {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if !reflect.DeepEqual(tt.want, got) {
				t.Errorf("wrong ranges\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestCheckLocalAddr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		addr    string
		wantErr bool
	}{
		{name: "when host is localhost, accept", addr: "localhost:8765"},
		{name: "when host is IPv4 loopback, accept", addr: "127.0.0.1:8765"},
		{name: "when host is IPv6 loopback, accept", addr: "[::1]:8765"},
		{name: "when host is all interfaces, fail", addr: "0.0.0.0:8765", wantErr: true},
		{name: "when host is empty, fail", addr: ":8765", wantErr: true},
		{name: "when host is other computer, fail", addr: "192.168.0.2:8765", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := checkLocalAddr(tt.addr); (err != nil) != tt.wantErr {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
		})
	}
}

// TestRunHeadlessVideo は、-video-file でハードに音を作らせ、画面と音の入った動画ができることを確かめる。ffmpeg・ffprobe が無ければ飛ばす。
func TestRunHeadlessVideo(t *testing.T) {
	t.Parallel()

	ffprobe, err := exec.LookPath("ffprobe")
	if _, ferr := exec.LookPath("ffmpeg"); ferr != nil || err != nil {
		t.Skip("ffmpeg or ffprobe is not in PATH")
	}

	path := filepath.Join(t.TempDir(), "out.mp4")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"headless", "-stop-frame", "10", "-video-file", path, "-video-scale", "1", testROM}, &stdout, &stderr); code != 0 {
		t.Fatalf("wrong exit code\nwant:0\ngot :%d\nstderr:%s", code, stderr.String())
	}
	out, err := exec.Command(ffprobe, "-v", "error", "-show_entries", "stream=codec_type,width,height", "-of", "csv=p=0", path).Output()
	if err != nil {
		t.Fatalf("failed to probe video: %v", err)
	}
	if want := "video,256,240\naudio\n"; string(out) != want {
		t.Errorf("wrong streams\nwant:%q\ngot :%q", want, out)
	}
}
