package gb

import (
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// speedSwitchProgram は、SPD の bit 0 に 1 を書いて STOP を実行し（$0100 から）、そのあと NOP を続けるプログラム。
var speedSwitchProgram = []byte{
	0x3E, 0x01, // LD A,$01
	0xE0, 0x4D, // LDH [SPD],A
	0x10, 0x00, // STOP
}

// newSpeedTestGB は、speedSwitchProgram を $0100 に置いた m の GB を作る。
func newSpeedTestGB(m model) *gb {
	cart := &fakeCartridge{}
	copy(cart.mem[0x0100:], speedSwitchProgram)
	return newGB(cart, 0, m, 0)
}

func TestSpeedSwitch(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		model      model // 0 なら白黒の GB
		steps      int   // CPU の step を呼ぶ回数（STOP までの 3 命令のあと）
		wantSPD    byte
		wantPC     uint16
		wantDIV    byte
		wantDouble bool
	}{
		{name: "when STOP runs after preparing, switch to double speed and reset DIV", model: modelCGB, steps: 0, wantSPD: 0xFE, wantPC: 0x0106, wantDIV: 0x00, wantDouble: true},
		{name: "when CPU waits after switching, DIV does not advance", model: modelCGB, steps: speedSwitchMCycles - 1, wantSPD: 0xFE, wantPC: 0x0106, wantDIV: 0x00, wantDouble: true},
		{name: "when wait is over, CPU runs next instruction", model: modelCGB, steps: speedSwitchMCycles + 1, wantSPD: 0xFE, wantPC: 0x0107, wantDIV: 0x00, wantDouble: true},
		{name: "when DMG runs STOP, it stops without switching", model: modelDMG, steps: 100, wantSPD: 0xFF, wantPC: 0x0106, wantDIV: 0x00},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newSpeedTestGB(tt.model)
			for range 3 + tt.steps {
				g.cpu.step()
			}
			if got := g.bus.read(spdAddr); got != tt.wantSPD {
				t.Errorf("wrong SPD\nwant:%#02x\ngot :%#02x", tt.wantSPD, got)
			}
			if g.cpu.pc != tt.wantPC {
				t.Errorf("wrong PC\nwant:%#04x\ngot :%#04x", tt.wantPC, g.cpu.pc)
			}
			if got := g.bus.read(divAddr); got != tt.wantDIV {
				t.Errorf("wrong DIV\nwant:%#02x\ngot :%#02x", tt.wantDIV, got)
			}
			if g.bus.cgb.doubleSpeed != tt.wantDouble {
				t.Errorf("wrong double speed\nwant:%v\ngot :%v", tt.wantDouble, g.bus.cgb.doubleSpeed)
			}
		})
	}
}

func TestSpeedSwitchBack(t *testing.T) {
	t.Parallel()

	// 倍速からもう一度切り替えると、ふつうの速さに戻る
	g := newGB(&fakeCartridge{}, 0, modelCGB, 0)
	for range 2 {
		g.bus.write(spdAddr, spdPrepare)
		g.bus.stop(false)
	}
	if got := g.bus.read(spdAddr); got != spdUnused {
		t.Errorf("wrong SPD\nwant:%#02x\ngot :%#02x", spdUnused, got)
	}
	if g.bus.cgb.doubleSpeed || g.bus.timer.doubleSpeed || g.bus.cgb.oddCycle {
		t.Errorf("wrong speed flags\nwant:false false false\ngot :%v %v %v", g.bus.cgb.doubleSpeed, g.bus.timer.doubleSpeed, g.bus.cgb.oddCycle)
	}
}

// TestSPDWrite は、SPD に書いた値と、そのあとの STOP の動きを確かめる。
func TestSPDWrite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		write       byte
		wantSPD     byte // STOP の前に読んだ値
		wantStopped bool // STOP で止まったか（止まらなければ速さを切り替えた）
	}{
		{name: "when bit 0 is written, SPD reads prepare bit", write: 0x01, wantSPD: 0x7F, wantStopped: false},
		{name: "when only bit 7 is written, it is ignored and STOP stops", write: 0x80, wantSPD: 0x7E, wantStopped: true},
		{name: "when not prepared, STOP stops like DMG", write: 0x00, wantSPD: 0x7E, wantStopped: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, modelCGB)
			b.write(spdAddr, tt.write)
			if got := b.read(spdAddr); got != tt.wantSPD {
				t.Errorf("wrong SPD\nwant:%#02x\ngot :%#02x", tt.wantSPD, got)
			}
			b.stop(false)
			if b.stopped != tt.wantStopped {
				t.Errorf("wrong stopped\nwant:%v\ngot :%v", tt.wantStopped, b.stopped)
			}
			if b.cgb.doubleSpeed == tt.wantStopped {
				t.Errorf("wrong double speed\nwant:%v\ngot :%v", !tt.wantStopped, b.cgb.doubleSpeed)
			}
		})
	}
}

// tickCountingCartridge は tick を呼ばれた回数を数える fakeCartridge。
type tickCountingCartridge struct {
	fakeCartridge
	ticks int
}

func (c *tickCountingCartridge) advance(cycles int) { c.ticks += cycles }

// TestDoubleSpeedTick は、倍速モードの 1 M サイクルで、画面・音・タイマーがどれだけ進むかを確かめる。
func TestDoubleSpeedTick(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		double       bool
		cycles       int
		wantDots     int // 画面が進むドット数
		wantCounter  int // システムカウンタが進む数
		wantRealTick int // 音とカートリッジの時計を進める回数（ふつうの速さの M サイクル数）
	}{
		{name: "when normal speed, 1 M cycle is 4 dots", cycles: 100, wantDots: 400, wantCounter: 100, wantRealTick: 100},
		{name: "when double speed, 1 M cycle is 2 dots", double: true, cycles: 100, wantDots: 200, wantCounter: 100, wantRealTick: 50},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cart := &tickCountingCartridge{}
			b := newBus(cart, 0, modelCGB)
			if tt.double {
				b.write(spdAddr, spdPrepare)
				b.stop(false)
				b.cgb.switchWait = 0
			}
			pos := func() int { return b.ppu.line*dotsPerLine + b.ppu.dot }
			dots, counter := pos(), int(b.timer.counter)
			for range tt.cycles {
				b.tick()
			}
			if got := (pos() - dots + dotsPerFrame) % dotsPerFrame; got != tt.wantDots {
				t.Errorf("wrong dots\nwant:%v\ngot :%v", tt.wantDots, got)
			}
			if got := int(b.timer.counter) - counter; got != tt.wantCounter {
				t.Errorf("wrong system counter\nwant:%v\ngot :%v", tt.wantCounter, got)
			}
			// 音はカートリッジの時計と同じ M サイクルで進める
			if cart.ticks != tt.wantRealTick {
				t.Errorf("wrong cartridge ticks\nwant:%v\ngot :%v", tt.wantRealTick, cart.ticks)
			}
		})
	}
}

// TestDoubleSpeedDIVAPU は、倍速モードでは DIV-APU が DIV の bit 5 で進む（どちらの速さでも 512 Hz）ことを確かめる。
func TestDoubleSpeedDIVAPU(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		double bool
		cycles int // 進める M サイクル数（システムカウンタを 0 から）
		want   int // DIV-APU が進んだ回数
	}{
		{name: "when normal speed, DIV-APU steps every 2048 M cycles", cycles: 4096, want: 2},
		{name: "when double speed, DIV-APU steps every 4096 M cycles", double: true, cycles: 4096, want: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			n := 0
			tm := timer{intr: &interrupts{}, divAPU: func() { n++ }, doubleSpeed: tt.double}
			for range tt.cycles {
				tm.tick()
			}
			if n != tt.want {
				t.Errorf("wrong DIV-APU steps\nwant:%v\ngot :%v", tt.want, n)
			}
		})
	}
}

// TestSpeedSwitchInterrupt は、割り込みが待っているときの速さの切り替え（CPU を止めない）と、
// 止まっているあいだに割り込みが待つようになると CPU が動き出すことを確かめる。
func TestSpeedSwitchInterrupt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		pendingAt int    // 1 以上なら、STOP のあと pendingAt 回目の step の前に割り込みを要求する（0 なら STOP の前から待っている）
		steps     int    // STOP のあとの step の回数
		wantPC    uint16 // speedSwitchProgram の STOP（$0104〜$0105）のあとの NOP を何個実行したか
	}{
		{name: "when interrupt is pending before STOP, CPU does not wait and STOP is 1 byte", pendingAt: 0, steps: 2, wantPC: 0x0107},
		{name: "when interrupt becomes pending while waiting, CPU stops waiting", pendingAt: 10, steps: 11, wantPC: 0x0107},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newSpeedTestGB(modelCGB)
			g.bus.intr.enable = intVBlank
			g.bus.intr.flag = 0 // 電源投入時の IF は VBlank が立っているので消す
			if tt.pendingAt == 0 {
				g.bus.intr.flag = intVBlank
			}
			for range 3 { // LD A・LDH・STOP
				g.cpu.step()
			}
			for i := range tt.steps {
				if i+1 == tt.pendingAt && g.cpu.pc != 0x0106 {
					t.Errorf("wrong PC before interrupt (CPU should be waiting)\nwant:0x0106\ngot :%#04x", g.cpu.pc)
				}
				if i+1 == tt.pendingAt {
					g.bus.intr.flag = intVBlank
				}
				g.cpu.step()
			}
			if !g.bus.cgb.doubleSpeed {
				t.Error("wrong speed\nwant:double\ngot :normal")
			}
			if g.bus.cgb.switchWait != 0 {
				t.Errorf("wrong switch wait\nwant:0\ngot :%v", g.bus.cgb.switchWait)
			}
			if g.cpu.pc != tt.wantPC {
				t.Errorf("wrong PC\nwant:%#04x\ngot :%#04x", tt.wantPC, g.cpu.pc)
			}
		})
	}
}

// TestStopButtonHeld は、選んでいるボタンが押されているときの STOP が、止まらずに HALT になり、DIV を 0 にせず、
// GBC でも速さを切り替えないことを、本物のバスで確かめる。
func TestStopButtonHeld(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		model model
	}{
		{name: "when DMG holds button, STOP enters HALT", model: modelDMG},
		{name: "when CGB holds button, STOP enters HALT without switching speed", model: modelCGB},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			m := tt.model
			g := newSpeedTestGB(m)
			g.bus.intr.enable, g.bus.intr.flag = 0, 0
			g.bus.write(joypAddr, joypSelectDpad) // ボタン（A・B など）の側を選ぶ
			g.bus.joypad.setButtons(machine.Buttons(0).With(machine.ButtonA))
			for range 3 { // LD A・LDH・STOP
				g.cpu.step()
			}
			if !g.cpu.halted || g.bus.stopped {
				t.Errorf("wrong state\nwant:halted, bus not stopped\ngot :halted=%v, bus stopped=%v", g.cpu.halted, g.bus.stopped)
			}
			if g.cpu.pc != 0x0106 {
				t.Errorf("wrong PC\nwant:0x0106\ngot :%#04x", g.cpu.pc)
			}
			if g.bus.timer.counter == 0 {
				t.Error("wrong system counter\nwant:not reset\ngot :0")
			}
			if g.bus.cgb.doubleSpeed || g.bus.cgb.switchWait != 0 || g.bus.cgb.prepare != (m == modelCGB) {
				t.Errorf("wrong speed\nwant:normal, no wait, prepare kept on CGB\ngot :double=%v, wait=%v, prepare=%v", g.bus.cgb.doubleSpeed, g.bus.cgb.switchWait, g.bus.cgb.prepare)
			}
		})
	}
}
