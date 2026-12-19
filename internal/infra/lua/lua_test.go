package lua

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// screenOf は、左上の点（0, 0）だけ c で、ほかは黒の 4 × 4 の画面を作る。Min をずらして、座標を Min から数えるかも確かめる。
func screenOf(c color.RGBA) image.Image {
	img := image.NewRGBA(image.Rect(8, 8, 12, 12))
	img.SetRGBA(8, 8, c)
	return img
}

var (
	white = color.RGBA{0xFC, 0xFC, 0xFC, 0xFF}
	black = color.RGBA{0, 0, 0, 0xFF}
)

// play は p を最大 limit フレーム動かし、各フレームのボタンと終わった理由を返す。
// frame 番目（0 から）の Next に渡す画面は screens(frame)。0 番目（まだフレームを進めていない）は nil を渡す。
func play(t *testing.T, p *Program, screens func(frame int) image.Image, limit int) ([]machine.Buttons, *emulator.ScriptEnd) {
	t.Helper()
	defer p.Close()
	var got []machine.Buttons
	for frame := range limit + 1 {
		var screen image.Image
		if frame > 0 {
			screen = screens(frame)
		}
		b, end := p.Next(screen)
		if end != nil {
			return got, end
		}
		got = append(got, b)
	}
	t.Fatalf("script did not end in %d frames", limit)
	return nil, nil
}

func buttons(bs ...machine.Button) machine.Buttons {
	var out machine.Buttons
	for _, b := range bs {
		out = out.With(b)
	}
	return out
}

func repeat(b machine.Buttons, n int) []machine.Buttons {
	out := make([]machine.Buttons, n)
	for i := range out {
		out[i] = b
	}
	return out
}

func concat(parts ...[]machine.Buttons) []machine.Buttons {
	var out []machine.Buttons
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func TestProgram(t *testing.T) {
	t.Parallel()

	a := buttons(machine.ButtonA)
	rightB := buttons(machine.ButtonRight, machine.ButtonB)
	left := buttons(machine.ButtonLeft)
	right := buttons(machine.ButtonRight)
	// 5 フレーム目から左上が白くなる画面
	whiteFrom5 := func(frame int) image.Image {
		if frame >= 5 {
			return screenOf(white)
		}
		return screenOf(black)
	}
	allBlack := func(int) image.Image { return screenOf(black) }
	// frame（Next の番号、0 から）が 5 以上で、左上の白い点が (dx, dy) だけずれる画面（景色がスクロールしたつもり）
	shiftFrom5 := func(dx, dy int) func(frame int) image.Image {
		return func(frame int) image.Image {
			img := image.NewRGBA(image.Rect(8, 8, 12, 12))
			if frame >= 5 {
				img.SetRGBA(8+dx, 8+dy, white)
			} else {
				img.SetRGBA(8, 8, white)
			}
			return img
		}
	}
	shiftRightFrom5 := shiftFrom5(1, 0)
	// frame（Next の番号、0 から）が 5 以上で左上が白く、7 だけ黒い画面（描きかけで一度だけ消える窓のつもり）
	flickerAt7 := func(frame int) image.Image {
		if frame >= 5 && frame != 7 {
			return screenOf(white)
		}
		return screenOf(black)
	}

	tests := []struct {
		name        string
		src         string
		screens     func(frame int) image.Image
		wantButtons []machine.Buttons
		wantEnd     emulator.ScriptEnd
		wantErr     string // wantEnd.Kind が ScriptFailed のときにエラーの文に含まれるはずの文字列
		wantLogs    []string
	}{
		{
			name:        "when press and idle, return buttons for each frame and finish",
			src:         `press("A", 2); idle(1); press({"right", "B"}, 2); press("-", 1)`,
			screens:     allBlack,
			wantButtons: concat(repeat(a, 2), repeat(0, 1), repeat(rightB, 2), repeat(0, 1)),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
		},
		{
			name: "when condition holds, wait_until cuts the action at that frame",
			src: `
local ok = wait_until(function() return is_color(0, 0, "#FCFCFC", 4) end, 100, function()
  while true do press("LEFT", 3); press("RIGHT", 3) end
end)
if ok then press("A", 1) end`,
			screens:     whiteFrom5,
			wantButtons: concat(repeat(left, 3), repeat(right, 2), repeat(a, 1)),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
		},
		{
			name:        "when max frames pass, wait_until returns false",
			src:         `if not wait_until(function() return is_color(0, 0, "#FCFCFC") end, 3) then press("B", 1) end`,
			screens:     allBlack,
			wantButtons: concat(repeat(0, 3), repeat(buttons(machine.ButtonB), 1)),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
		},
		{
			name: "when wait_until is nested in an action, the outer condition cuts the inner wait",
			src: `
wait_until(function() return is_color(0, 0, "#FFFFFF", 4) end, 100, function()
  while true do
    wait_until(function() return false end, 600)
  end
end)`,
			screens:     whiteFrom5,
			wantButtons: repeat(0, 5),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
		},
		{
			name: "when condition breaks before frames, wait_until_stable counts again",
			src: `
if wait_until_stable(function() return is_color(0, 0, "#FCFCFC") end, 3, 100) then press("A", 1) end`,
			screens:     flickerAt7,
			wantButtons: concat(repeat(0, 10), repeat(a, 1)),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
		},
		{
			name: "when condition holds for frames, wait_until_stable cuts the action at that frame",
			src: `
local ok = wait_until_stable(function() return is_color(0, 0, "#FCFCFC") end, 2, 100, function()
  while true do press("LEFT", 1) end
end)
if ok then press("A", 1) end`,
			screens:     whiteFrom5,
			wantButtons: concat(repeat(left, 6), repeat(a, 1)),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
		},
		{
			name:        "when max frames pass before frames, wait_until_stable returns false",
			src:         `if not wait_until_stable(function() return is_color(0, 0, "#FCFCFC") end, 3, 6) then press("B", 1) end`,
			screens:     whiteFrom5,
			wantButtons: concat(repeat(0, 6), repeat(buttons(machine.ButtonB), 1)),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
		},
		{
			name:        "when stop is called, end with the reason and where",
			src:         "press(\"A\", 1)\nstop(\"仲間が倒れた\")\npress(\"A\", 1)",
			screens:     allBlack,
			wantButtons: repeat(a, 1),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptStopped, Reason: "仲間が倒れた", Where: "play.lua:2"},
		},
		{
			name:        "when stop is called in pcall, still stop",
			src:         `pcall(stop, "止める"); press("A", 1)`,
			screens:     allBlack,
			wantButtons: nil,
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptStopped, Reason: "止める", Where: "play.lua:1"},
		},
		{
			name: "when watched condition holds, stop at that frame",
			src: `
watch(function() if is_color(0, 0, "#FCFCFC") then stop("白") end end)
press("A", 100)`,
			screens:     whiteFrom5,
			wantButtons: repeat(a, 5),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptStopped, Reason: "白", Where: "play.lua:2"},
		},
		{
			name:        "when script loops without advancing a frame, fail",
			src:         `press("A", 1); while true do end`,
			screens:     allBlack,
			wantButtons: repeat(a, 1),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFailed},
			wantErr:     "without advancing a frame",
		},
		{
			name:    "when button is unknown, fail",
			src:     `press("Z", 1)`,
			screens: allBlack,
			wantEnd: emulator.ScriptEnd{Kind: emulator.ScriptFailed},
			wantErr: `play.lua:1: press: unknown button: "Z"`,
		},
		{
			name:    "when frames is not an integer, fail at the line of the script",
			src:     "\nidle(1.5)",
			screens: allBlack,
			wantEnd: emulator.ScriptEnd{Kind: emulator.ScriptFailed},
			wantErr: "play.lua:2: idle: frames must be an integer",
		},
		{
			name:    "when button is unknown in a function, fail at the line of the call",
			src:     "local function f()\n  press({\"A\", \"Q\"}, 1)\nend\nf()",
			screens: allBlack,
			wantEnd: emulator.ScriptEnd{Kind: emulator.ScriptFailed},
			wantErr: `play.lua:2: press: unknown button: "Q"`,
		},
		{
			name:    "when max frames of wait_until is wrong, fail at the line of the script",
			src:     "\n\nwait_until(function() return true end, -1)",
			screens: allBlack,
			wantEnd: emulator.ScriptEnd{Kind: emulator.ScriptFailed},
			wantErr: "play.lua:3: wait_until: frames must be",
		},
		{
			name:    "when cond of wait_until is not a function, fail at the line of the script",
			src:     "\nwait_until(true, 10)",
			screens: allBlack,
			wantEnd: emulator.ScriptEnd{Kind: emulator.ScriptFailed},
			wantErr: "play.lua:2: wait_until: cond must be a function",
		},
		{
			name:    "when frames of wait_until_stable is 0, fail at the line of the script",
			src:     "\nwait_until_stable(function() return true end, 0, 10)",
			screens: allBlack,
			wantEnd: emulator.ScriptEnd{Kind: emulator.ScriptFailed},
			wantErr: "play.lua:2: wait_until_stable: frames must be an integer of 1 or more",
		},
		{
			name:    "when max frames of wait_until_stable is wrong, fail at the line of the script",
			src:     "\n\nwait_until_stable(function() return true end, 2, -1)",
			screens: allBlack,
			wantEnd: emulator.ScriptEnd{Kind: emulator.ScriptFailed},
			wantErr: "play.lua:3: wait_until_stable: frames must be",
		},
		{
			name:    "when screen is read before the first frame, fail",
			src:     `rgb(0, 0)`,
			screens: allBlack,
			wantEnd: emulator.ScriptEnd{Kind: emulator.ScriptFailed},
			wantErr: "no screen yet",
		},
		{
			name:        "when point is out of the screen, fail",
			src:         `idle(1); rgb(4, 0)`,
			screens:     allBlack,
			wantButtons: repeat(0, 1),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFailed},
			wantErr:     "out of the screen",
		},
		{
			name: "when screen is read, rgb, is_color and color_ratio see the colors",
			src: `
idle(5)
local r, g, b = rgb(0, 0)
log(r, g, b, is_color(0, 0, "#F8F8F8", 4), is_color(0, 0, "F8F8F8", 3), color_ratio(0, 0, 2, 2, "#000000"))`,
			screens:     whiteFrom5,
			wantButtons: repeat(0, 5),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
			wantLogs:    []string{"252\t252\t252\ttrue\tfalse\t0.75"},
		},
		{
			name:        "when frame_count is read, count the frames advanced so far",
			src:         `log(frame_count()); press("A", 3); log(frame_count())`,
			screens:     allBlack,
			wantButtons: repeat(a, 3),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
			wantLogs:    []string{"0", "3"},
		},
		{
			name:        "when the screen changes after capture, diff returns the changed dots and their ratio",
			src:         `idle(1); local s = capture(); idle(5); print(diff(s))`,
			screens:     whiteFrom5,
			wantButtons: repeat(0, 6),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
			wantLogs:    []string{"1\t0.0625"},
		},
		{
			name:        "when capture is given a rect, diff compares only the rect",
			src:         `idle(1); local s = capture(1, 1, 2, 2); idle(5); print(diff(s))`,
			screens:     whiteFrom5,
			wantButtons: repeat(0, 6),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
			wantLogs:    []string{"0\t0"},
		},
		{
			name:        "when capture is given a rect containing the change, diff counts it and the ratio is in the rect",
			src:         `idle(1); local s = capture(0, 0, 2, 2); idle(5); print(diff(s))`,
			screens:     whiteFrom5,
			wantButtons: repeat(0, 6),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
			wantLogs:    []string{"1\t0.25"},
		},
		{
			name:        "when capture is given a zero width, fail",
			src:         `idle(1); capture(0, 0, 0, 1)`,
			screens:     allBlack,
			wantButtons: repeat(0, 1),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFailed},
			wantErr:     "width and height must be 1 or more",
		},
		{
			name:        "when diff is given the shift of the scroll, the shifted screen matches",
			src:         `idle(1); local s = capture(); idle(5); print(diff(s, 0, 0, 0)); print(diff(s, 0, 1, 0))`,
			screens:     shiftRightFrom5,
			wantButtons: repeat(0, 6),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
			wantLogs:    []string{"2\t0.125", "0\t0"},
		},
		{
			// ずらさないと白い点の元と先の 2 点が違う（16 点中 2 点）。下へ 1 ずらすと、比べる 12 点がすべて合う
			name:        "when diff is given a vertical shift, the shifted screen matches",
			src:         `idle(1); local s = capture(); idle(5); print(diff(s, 0, 0, 0)); print(diff(s, 0, 0, 1))`,
			screens:     shiftFrom5(0, 1),
			wantButtons: repeat(0, 6),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
			wantLogs:    []string{"2\t0.125", "0\t0"},
		},
		{
			name:        "when diff is given a tolerance and a shift, both are used",
			src:         `idle(1); local s = capture(); idle(5); print(diff(s, 252, 0, 1)); print(diff(s, 251, 1, 0))`,
			screens:     shiftFrom5(0, 1),
			wantButtons: repeat(0, 6),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
			wantLogs:    []string{"0\t0", "1\t0.08333333333333333"},
		},
		{
			// 左へ 1 ずらすと比べるのは 12 点で、いまの白い点 (1, 0) と覚えた黒い点 (2, 0) の 1 点だけ違う。右へ 4 ずらすと比べる点が無い
			name:        "when diff is given a shift, points shifted out of the screen are not compared",
			src:         `idle(1); local s = capture(); idle(5); print(diff(s, 0, -1, 0)); print(diff(s, 0, 4, 0))`,
			screens:     shiftRightFrom5,
			wantButtons: repeat(0, 6),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
			wantLogs:    []string{"1\t0.08333333333333333", "0\t0"},
		},
		{
			name:        "when the change is within the tolerance, diff does not count it",
			src:         `idle(1); local s = capture(); idle(5); print(diff(s, 252))`,
			screens:     whiteFrom5,
			wantButtons: repeat(0, 6),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
			wantLogs:    []string{"0\t0"},
		},
		{
			name: "when diff is used as a wait_until condition, press until the screen changes",
			src: `
idle(1)
local s = capture()
wait_until(function() return diff(s) >= 1 end, 100, function() while true do press("RIGHT", 1) end end)
press("A", 1)`,
			screens:     whiteFrom5,
			wantButtons: concat(repeat(0, 1), repeat(right, 4), repeat(a, 1)),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFinished},
		},
		{
			name:        "when diff is given a value not from capture, fail",
			src:         `idle(1); diff({})`,
			screens:     allBlack,
			wantButtons: repeat(0, 1),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFailed},
			wantErr:     "play.lua:1",
		},
		{
			name:    "when capture is called before any frame, fail",
			src:     `capture()`,
			screens: allBlack,
			wantEnd: emulator.ScriptEnd{Kind: emulator.ScriptFailed},
			wantErr: "no screen yet",
		},
		{
			name:        "when capture is given a rect out of the screen, fail",
			src:         `idle(1); capture(0, 0, 5, 5)`,
			screens:     allBlack,
			wantButtons: repeat(0, 1),
			wantEnd:     emulator.ScriptEnd{Kind: emulator.ScriptFailed},
			wantErr:     "out of the screen",
		},
		{
			name:     "when math.random is used, the results are the same every time",
			src:      `print(math.random(1, 1000000), math.random(3) <= 3)`,
			screens:  allBlack,
			wantEnd:  emulator.ScriptEnd{Kind: emulator.ScriptFinished},
			wantLogs: []string{"%RANDOM%\ttrue"},
		},
		{
			name:    "when os is used, fail",
			src:     `os.time()`,
			screens: allBlack,
			wantEnd: emulator.ScriptEnd{Kind: emulator.ScriptFailed},
			wantErr: "play.lua:1",
		},
		{
			name:    "when coroutine is used, fail",
			src:     `coroutine.yield(1)`,
			screens: allBlack,
			wantEnd: emulator.ScriptEnd{Kind: emulator.ScriptFailed},
			wantErr: "play.lua:1",
		},
		{
			name:    "when load is used, fail",
			src:     `load("return 1")`,
			screens: allBlack,
			wantEnd: emulator.ScriptEnd{Kind: emulator.ScriptFailed},
			wantErr: "play.lua:1",
		},
	}

	// math.random の 1 回目の値（決まった種なので毎回同じ）を先に取っておく
	firstRandom := ""
	{
		p, err := Load([]byte(`print(math.random(1, 1000000))`), Options{Name: "play.lua", Log: func(s string) { firstRandom = s }})
		if err != nil {
			t.Fatal(err)
		}
		play(t, p, allBlack, 1)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var logs []string
			p, err := Load([]byte(tt.src), Options{Name: "play.lua", Log: func(s string) { logs = append(logs, s) }, FrameTimeout: 100 * time.Millisecond})
			if err != nil {
				t.Fatalf("failed to load: %v", err)
			}
			gotButtons, gotEnd := play(t, p, tt.screens, 1000)
			if !reflect.DeepEqual(gotButtons, tt.wantButtons) {
				t.Errorf("wrong buttons\nwant:%#v\ngot :%#v", tt.wantButtons, gotButtons)
			}
			gotErr := gotEnd.Err
			gotEnd.Err = nil
			if !reflect.DeepEqual(*gotEnd, tt.wantEnd) {
				t.Errorf("wrong end\nwant:%#v\ngot :%#v (err: %v)", tt.wantEnd, *gotEnd, gotErr)
			}
			if tt.wantErr != "" && (gotErr == nil || !strings.Contains(gotErr.Error(), tt.wantErr)) {
				t.Errorf("wrong error\nwant:%q\ngot :%v", tt.wantErr, gotErr)
			}
			wantLogs := tt.wantLogs
			for i, l := range wantLogs {
				wantLogs[i] = strings.ReplaceAll(l, "%RANDOM%", firstRandom)
			}
			if !reflect.DeepEqual(logs, wantLogs) {
				t.Errorf("wrong logs\nwant:%#v\ngot :%#v", wantLogs, logs)
			}
		})
	}
}

func TestLoad(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		src     string
		wantErr bool
	}{
		{name: "when script is valid, load", src: `press("A", 1)`},
		{name: "when script has a syntax error, fail", src: `press("A", 1`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, err := Load([]byte(tt.src), Options{Name: "play.lua"})
			if (err != nil) != tt.wantErr {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if p != nil {
				p.Close()
			}
		})
	}
}

func TestProgramCloseTwice(t *testing.T) {
	t.Parallel()

	p, err := Load([]byte(`press("A", 10)`), Options{Name: "play.lua"})
	if err != nil {
		t.Fatal(err)
	}
	p.Close()
	p.Close()
	if _, end := p.Next(nil); end == nil || end.Kind != emulator.ScriptCanceled {
		t.Errorf("wrong end after close\nwant:%v\ngot :%#v", emulator.ScriptCanceled, end)
	}
}

func TestLoadProgram(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		src      string
		wantErr  string
		wantLogs []string
	}{
		{name: "when script is valid, pass its logs", src: `log("hi") press("A", 1)`, wantLogs: []string{"hi"}},
		{name: "when script has a syntax error, fail with file name and no program", src: `press("A", 1`, wantErr: "grind.lua"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var logs []string
			p, err := LoadProgram("grind.lua", []byte(tt.src), emulator.ScriptEnv{Log: func(msg string) { logs = append(logs, msg) }})
			if tt.wantErr != "" {
				// 失敗したときは nil のインターフェースを返す（中身が nil の *Program ではない）
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) || p != nil {
					t.Fatalf("wrong result\nwant:error with %q, nil program\ngot :%v, %#v", tt.wantErr, err, p)
				}
				return
			}
			if err != nil {
				t.Fatalf("failed to load: %v", err)
			}
			defer p.Close()
			p.Next(nil)
			if !reflect.DeepEqual(logs, tt.wantLogs) {
				t.Errorf("wrong logs\nwant:%#v\ngot :%#v", tt.wantLogs, logs)
			}
		})
	}
}

// pngOf は幅 w の点の並び pix（左上から行ごと）の PNG を作る。
func pngOf(t *testing.T, w int, pix ...color.NRGBA) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, len(pix)/w))
	for i, c := range pix {
		img.SetNRGBA(i%w, i/w, c)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("failed to encode png: %v", err)
	}
	return buf.Bytes()
}

func TestMatch(t *testing.T) {
	t.Parallel()

	w := color.NRGBA{0xFC, 0xFC, 0xFC, 0xFF}
	k := color.NRGBA{0, 0, 0, 0xFF}
	clear := color.NRGBA{}
	// 画面（screenOf(white)）は左上 (0, 0) だけ白で、ほかは黒の 4 × 4
	files := map[string][]byte{
		"corner.png":     pngOf(t, 2, w, k, k, k),
		"UPPER.PNG":      pngOf(t, 2, w, k, k, k),
		"img/corner.png": pngOf(t, 2, w, k, k, k),
		"gray.png":       pngOf(t, 1, color.NRGBA{0xF0, 0xF0, 0xF0, 0xFF}),
		"hole.png":       pngOf(t, 2, clear, k, k, k), // 左上は透明なので比べない
		"large.png":      pngOf(t, 257, make([]color.NRGBA, 257)...),
		"broken.png":     []byte("not png"),
	}
	a, b := buttons(machine.ButtonA), buttons(machine.ButtonB)

	tests := []struct {
		name      string
		call      string // idle(1) のあとに if <call> then A else B を動かす
		noRead    bool
		want      machine.Buttons
		wantErr   string
		wantReads int // ReadFile を呼んだ回数
	}{
		{name: "when image matches screen, return true", call: `match("corner.png", 0, 0)`, want: a, wantReads: 1},
		{name: "when image is in a sub folder, read it", call: `match("img/corner.png", 0, 0)`, want: a, wantReads: 1},
		{name: "when image does not match screen, return false", call: `match("corner.png", 1, 1)`, want: b, wantReads: 1},
		{name: "when color is within tolerance, return true", call: `match("gray.png", 0, 0, 12)`, want: a, wantReads: 1},
		{name: "when color is out of tolerance, return false", call: `match("gray.png", 0, 0, 11)`, want: b, wantReads: 1},
		{name: "when image has transparent points, skip them", call: `match("hole.png", 1, 1)`, want: a, wantReads: 1},
		{name: "when same image is used twice, read it once", call: `match("corner.png", 1, 1) or match("corner.png", 0, 0)`, want: a, wantReads: 1},
		{name: "when image goes out of screen, fail", call: `match("corner.png", 3, 3)`, wantErr: "play.lua:1: point is out of the screen", wantReads: 1},
		{name: "when path goes out of script folder, fail", call: `match("../corner.png", 0, 0)`, wantErr: "relative to the script folder"},
		{name: "when path is absolute, fail", call: `match("/corner.png", 0, 0)`, wantErr: "relative to the script folder"},
		{name: "when file is not png, fail", call: `match("corner.txt", 0, 0)`, wantErr: "relative to the script folder"},
		{name: "when file does not exist, fail", call: `match("missing.png", 0, 0)`, wantErr: "failed to read image; image: missing.png", wantReads: 1},
		{name: "when file is broken, fail", call: `match("broken.png", 0, 0)`, wantErr: "failed to read image as png", wantReads: 1},
		{name: "when image is too large, fail", call: `match("large.png", 0, 0)`, wantErr: "image is too large", wantReads: 1},
		{name: "when files cannot be read, fail", call: `match("corner.png", 0, 0)`, noRead: true, wantErr: "files cannot be read in this script"},
		{name: "when extension is upper case, read it", call: `match("UPPER.PNG", 0, 0)`, want: a, wantReads: 1},
		{name: "when image goes out of left side, fail", call: `match("corner.png", -1, 0)`, wantErr: "point is out of the screen", wantReads: 1},
		{name: "when path has backslash, fail", call: `match("img\\corner.png", 0, 0)`, wantErr: "relative to the script folder"},
		{name: "when path is dot, fail", call: `match(".", 0, 0)`, wantErr: "relative to the script folder"},
		{name: "when path is a device name on windows, fail", call: `match("CON.png", 0, 0)`, wantErr: "relative to the script folder"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			reads := 0
			opts := Options{Name: "play.lua"}
			if !tt.noRead {
				opts.ReadFile = func(name string) ([]byte, error) {
					reads++
					data, ok := files[name]
					if !ok {
						return nil, fs.ErrNotExist
					}
					return data, nil
				}
			}
			src := `idle(1) if ` + tt.call + ` then press("A", 1) else press("B", 1) end`
			p, err := Load([]byte(src), opts)
			if err != nil {
				t.Fatalf("failed to load: %v", err)
			}
			got, end := play(t, p, func(int) image.Image { return screenOf(white) }, 10)
			if tt.wantErr != "" {
				if end.Kind != emulator.ScriptFailed || !strings.Contains(end.Err.Error(), tt.wantErr) {
					t.Errorf("wrong end\nwant:failed with %q\ngot :%v", tt.wantErr, end)
				}
			} else if want := []machine.Buttons{0, tt.want}; !reflect.DeepEqual(got, want) || end.Kind != emulator.ScriptFinished {
				t.Errorf("wrong result\nwant:%v, finished\ngot :%v, %v", want, got, end)
			}
			if reads != tt.wantReads {
				t.Errorf("wrong reads\nwant:%d\ngot :%d", tt.wantReads, reads)
			}
		})
	}
}
