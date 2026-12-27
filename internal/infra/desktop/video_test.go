package desktop

import (
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestRecordingLabel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		t    time.Duration
		want string
	}{
		{name: "when under a minute, show seconds with zero", t: 5*time.Second + 900*time.Millisecond, want: "● 録画中 0:05"},
		{name: "when over a minute, show minutes and seconds", t: 83 * time.Second, want: "● 録画中 1:23"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := recordingLabel(tt.t); got != tt.want {
				t.Errorf("wrong label\nwant:%q\ngot :%q", tt.want, got)
			}
		})
	}
}

func TestGameAIPanelState(t *testing.T) {
	t.Parallel()

	pressed := shownButtons{}
	pressed.observe(machine.Buttons(0).With(machine.ButtonA))
	tests := []struct {
		name    string
		thought string // 空なら AI を使わない
		buttons shownButtons
		want    aiPanelState
	}{
		{name: "when AI is not used, show nothing else", buttons: pressed},
		{
			name:    "when AI thinks and presses button, show both",
			thought: "right",
			buttons: pressed,
			want: aiPanelState{
				active: true, thought: "right",
				buttons: machine.Buttons(machine.ButtonA), held: machine.Buttons(machine.ButtonA), pressCount: 1,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := &game{app: emulator.NewApp(emulator.NewCatalog(), nil, emulator.AppOptions{Clock: SystemClock{}}), shownButtons: tt.buttons}
			if tt.thought != "" {
				g.app.Remote().SetThought(tt.thought)
			}
			if got := g.aiPanelState(); got != tt.want {
				t.Errorf("wrong state\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}
