package emulator

import (
	"errors"
	"image"
	"reflect"
	"strings"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestSessionScriptButtons(t *testing.T) {
	t.Parallel()

	a := buttons(machine.ButtonA)
	tests := []struct {
		name   string
		script string
		hands  []machine.Buttons
		after  func(s *Session)  // Step のあとに行うこと
		want   []machine.Buttons // Step（と after）ごとの ScriptButtons
	}{
		{
			// 電源投入の直後は 1 Step 遅らせるので、最初の Step はスクリプトを使わない
			name:   "when script is played from power-on, show its buttons from second step",
			script: "2 A\n1 -\n",
			hands:  []machine.Buttons{0, 0, 0, 0},
			want:   []machine.Buttons{0, a, a, 0},
		},
		{
			name:   "when script is stopped, show no button",
			script: "5 A\n",
			hands:  []machine.Buttons{0, 0},
			after:  func(s *Session) { s.StopScript() },
			want:   []machine.Buttons{0, 0},
		},
		{
			name:   "when script is played again, show no button until next step",
			script: "5 A\n",
			hands:  []machine.Buttons{0, 0},
			after: func(s *Session) {
				script, _ := ParseScript(strings.NewReader("5 A\n"))
				s.PlayScript(script)
			},
			want: []machine.Buttons{0, 0},
		},
		{name: "when no script, show no button", hands: []machine.Buttons{a}, want: []machine.Buttons{0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := NewSession(&fakeMachine{}, testROM)
			if tt.script != "" {
				script, err := ParseScript(strings.NewReader(tt.script))
				if err != nil {
					t.Fatalf("failed to parse script: %v", err)
				}
				s.PlayScript(script)
			}
			var got []machine.Buttons
			for _, h := range tt.hands {
				s.Step(h)
				if tt.after != nil {
					tt.after(s)
				}
				got = append(got, s.ScriptButtons())
			}
			if !reflect.DeepEqual(tt.want, got) {
				t.Errorf("wrong script buttons\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestSessionScriptStepsLeft(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		loadState bool // PlayScript の前にステートを読み込むか
		script    string
		steps     int // PlayScript のあとに Step する回数
		want      int
	}{
		{name: "when script is played from power-on, return its length + 1", script: "2 A\n1 -\n", want: 4},
		{name: "when script is played after loading state, return its length", loadState: true, script: "2 A\n1 -\n", want: 3},
		{name: "when some steps are done, return the rest", script: "2 A\n1 -\n", steps: 2, want: 2},
		{name: "when script is used up, return 0", script: "2 A\n1 -\n", steps: 4, want: 0},
		{name: "when no script, return 0", want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := NewSession(&fakeMachine{}, testROM)
			if tt.loadState {
				data, err := s.SaveState()
				if err != nil {
					t.Fatalf("failed to save state: %v", err)
				}
				if err := s.LoadState(data); err != nil {
					t.Fatalf("failed to load state: %v", err)
				}
			}
			if tt.script != "" {
				script, err := ParseScript(strings.NewReader(tt.script))
				if err != nil {
					t.Fatalf("failed to parse script: %v", err)
				}
				s.PlayScript(script)
			}
			for range tt.steps {
				s.Step(0)
			}
			if got := s.ScriptStepsLeft(); got != tt.want {
				t.Errorf("wrong steps left\nwant:%d\ngot :%d", tt.want, got)
			}
		})
	}
}

func TestSessionStep(t *testing.T) {
	t.Parallel()

	a := buttons(machine.ButtonA)
	b := buttons(machine.ButtonB)
	start := buttons(machine.ButtonStart)

	tests := []struct {
		name        string
		stepFirst   bool   // スクリプトを再生する前に 1 回 Step するか（電源投入の直後でなくする）
		script      string // 空なら再生しない
		hands       []machine.Buttons
		wantInputs  []machine.Buttons // Step ごとに 1P に入った入力
		wantPlaying bool              // 最後の Step のあと
	}{
		{name: "when no script, use hand input", hands: []machine.Buttons{a, 0, b}, wantInputs: []machine.Buttons{a, 0, b}},
		{
			name:       "when script is playing, use script input and then hand input",
			stepFirst:  true,
			script:     "1 START\n2 -\n",
			hands:      []machine.Buttons{a, a, a, b},
			wantInputs: []machine.Buttons{start, 0, 0, b},
		},
		{
			// ハードは電源投入の最初のフレームでは入力を読まないので、スクリプトを 1 Step 遅らせる
			name:       "when script is played from power-on, start it from second step",
			script:     "1 START\n1 B\n",
			hands:      []machine.Buttons{a, a, a, a},
			wantInputs: []machine.Buttons{a, start, b, a},
		},
		{
			name:        "when script is not finished, keep playing",
			stepFirst:   true,
			script:      "3 START\n",
			hands:       []machine.Buttons{a, a},
			wantInputs:  []machine.Buttons{start, start},
			wantPlaying: true,
		},
		{name: "when script has 0 frames, use hand input", script: "0 START\n", hands: []machine.Buttons{a}, wantInputs: []machine.Buttons{a}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := &fakeMachine{}
			s := NewSession(m, testROM)
			if tt.stepFirst {
				s.Step(0)
			}
			if tt.script != "" {
				script, err := ParseScript(strings.NewReader(tt.script))
				if err != nil {
					t.Fatalf("failed to parse script: %v", err)
				}
				s.PlayScript(script)
			}
			var got []machine.Buttons
			for _, h := range tt.hands {
				s.Step(h)
				got = append(got, m.lastIn.Pads[0])
			}
			if !reflect.DeepEqual(tt.wantInputs, got) {
				t.Errorf("wrong inputs\nwant:%v\ngot :%v", tt.wantInputs, got)
			}
			if s.Playing() != tt.wantPlaying {
				t.Errorf("wrong playing\nwant:%v\ngot :%v", tt.wantPlaying, s.Playing())
			}
			wantFrames := len(tt.hands)
			if tt.stepFirst {
				wantFrames++
			}
			if s.Frames() != wantFrames {
				t.Errorf("wrong frames\nwant:%v\ngot :%v", wantFrames, s.Frames())
			}
		})
	}
}

func TestSessionState(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		data       func(t *testing.T) []byte
		wantFrames int // 読み込んだあとの Session.Frames
		wantErr    error
	}{
		{
			name: "when state of same ROM is loaded, restore machine and reset frames",
			data: func(t *testing.T) []byte {
				t.Helper()
				src := NewSession(&fakeMachine{}, testROM)
				src.Step(0)
				src.Step(0)
				data, err := src.SaveState()
				if err != nil {
					t.Fatalf("failed to save state: %v", err)
				}
				return data
			},
			wantFrames: 0,
		},
		{
			name: "when state of another ROM is loaded, fail and keep frames",
			data: func(t *testing.T) []byte {
				t.Helper()
				data, err := NewSession(&fakeMachine{}, []byte("other")).SaveState()
				if err != nil {
					t.Fatalf("failed to save state: %v", err)
				}
				return data
			},
			wantFrames: 1,
			wantErr:    machine.ErrStateForAnotherROM,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := &fakeMachine{}
			s := NewSession(m, testROM)
			s.Step(0)
			err := s.LoadState(tt.data(t))
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if s.Frames() != tt.wantFrames {
				t.Errorf("wrong frames\nwant:%v\ngot :%v", tt.wantFrames, s.Frames())
			}
			if err == nil && m.frames != 2 {
				t.Errorf("wrong machine frames\nwant:%v\ngot :%v", 2, m.frames)
			}
		})
	}
}

func TestSessionLoadStateWhilePlaying(t *testing.T) {
	t.Parallel()

	// 読み込みの直後は電源投入の直後ではないので、スクリプトは次の Step から効く。再生中に読み込んでも止まらない
	start := buttons(machine.ButtonStart)
	m := &fakeMachine{}
	s := NewSession(m, testROM)
	data, err := s.SaveState()
	if err != nil {
		t.Fatalf("failed to save state: %v", err)
	}
	if err := s.LoadState(data); err != nil {
		t.Fatalf("failed to load state: %v", err)
	}
	script, err := ParseScript(strings.NewReader("3 START\n"))
	if err != nil {
		t.Fatalf("failed to parse script: %v", err)
	}
	s.PlayScript(script)
	s.Step(0)
	if err := s.LoadState(data); err != nil {
		t.Fatalf("failed to load state: %v", err)
	}
	s.Step(0)
	if got := m.lastIn.Pads[0]; got != start || !s.Playing() {
		t.Errorf("wrong input after load\nwant:%v playing\ngot :%v playing=%v", start, got, s.Playing())
	}
}

// fakeProgram は決まった順にボタンを返し、使い切ったら end で終わるプログラムの自動操作スクリプト。
type fakeProgram struct {
	buttons []machine.Buttons
	end     ScriptEnd
	screens []bool // Next ごとに、画面を渡されたか
	pix     []byte // Next ごとの、渡された画面の最初の画素（*image.RGBA のとき）
	closed  int    // Close の回数
	// log が nil でなければ、最初の Next で logMsg を渡す（Lua の log の代わり）
	log    func(string)
	logMsg string
}

func (f *fakeProgram) Next(screen image.Image) (machine.Buttons, *ScriptEnd) {
	if f.log != nil && len(f.screens) == 0 {
		f.log(f.logMsg)
	}
	f.screens = append(f.screens, screen != nil)
	if img, ok := screen.(*image.RGBA); ok && img != nil {
		f.pix = append(f.pix, img.Pix[0])
	}
	if len(f.buttons) == 0 {
		end := f.end
		return 0, &end
	}
	b := f.buttons[0]
	f.buttons = f.buttons[1:]
	return b, nil
}

func (f *fakeProgram) Close() {
	f.closed++
}

func TestSessionProgram(t *testing.T) {
	t.Parallel()

	a := buttons(machine.ButtonA)
	b := buttons(machine.ButtonB)
	h := buttons(machine.ButtonSelect)
	stopped := ScriptEnd{Kind: ScriptStopped, Reason: "stop", Where: "play.lua:3"}

	tests := []struct {
		name        string
		stepFirst   bool // 再生する前に 1 回 Step するか（電源投入の直後でなくする）
		loadFirst   bool // 再生する前にステートを読み込むか
		program     []machine.Buttons
		end         ScriptEnd
		steps       int
		after       func(s *Session) // 最後の Step のあとに行うこと
		wantInputs  []machine.Buttons
		wantScreens []bool
		wantPlaying bool
		wantEnd     *ScriptEnd
		wantClosed  int
	}{
		{
			// 電源投入の直後は 1 Step 遅らせる。最初のボタンは画面の無いうちに決める
			name:        "when program is played from power-on, use its buttons from second step and end right after the last",
			program:     []machine.Buttons{a, b},
			end:         ScriptEnd{Kind: ScriptFinished},
			steps:       4,
			wantInputs:  []machine.Buttons{h, a, b, h},
			wantScreens: []bool{false, true, true},
			wantEnd:     &ScriptEnd{Kind: ScriptFinished},
			wantClosed:  1,
		},
		{
			name:        "when program is played after a step, see the screen from the first",
			stepFirst:   true,
			program:     []machine.Buttons{a},
			end:         stopped,
			steps:       2,
			wantInputs:  []machine.Buttons{a, h},
			wantScreens: []bool{true, true},
			wantEnd:     &stopped,
			wantClosed:  1,
		},
		{
			// 読み込んだ状態の画面はまだ描いていないので、読み込む前の画面を渡さない
			name:        "when program is played after loading state, see no screen at first",
			stepFirst:   true,
			loadFirst:   true,
			program:     []machine.Buttons{a},
			end:         ScriptEnd{Kind: ScriptFinished},
			steps:       1,
			wantInputs:  []machine.Buttons{a},
			wantScreens: []bool{false, true},
			wantEnd:     &ScriptEnd{Kind: ScriptFinished},
			wantClosed:  1,
		},
		{
			name:        "when program is not finished, keep playing",
			stepFirst:   true,
			program:     []machine.Buttons{a, a, a},
			steps:       2,
			wantInputs:  []machine.Buttons{a, a},
			wantScreens: []bool{true, true, true},
			wantPlaying: true,
		},
		{
			name:        "when program is stopped, cancel and close it",
			stepFirst:   true,
			program:     []machine.Buttons{a, a, a},
			steps:       1,
			after:       func(s *Session) { s.StopScript() },
			wantInputs:  []machine.Buttons{a},
			wantScreens: []bool{true, true},
			wantEnd:     &ScriptEnd{Kind: ScriptCanceled},
			wantClosed:  1,
		},
		{
			name:        "when program ends at once, use hand input",
			stepFirst:   true,
			end:         ScriptEnd{Kind: ScriptFinished},
			steps:       1,
			wantInputs:  []machine.Buttons{h},
			wantScreens: []bool{true},
			wantEnd:     &ScriptEnd{Kind: ScriptFinished},
			wantClosed:  1,
		},
		{
			name:        "when text script is played instead, close the program",
			stepFirst:   true,
			program:     []machine.Buttons{a, a, a},
			steps:       1,
			after:       func(s *Session) { script, _ := ParseScript(strings.NewReader("1 B\n")); s.PlayScript(script) },
			wantInputs:  []machine.Buttons{a},
			wantScreens: []bool{true, true},
			wantPlaying: true,
			wantClosed:  1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := &fakeMachine{}
			s := NewSession(m, testROM)
			if tt.stepFirst {
				s.Step(0)
			}
			if tt.loadFirst {
				data, err := s.SaveState()
				if err != nil {
					t.Fatal(err)
				}
				if err := s.LoadState(data); err != nil {
					t.Fatal(err)
				}
			}
			p := &fakeProgram{buttons: tt.program, end: tt.end}
			s.PlayProgram(p)
			var got []machine.Buttons
			for range tt.steps {
				s.Step(h)
				got = append(got, m.lastIn.Pads[0])
			}
			if tt.after != nil {
				tt.after(s)
			}
			if !reflect.DeepEqual(tt.wantInputs, got) {
				t.Errorf("wrong inputs\nwant:%v\ngot :%v", tt.wantInputs, got)
			}
			if !reflect.DeepEqual(tt.wantScreens, p.screens) {
				t.Errorf("wrong screens\nwant:%v\ngot :%v", tt.wantScreens, p.screens)
			}
			if s.Playing() != tt.wantPlaying {
				t.Errorf("wrong playing\nwant:%v\ngot :%v", tt.wantPlaying, s.Playing())
			}
			if !reflect.DeepEqual(tt.wantEnd, s.ScriptEnd()) {
				t.Errorf("wrong end\nwant:%#v\ngot :%#v", tt.wantEnd, s.ScriptEnd())
			}
			if p.closed != tt.wantClosed {
				t.Errorf("wrong close count\nwant:%v\ngot :%v", tt.wantClosed, p.closed)
			}
		})
	}
}

func TestSessionTextScriptEnd(t *testing.T) {
	t.Parallel()

	script, err := ParseScript(strings.NewReader("1 A\n"))
	if err != nil {
		t.Fatal(err)
	}
	s := NewSession(&fakeMachine{}, testROM)
	s.Step(0)
	s.PlayScript(script)
	if s.ScriptEnd() != nil {
		t.Errorf("wrong end while playing\nwant:<nil>\ngot :%#v", s.ScriptEnd())
	}
	s.Step(0)
	want := &ScriptEnd{Kind: ScriptFinished}
	if !reflect.DeepEqual(want, s.ScriptEnd()) {
		t.Errorf("wrong end\nwant:%#v\ngot :%#v", want, s.ScriptEnd())
	}
}
