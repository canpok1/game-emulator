package gb

import "testing"

// timerOp はタイマーのテストの 1 手。addr が 0 なら 1 M サイクル進め（tick）、それ以外は addr に val を書く。
// 書き込みは CPU と同じく、その M サイクルの tick のあとに行う（gb.write）。
type timerOp struct {
	addr uint16
	val  byte
}

// tickOp は 1 M サイクル進める手。
var tickOp = timerOp{}

func TestTimer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name               string
		counter            uint16
		tima, tma, tac     byte
		ops                []timerOp
		wantTIMA           byte
		wantTimerInterrupt bool
	}{
		{
			name: "when bit 1 of counter falls with TAC $05, TIMA increments",
			tac:  0x05, counter: 0x0003,
			ops:      []timerOp{tickOp},
			wantTIMA: 1,
		},
		{
			name: "when bit 7 of counter falls with TAC $04, TIMA increments",
			tac:  0x04, counter: 0x00FF,
			ops:      []timerOp{tickOp},
			wantTIMA: 1,
		},
		{
			name: "when bit 3 of counter falls with TAC $06, TIMA increments",
			tac:  0x06, counter: 0x000F,
			ops:      []timerOp{tickOp},
			wantTIMA: 1,
		},
		{
			name: "when bit 5 of counter falls with TAC $07, TIMA increments",
			tac:  0x07, counter: 0x003F,
			ops:      []timerOp{tickOp},
			wantTIMA: 1,
		},
		{
			name: "when bit 1 falls but TAC selects bit 3, TIMA does not increment",
			tac:  0x06, counter: 0x0003,
			ops:      []timerOp{tickOp},
			wantTIMA: 0,
		},
		{
			name: "when timer is disabled, TIMA does not increment",
			tac:  0x01, counter: 0x0003,
			ops:      []timerOp{tickOp},
			wantTIMA: 0,
		},
		{
			name: "when DIV is written while selected bit is 1, TIMA increments",
			tac:  0x05, counter: 0x0002,
			ops:      []timerOp{{divAddr, 0x00}},
			wantTIMA: 1,
		},
		{
			name: "when DIV is written while selected bit is 0, TIMA does not increment",
			tac:  0x05, counter: 0x0001,
			ops:      []timerOp{{divAddr, 0x00}},
			wantTIMA: 0,
		},
		{
			name: "when TAC changes from bit 1 selected (1) to bit 3 selected (0), TIMA increments",
			tac:  0x05, counter: 0x3FF2,
			ops:      []timerOp{{tacAddr, 0x06}},
			wantTIMA: 1,
		},
		{
			name: "when TAC changes from bit 1 selected (1) to bit 7 selected (1), TIMA does not increment",
			tac:  0x05, counter: 0x3FF2,
			ops:      []timerOp{{tacAddr, 0x04}},
			wantTIMA: 0,
		},
		{
			name: "when timer is disabled while selected bit is 1, TIMA increments",
			tac:  0x05, counter: 0x0002,
			ops:      []timerOp{{tacAddr, 0x01}},
			wantTIMA: 1,
		},
		{
			name: "when TIMA overflows, it stays $00 for that M cycle",
			tac:  0x05, counter: 0x0003, tima: 0xFF, tma: 0x80,
			ops:      []timerOp{tickOp},
			wantTIMA: 0x00,
		},
		{
			name: "when M cycle after overflow passes, TIMA becomes TMA and timer interrupt is requested",
			tac:  0x05, counter: 0x0003, tima: 0xFF, tma: 0x80,
			ops:                []timerOp{tickOp, tickOp},
			wantTIMA:           0x80,
			wantTimerInterrupt: true,
		},
		{
			name: "when TIMA is written in overflow M cycle, reload and interrupt are cancelled",
			tac:  0x05, counter: 0x0003, tima: 0xFF, tma: 0x80,
			ops:      []timerOp{tickOp, {timaAddr, 0x12}, tickOp},
			wantTIMA: 0x12,
		},
		{
			name: "when TIMA is written in reload M cycle, write is ignored",
			tac:  0x05, counter: 0x0003, tima: 0xFF, tma: 0x80,
			ops:                []timerOp{tickOp, tickOp, {timaAddr, 0x12}},
			wantTIMA:           0x80,
			wantTimerInterrupt: true,
		},
		{
			name: "when TMA is written in reload M cycle, new value goes to TIMA too",
			tac:  0x05, counter: 0x0003, tima: 0xFF, tma: 0x80,
			ops:                []timerOp{tickOp, tickOp, {tmaAddr, 0x34}},
			wantTIMA:           0x34,
			wantTimerInterrupt: true,
		},
		{
			name: "when TIMA is written after reload M cycle, write takes effect",
			tac:  0x05, counter: 0x0003, tima: 0xFF, tma: 0x80,
			ops:                []timerOp{tickOp, tickOp, tickOp, {timaAddr, 0x12}},
			wantTIMA:           0x12,
			wantTimerInterrupt: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			intr := &interrupts{}
			tm := &timer{counter: tt.counter, tima: tt.tima, tma: tt.tma, tac: tt.tac, intr: intr}
			for _, op := range tt.ops {
				if op == tickOp {
					tm.tick()
					continue
				}
				tm.write(op.addr, op.val)
			}
			if tm.tima != tt.wantTIMA {
				t.Errorf("wrong TIMA\nwant:%#02x\ngot :%#02x", tt.wantTIMA, tm.tima)
			}
			if got := intr.flag&intTimer != 0; got != tt.wantTimerInterrupt {
				t.Errorf("wrong timer interrupt request\nwant:%v\ngot :%v", tt.wantTimerInterrupt, got)
			}
		})
	}
}

func TestTimerRead(t *testing.T) {
	t.Parallel()

	tm := &timer{counter: 0x2AF2, tima: 0x12, tma: 0x34, tac: 0x05}
	tests := []struct {
		name string
		addr uint16
		want byte
	}{
		{name: "when DIV is read, upper 8 bits of system counter are returned", addr: divAddr, want: 0xAB},
		{name: "when TIMA is read, its value is returned", addr: timaAddr, want: 0x12},
		{name: "when TMA is read, its value is returned", addr: tmaAddr, want: 0x34},
		{name: "when TAC is read, unused bits are 1", addr: tacAddr, want: 0xFD},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tm.read(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
		})
	}
}
