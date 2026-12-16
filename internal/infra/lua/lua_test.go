package lua

import (
	"image"
	"image/color"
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
			p, err := LoadProgram("grind.lua", []byte(tt.src), func(msg string) { logs = append(logs, msg) })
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
