package gb

import (
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// TestJoypadRead は、JOYP で選んだ側の押されているボタンが 0 で読めることを確かめる。
func TestJoypadRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		buttons machine.Buttons
		write   byte
		want    byte
	}{
		{name: "when buttons are selected and A is pressed, bit 0 is 0", buttons: buttons(machine.ButtonA), write: 0x10, want: 0xDE},
		{name: "when buttons are selected and START is pressed, bit 3 is 0", buttons: buttons(machine.ButtonStart), write: 0x10, want: 0xD7},
		{name: "when buttons are selected and SELECT and B are pressed, bits 2 and 1 are 0", buttons: buttons(machine.ButtonSelect, machine.ButtonB), write: 0x10, want: 0xD9},
		{name: "when d-pad is selected and right is pressed, bit 0 is 0", buttons: buttons(machine.ButtonRight), write: 0x20, want: 0xEE},
		{name: "when d-pad is selected and down is pressed, bit 3 is 0", buttons: buttons(machine.ButtonDown), write: 0x20, want: 0xE7},
		{name: "when d-pad is selected and left and up are pressed, bits 1 and 2 are 0", buttons: buttons(machine.ButtonLeft, machine.ButtonUp), write: 0x20, want: 0xE9},
		{name: "when d-pad is selected, buttons are not read", buttons: buttons(machine.ButtonA), write: 0x20, want: 0xEF},
		{name: "when buttons are selected, d-pad is not read", buttons: buttons(machine.ButtonRight), write: 0x10, want: 0xDF},
		{name: "when neither is selected, lower bits are $F", buttons: buttons(machine.ButtonA, machine.ButtonRight), write: 0x30, want: 0xFF},
		{name: "when both are selected, A or right makes bit 0 low", buttons: buttons(machine.ButtonRight), write: 0x00, want: 0xCE},
		{name: "when lower bits are written, they do not change", write: 0x1F, want: 0xDF},
		{name: "when X, Y, L and R are pressed, they are ignored", buttons: buttons(machine.ButtonX, machine.ButtonY, machine.ButtonL, machine.ButtonR), write: 0x00, want: 0xCF},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, modelDMG)
			b.joypad.setButtons(tt.buttons)
			b.write(joypAddr, tt.write)
			if got := b.read(joypAddr); got != tt.want {
				t.Errorf("wrong JOYP\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
		})
	}
}

// TestJoypadInterrupt は、JOYP の bit 0〜3 のどれかが 1 から 0 に変わったときだけジョイパッド割り込みを要求することを確かめる。
func TestJoypadInterrupt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		sel    byte
		before machine.Buttons
		after  machine.Buttons
		want   bool
	}{
		{name: "when selected button is pressed, interrupt is requested", sel: 0x10, after: buttons(machine.ButtonA), want: true},
		{name: "when unselected button is pressed, interrupt is not requested", sel: 0x20, after: buttons(machine.ButtonA), want: false},
		{name: "when button is released, interrupt is not requested", sel: 0x10, before: buttons(machine.ButtonA), want: false},
		{name: "when button is kept pressed, interrupt is not requested", sel: 0x10, before: buttons(machine.ButtonA), after: buttons(machine.ButtonA), want: false},
		{name: "when d-pad is selected and down is pressed, interrupt is requested", sel: 0x20, after: buttons(machine.ButtonDown), want: true},
		{
			name: "when both are selected and right is pressed while A is pressed, interrupt is not requested",
			sel:  0x00, before: buttons(machine.ButtonA), after: buttons(machine.ButtonA, machine.ButtonRight), want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, modelDMG)
			b.write(joypAddr, tt.sel)
			b.joypad.setButtons(tt.before)
			b.intr.flag = 0
			b.joypad.setButtons(tt.after)
			if got := b.intr.flag&intJoypad != 0; got != tt.want {
				t.Errorf("wrong joypad interrupt request\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestJoypadSelectInterrupt は、押したまま JOYP の選ぶ側を変えて bit 0〜3 が 0 になったときも割り込みを要求することを確かめる。
func TestJoypadSelectInterrupt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		sel  byte
		want bool
	}{
		{name: "when pressed button side is selected, interrupt is requested", sel: 0x10, want: true},
		{name: "when other side is selected, interrupt is not requested", sel: 0x20, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, modelDMG)
			b.write(joypAddr, 0x30)
			b.joypad.setButtons(buttons(machine.ButtonA))
			b.intr.flag = 0
			b.write(joypAddr, tt.sel)
			if got := b.intr.flag&intJoypad != 0; got != tt.want {
				t.Errorf("wrong joypad interrupt request\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestStop は、STOP で DIV が 0 になって止まり、選んでいる側のボタンが押されると CPU が続きを実行することを確かめる。
func TestStop(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		sel     byte
		press   machine.Buttons
		pad     int  // press を入れる Input.Pads の番号
		wantA   byte // A の値（STOP のあとの INC A を実行したら 1）
		wantDIV byte
	}{
		{name: "when no button is pressed, CPU stays stopped and DIV stays 0", sel: 0x10, wantA: 0, wantDIV: 0},
		{name: "when unselected button is pressed, CPU stays stopped", sel: 0x20, press: buttons(machine.ButtonA), wantA: 0, wantDIV: 0},
		{name: "when button is pressed on 2P, it is ignored and CPU stays stopped", sel: 0x10, pad: 1, press: buttons(machine.ButtonA), wantA: 0, wantDIV: 0},
		// ボタンを押したフレームの初めから 1 フレーム（17556 M サイクル）DIV が進む。DIV は 64 M サイクルで 1 進むので、17556 ÷ 64 = 274.3 → 274 mod 256 = $12
		{name: "when selected button is pressed, CPU continues and DIV counts again", sel: 0x10, press: buttons(machine.ButtonA), wantA: 1, wantDIV: 0x12},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			// $0100 から STOP（2 バイト）、INC A、JR -2（ここで回り続ける）
			rom := buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x00)
			copy(rom[0x0100:], []byte{0x10, 0x00, 0x3C, 0x18, 0xFE})
			m, err := Factory{}.New(rom, machine.Options{})
			if err != nil {
				t.Fatalf("failed to create GB: %v", err)
			}
			g := m.(*gb)
			g.bus.ppu.writeLCDC(0x00)
			g.bus.write(joypAddr, tt.sel)
			g.cpu.a = 0
			m.RunFrame(machine.Input{})
			var in machine.Input
			in.Pads[tt.pad] = tt.press
			m.RunFrame(in)
			if g.cpu.a != tt.wantA {
				t.Errorf("wrong A\nwant:%d\ngot :%d", tt.wantA, g.cpu.a)
			}
			if got := g.bus.read(divAddr); got != tt.wantDIV {
				t.Errorf("wrong DIV\nwant:%#02x\ngot :%#02x", tt.wantDIV, got)
			}
		})
	}
}

// TestStopTimerReload は、STOP で DIV を 0 にしたときに TIMA があふれたら、止まっていても TMA を入れて割り込みを要求することを確かめる。
func TestStopTimerReload(t *testing.T) {
	t.Parallel()

	b := newBus(&fakeCartridge{}, 0, modelDMG)
	b.timer.tac = 0x05       // 動かす・システムカウンタの bit 3
	b.timer.counter = 0x0002 // bit 1 が 1。0 にすると立ち下がりで TIMA が進む
	b.timer.tima, b.timer.tma = 0xFF, 0x42
	b.intr.flag = 0
	b.stop(false)
	b.tick()
	if b.timer.tima != 0x42 || b.intr.flag&intTimer == 0 {
		t.Errorf("wrong timer after STOP\nwant:TIMA=0x42, timer interrupt requested\ngot :TIMA=%#02x, IF=%#02x", b.timer.tima, b.intr.flag)
	}
	if b.timer.counter != 0 {
		t.Errorf("wrong system counter while stopped\nwant:0\ngot :%d", b.timer.counter)
	}
}

// buttons は bs を押した組を返す。
func buttons(bs ...machine.Button) machine.Buttons {
	var r machine.Buttons
	for _, b := range bs {
		r = r.With(b)
	}
	return r
}
