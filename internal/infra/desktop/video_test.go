package desktop

import (
	"image"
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

func TestVideoPanelCacheNeedsRender(t *testing.T) {
	t.Parallel()

	old, changed := aiPanelState{active: true, thought: "a"}, aiPanelState{active: true, thought: "b"}
	drawn := image.NewRGBA(image.Rect(0, 0, 4, 2))
	tests := []struct {
		name      string
		cache     videoPanelCache
		w         int
		state     aiPanelState
		want      bool
		wantState aiPanelState
	}{
		{name: "when nothing is drawn yet, render", w: 4, state: old, want: true, wantState: old},
		{name: "when content is same on next tick, reuse panel", cache: videoPanelCache{pixels: drawn, state: old}, w: 4, state: old, wantState: old},
		{name: "when content changed on next tick, render", cache: videoPanelCache{pixels: drawn, state: old}, w: 4, state: changed, want: true, wantState: changed},
		{name: "when content changed in same tick, reuse panel", cache: videoPanelCache{pixels: drawn, state: old, fresh: true}, w: 4, state: changed, wantState: old},
		{name: "when size changed in same tick, render", cache: videoPanelCache{pixels: drawn, state: old, fresh: true}, w: 5, state: old, want: true, wantState: old},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			v := tt.cache
			if got := v.needsRender(tt.w, 2, func() aiPanelState { return tt.state }); got != tt.want {
				t.Errorf("wrong render\nwant:%v\ngot :%v", tt.want, got)
			}
			if v.state != tt.wantState || !v.fresh {
				t.Errorf("wrong cache\nwant:%#v, fresh true\ngot :%#v, fresh %v", tt.wantState, v.state, v.fresh)
			}
		})
	}
}

func TestPanelScriptStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		st   emulator.RemoteScriptStatus
		want emulator.RemoteScriptStatus
	}{
		{
			name: "when elapsed has fraction, cut it to seconds",
			st:   emulator.RemoteScriptStatus{Name: "a", Elapsed: 1999 * time.Millisecond, Total: 3 * time.Second},
			want: emulator.RemoteScriptStatus{Name: "a", Elapsed: time.Second, Total: 3 * time.Second},
		},
		{
			name: "when total is under a second, keep it",
			st:   emulator.RemoteScriptStatus{Elapsed: 100 * time.Millisecond, Total: 500 * time.Millisecond},
			want: emulator.RemoteScriptStatus{Total: 500 * time.Millisecond},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := panelScriptStatus(tt.st); got != tt.want {
				t.Errorf("wrong status\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}
