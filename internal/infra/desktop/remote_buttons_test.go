package desktop

import (
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// buttonsTick は 1 ティックのあいだのこと。frames はそのティックで進めたフレームごとに AI が入れていたボタン（ゲームを止めていれば空）、
// cur はティックの初めに AI が入れているボタン。
type buttonsTick struct {
	frames []machine.Buttons
	cur    machine.Buttons
}

func TestShownButtons(t *testing.T) {
	t.Parallel()

	a := machine.Buttons(machine.ButtonA)
	b := machine.Buttons(machine.ButtonB)
	up := machine.Buttons(machine.ButtonUp)
	tests := []struct {
		name      string
		ticks     []buttonsTick
		want      machine.Buttons
		wantCount int
		wantHeld  bool
	}{
		{name: "when nothing is pressed, show nothing", ticks: oneFrameTicks(0, 0), want: 0, wantCount: 0, wantHeld: false},
		{name: "when button is held, show it as held", ticks: oneFrameTicks(a, a), want: a, wantCount: 1, wantHeld: true},
		{
			name:      "when button was released shortly before, keep showing it as released",
			ticks:     append(repeatTicks(a, 6), repeatTicks(0, shownButtonsTicks-1)...),
			want:      a,
			wantCount: 1,
			wantHeld:  false,
		},
		{
			name:      "when button was released long enough ago, show nothing",
			ticks:     append(repeatTicks(a, 6), repeatTicks(0, shownButtonsTicks)...),
			want:      0,
			wantCount: 0,
			wantHeld:  false,
		},
		{name: "when same button is pressed again while shown, count up", ticks: oneFrameTicks(a, 0, 0, a, 0, a), want: a, wantCount: 3, wantHeld: true},
		{
			name:      "when same button is pressed again after it disappeared, count from one",
			ticks:     append(append(oneFrameTicks(a), repeatTicks(0, shownButtonsTicks)...), oneFrameTicks(a)...),
			want:      a,
			wantCount: 1,
			wantHeld:  true,
		},
		{name: "when other button is pressed, replace and count from one", ticks: oneFrameTicks(a, 0, a, 0, b), want: b, wantCount: 1, wantHeld: true},
		{name: "when button is added while holding, show both", ticks: oneFrameTicks(a, a|up), want: a | up, wantCount: 1, wantHeld: true},
		{name: "when one of held buttons is released, show the rest and count from one", ticks: oneFrameTicks(a|up, a), want: a, wantCount: 1, wantHeld: true},
		{
			name:      "when button is pressed for only one of two frames in a tick, show it as released",
			ticks:     []buttonsTick{{frames: []machine.Buttons{a, 0}, cur: 0}, {frames: []machine.Buttons{0, 0}, cur: 0}},
			want:      a,
			wantCount: 1,
			wantHeld:  false,
		},
		{
			name:      "when button is tapped twice within one tick, count both",
			ticks:     []buttonsTick{{frames: []machine.Buttons{a, 0, a, 0}, cur: 0}},
			want:      a,
			wantCount: 2,
			wantHeld:  false,
		},
		{
			name:      "when button is released while game is stopped, show it as released",
			ticks:     []buttonsTick{{frames: []machine.Buttons{a}, cur: a}, {cur: a}, {cur: 0}},
			want:      a,
			wantCount: 1,
			wantHeld:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// game.Update と同じく、ティックの初めに tick、フレームを進めるたびに observe を呼ぶ
			var s shownButtons
			for _, tk := range tt.ticks {
				s.tick(tk.cur)
				for _, bs := range tk.frames {
					s.observe(bs)
				}
			}
			if s.buttons != tt.want || s.count != tt.wantCount || s.held != tt.wantHeld {
				t.Errorf("wrong shown buttons\nwant:%#v, %v, %v\ngot :%#v, %v, %v", tt.want, tt.wantCount, tt.wantHeld, s.buttons, s.count, s.held)
			}
		})
	}
}

// oneFrameTicks は、ティックごとに 1 フレーム進め、そのあいだ AI が bs の順にボタンを入れ続けたティックを並べる。
func oneFrameTicks(bs ...machine.Buttons) []buttonsTick {
	ticks := make([]buttonsTick, len(bs))
	for i, b := range bs {
		// ティックの初めには、前のティックのボタンを入れている
		var cur machine.Buttons
		if i > 0 {
			cur = bs[i-1]
		}
		ticks[i] = buttonsTick{frames: []machine.Buttons{b}, cur: cur}
	}
	return ticks
}

// repeatTicks は oneFrameTicks で bs を n 回続ける。
func repeatTicks(bs machine.Buttons, n int) []buttonsTick {
	s := make([]machine.Buttons, n)
	for i := range s {
		s[i] = bs
	}
	return oneFrameTicks(s...)
}
