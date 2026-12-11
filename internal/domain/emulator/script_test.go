package emulator

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func buttons(bs ...machine.Button) machine.Buttons {
	var b machine.Buttons
	for _, x := range bs {
		b = b.With(x)
	}
	return b
}

func TestParseScript(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		script    string
		wantSteps []scriptStep
		wantErr   error
	}{
		{
			name:      "when script has nes-go buttons and comments, read them",
			script:    "# header\n120 -\n2 START   # press\n\n60 right b\n",
			wantSteps: []scriptStep{{frames: 120}, {frames: 2, buttons: buttons(machine.ButtonStart)}, {frames: 60, buttons: buttons(machine.ButtonRight, machine.ButtonB)}},
		},
		{
			name:      "when script has all logical buttons, read them",
			script:    "1 A B X Y L R SELECT START UP DOWN LEFT RIGHT\n",
			wantSteps: []scriptStep{{frames: 1, buttons: machine.Buttons(0x0FFF)}},
		},
		{name: "when script is empty, have no steps", script: "", wantSteps: nil},
		{name: "when frames is 0, keep the step", script: "0 A\n", wantSteps: []scriptStep{{frames: 0, buttons: buttons(machine.ButtonA)}}},
		{name: "when frames is not a number, fail", script: "x A\n", wantErr: errScriptFormat},
		{name: "when frames is negative, fail", script: "-1 A\n", wantErr: errScriptFormat},
		{name: "when button is unknown, fail", script: "1 TURBO\n", wantErr: errScriptFormat},
		{name: "when - is mixed with buttons, fail", script: "1 - A\n", wantErr: errScriptFormat},
		{name: "when buttons are missing, fail", script: "120\n", wantErr: errScriptFormat},
		{name: "when frames is too large, fail", script: "2147483649 A\n", wantErr: errScriptFormat},
		{name: "when frames is at the limit, read it", script: "2147483648 A\n", wantSteps: []scriptStep{{frames: 1 << 31, buttons: buttons(machine.ButtonA)}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, err := ParseScript(strings.NewReader(tt.script))
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if err != nil {
				return
			}
			if !reflect.DeepEqual(tt.wantSteps, s.steps) {
				t.Errorf("wrong steps\nwant:%#v\ngot :%#v", tt.wantSteps, s.steps)
			}
		})
	}
}

func TestScriptButtonsAt(t *testing.T) {
	t.Parallel()

	s, err := ParseScript(strings.NewReader("2 A\n0 B\n1 -\n3 START\n"))
	if err != nil {
		t.Fatalf("failed to parse script: %v", err)
	}
	if got := s.TotalFrames(); got != 6 {
		t.Errorf("wrong total frames\nwant:%v\ngot :%v", 6, got)
	}

	tests := []struct {
		name   string
		frame  int
		want   machine.Buttons
		wantOK bool
	}{
		{name: "when frame is negative, be outside", frame: -1, wantOK: false},
		{name: "when frame is first, return first step", frame: 0, want: buttons(machine.ButtonA), wantOK: true},
		{name: "when frame is end of first step, return first step", frame: 1, want: buttons(machine.ButtonA), wantOK: true},
		{name: "when step has 0 frames, skip it", frame: 2, want: 0, wantOK: true},
		{name: "when frame is last, return last step", frame: 5, want: buttons(machine.ButtonStart), wantOK: true},
		{name: "when frame is after script, be outside", frame: 6, wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := s.ButtonsAt(tt.frame)
			if got != tt.want || ok != tt.wantOK {
				t.Errorf("wrong buttons\nwant:%v %v\ngot :%v %v", tt.want, tt.wantOK, got, ok)
			}
		})
	}
}
