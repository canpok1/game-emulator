package gba

import "testing"

// タイマーのレジスタのアドレス（タイマー 0。次のタイマーは + 4）。
const (
	testTM0Count   = 0x04000100
	testTM0Control = 0x04000102
)

// TestTimer は、タイマー 0 と、それにつないだタイマー 1 の値と割り込みを確かめる。
func TestTimer(t *testing.T) {
	t.Parallel()

	type config struct{ reload, control uint32 }
	const enable, irq, cascade = timerEnable, timerIRQ, timerCascade
	tests := []struct {
		name       string
		timer0     config
		timer1     config
		cycles     int64
		wantCounts [2]uint32
		wantIF     uint32
	}{
		{"when disabled, stay", config{5, 0}, config{}, 100, [2]uint32{0, 0}, 0},
		{"when prescaler is 1, count every cycle", config{0, enable}, config{}, 100, [2]uint32{100, 0}, 0},
		{"when prescaler is 64, count every 64 cycles", config{0, enable | 1}, config{}, 639, [2]uint32{9, 0}, 0},
		{"when prescaler is 256, count every 256 cycles", config{0, enable | 2}, config{}, 2560, [2]uint32{10, 0}, 0},
		{"when prescaler is 1024, count every 1024 cycles", config{0, enable | 3}, config{}, 1024, [2]uint32{1, 0}, 0},
		{"when overflow, reload and continue", config{0xFFF0, enable}, config{}, 16 + 3, [2]uint32{0xFFF3, 0}, 0},
		{"when overflow with IRQ, request", config{0xFFF0, enable | irq}, config{}, 16, [2]uint32{0xFFF0, 0}, 1 << 3},
		{"when before overflow with IRQ, no request", config{0xFFF0, enable | irq}, config{}, 15, [2]uint32{0xFFFF, 0}, 0},
		{"when cascade, count overflows", config{0xFFF0, enable}, config{7, enable | cascade}, 16 * 5, [2]uint32{0xFFF0, 12}, 0},
		{"when cascade overflows with IRQ, request", config{0xFFF0, enable}, config{0xFFFF, enable | cascade | irq}, 16, [2]uint32{0xFFF0, 0xFFFF}, 1 << 4},
		{"when timer 0 sets cascade, ignore it", config{0, enable | cascade}, config{}, 100, [2]uint32{100, 0}, 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			// 32 ビットで書くと、入れ直す値と開始を同時に書ける
			b.write32(testTM0Count+4, tt.timer1.control<<16|tt.timer1.reload)
			b.write32(testTM0Count, tt.timer0.control<<16|tt.timer0.reload)
			b.advance(tt.cycles)

			got := [2]uint32{b.read16(testTM0Count), b.read16(testTM0Count + 4)}
			if got != tt.wantCounts {
				t.Errorf("wrong counts\nwant:%#x\ngot :%#x", tt.wantCounts, got)
			}
			if got := b.read16(0x04000202); got != tt.wantIF {
				t.Errorf("wrong IF\nwant:%#x\ngot :%#x", tt.wantIF, got)
			}
		})
	}
}

// TestTimerChain は、つないだタイマーが順にあふれるのと、最後のタイマー 3 があふれるのを確かめる。
func TestTimerChain(t *testing.T) {
	t.Parallel()

	const last = timerEnable | timerCascade | timerIRQ
	tests := []struct {
		name     string
		controls [timerCount]uint32
		reloads  [timerCount]uint32
		cycles   int64
		want     [timerCount]uint32
		wantIF   uint32
	}{
		{
			"when all overflow together, reload all", [timerCount]uint32{timerEnable, last, last, last},
			[timerCount]uint32{0xFFF0, 0xFFFF, 0xFFFF, 0xFFFF}, 16, [timerCount]uint32{0xFFF0, 0xFFFF, 0xFFFF, 0xFFFF}, 7 << 4,
		},
		{
			"when timer 1 needs 2 overflows, timer 2 counts half", [timerCount]uint32{timerEnable, last, last},
			[timerCount]uint32{0xFFF0, 0xFFFE, 0}, 16 * 6, [timerCount]uint32{0xFFF0, 0xFFFE, 3}, 1 << 4,
		},
		{
			"when timer 3 counts by itself, reload", [timerCount]uint32{3: timerEnable | timerIRQ},
			[timerCount]uint32{3: 0xFFF0}, 18, [timerCount]uint32{3: 0xFFF2}, 1 << 6,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			for i := timerCount - 1; i >= 0; i-- {
				b.write32(testTM0Count+uint32(i)*4, tt.controls[i]<<16|tt.reloads[i])
			}
			b.advance(tt.cycles)
			var got [timerCount]uint32
			for i := range got {
				got[i] = b.read16(testTM0Count + uint32(i)*4)
			}
			if got != tt.want {
				t.Errorf("wrong counts\nwant:%#x\ngot :%#x", tt.want, got)
			}
			if got := b.read16(0x04000202); got != tt.wantIF {
				t.Errorf("wrong IF\nwant:%#x\ngot :%#x", tt.wantIF, got)
			}
		})
	}
}

// TestTimerLateAccess は、CPU が命令の途中であふれる時刻を過ぎ、イベントの処理の前にレジスタを読み書きしても、あふれが消えないことを確かめる。
func TestTimerLateAccess(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		late   int64 // あふれてからのサイクル数
		access func(*bus)
		want   uint32
	}{
		{"when read, count from reload", 1, func(*bus) {}, 0xFFF1},
		{"when stop, keep count from reload", 1, func(b *bus) { b.write16(testTM0Control, 0) }, 0xFFF1},
		{"when 2 overflows are late, process both", 16 + 2, func(*bus) {}, 0xFFF2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newTestBus()
			b.write32(testTM0Count, (timerEnable|timerIRQ)<<16|0xFFF0)
			b.clk.now += 16 + tt.late
			tt.access(b)
			if got := b.read16(testTM0Count); got != tt.want {
				t.Errorf("wrong count\nwant:%#x\ngot :%#x", tt.want, got)
			}
			if got, want := b.read16(0x04000202), uint32(intTimer0); got != want {
				t.Errorf("wrong IF\nwant:%#x\ngot :%#x", want, got)
			}
		})
	}
}

// TestTimerReload は、動いているあいだに入れ直す値を書いても、次にあふれるまで変わらないことと、止めると値が残ることを確かめる。
func TestTimerReload(t *testing.T) {
	t.Parallel()

	b := newTestBus()
	b.write32(testTM0Count, timerEnable<<16|0xFFF0)
	b.advance(4)
	b.write16(testTM0Count, 0x1000)
	if got, want := b.read16(testTM0Count), uint32(0xFFF4); got != want {
		t.Errorf("wrong count after writing reload\nwant:%#x\ngot :%#x", want, got)
	}
	b.advance(12)
	if got, want := b.read16(testTM0Count), uint32(0x1000); got != want {
		t.Errorf("wrong count after overflow\nwant:%#x\ngot :%#x", want, got)
	}
	b.advance(5)
	b.write16(testTM0Control, 0)
	b.advance(100)
	if got, want := b.read16(testTM0Count), uint32(0x1005); got != want {
		t.Errorf("wrong count after stop\nwant:%#x\ngot :%#x", want, got)
	}
}
