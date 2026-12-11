package emulator

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestSessionStep(t *testing.T) {
	t.Parallel()

	a := buttons(machine.ButtonA)
	b := buttons(machine.ButtonB)
	start := buttons(machine.ButtonStart)

	tests := []struct {
		name        string
		script      string // 空なら再生しない
		hands       []machine.Buttons
		wantInputs  []machine.Buttons // Step ごとに 1P に入った入力
		wantPlaying bool              // 最後の Step のあと
	}{
		{name: "when no script, use hand input", hands: []machine.Buttons{a, 0, b}, wantInputs: []machine.Buttons{a, 0, b}},
		{
			name:       "when script is playing, use script input and then hand input",
			script:     "1 START\n2 -\n",
			hands:      []machine.Buttons{a, a, a, b},
			wantInputs: []machine.Buttons{start, 0, 0, b},
		},
		{
			name:        "when script is not finished, keep playing",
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
			if s.Frames() != len(tt.hands) {
				t.Errorf("wrong frames\nwant:%v\ngot :%v", len(tt.hands), s.Frames())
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
