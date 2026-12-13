package emulator

import (
	"errors"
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
