package gb

import "testing"

func TestNewCPU(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		checksum byte
		model    model
		// want は A F B C D E H L SP PC
		want [10]uint16
	}{
		{name: "when DMG and header checksum is $00, H and C are 0", checksum: 0x00, model: modelDMG, want: [10]uint16{0x01, uint16(flagZ), 0x00, 0x13, 0x00, 0xD8, 0x01, 0x4D, 0xFFFE, 0x0100}},
		{name: "when DMG and header checksum is not $00, H and C are 1", checksum: 0xE7, model: modelDMG, want: [10]uint16{0x01, uint16(flagZ | flagH | flagC), 0x00, 0x13, 0x00, 0xD8, 0x01, 0x4D, 0xFFFE, 0x0100}},
		{name: "when CGB, A is $11 regardless of header checksum", checksum: 0xE7, model: modelCGB, want: [10]uint16{0x11, uint16(flagZ), 0x00, 0x00, 0xFF, 0x56, 0x00, 0x0D, 0xFFFE, 0x0100}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newCPU(&recordingBus{}, tt.checksum, tt.model)
			got := [10]uint16{uint16(c.a), uint16(c.f), uint16(c.b), uint16(c.c), uint16(c.d), uint16(c.e), uint16(c.h), uint16(c.l), c.sp, c.pc}
			if got != tt.want {
				t.Errorf("wrong registers (A F B C D E H L SP PC)\nwant:%#v\ngot :%#v", tt.want, got)
			}
			if c.ime {
				t.Error("wrong IME, want 0 at $0100")
			}
		})
	}
}

// TestCPUSequence は、何命令かにまたがる振る舞い（EI の遅れ・止まる命令）を確かめる。
func TestCPUSequence(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		program []byte
		steps   int
		// wakeAt が 1 以上なら、wakeAt 回目の step の前に STOP を抜けさせる（ボタンが押されたことにする）
		wakeAt     int
		wantIME    bool
		wantPC     uint16
		wantCycles int // steps 回の step で進んだ M サイクル数
	}{
		{name: "when EI is followed by one instruction, IME becomes 1 after it", program: []byte{0xFB, 0x00}, steps: 2, wantIME: true, wantPC: 0x0002, wantCycles: 2},
		{name: "when only EI is executed, IME is still 0", program: []byte{0xFB, 0x00}, steps: 1, wantIME: false, wantPC: 0x0001, wantCycles: 1},
		{name: "when DI follows EI, IME stays 0", program: []byte{0xFB, 0xF3, 0x00}, steps: 3, wantIME: false, wantPC: 0x0003, wantCycles: 3},
		{name: "when EI follows EI, IME becomes 1 after second EI", program: []byte{0xFB, 0xFB, 0x00}, steps: 2, wantIME: true, wantPC: 0x0002, wantCycles: 2},
		{name: "when RETI is executed, IME becomes 1 at once", program: []byte{0xD9}, steps: 1, wantIME: true, wantPC: 0x0000, wantCycles: 4},
		{name: "when invalid opcode is executed, CPU stays there", program: []byte{0xD3, 0x00}, steps: 3, wantPC: 0x0001, wantCycles: 3},
		{name: "when HALT is executed, CPU stops", program: []byte{0x76, 0x00}, steps: 3, wantPC: 0x0001, wantCycles: 3},
		{name: "when STOP is executed, CPU skips second byte and stops", program: []byte{0x10, 0x00, 0x00}, steps: 3, wantPC: 0x0002, wantCycles: 4},
		{name: "when bus leaves STOP, CPU runs next instruction", program: []byte{0x10, 0x00, 0x00}, steps: 3, wakeAt: 3, wantPC: 0x0003, wantCycles: 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			bus := &recordingBus{}
			copy(bus.mem[:], tt.program)
			// RETI の戻り先（$0000）を SP の先に置く
			c := &cpu{sp: 0xC000, bus: bus}
			for i := range tt.steps {
				if i+1 == tt.wakeAt {
					bus.stopping = false
				}
				c.step()
			}
			if c.ime != tt.wantIME {
				t.Errorf("wrong IME\nwant:%v\ngot :%v", tt.wantIME, c.ime)
			}
			if c.pc != tt.wantPC {
				t.Errorf("wrong PC\nwant:%#04x\ngot :%#04x", tt.wantPC, c.pc)
			}
			if got := len(bus.cycles); got != tt.wantCycles {
				t.Errorf("wrong number of M cycles\nwant:%d\ngot :%d", tt.wantCycles, got)
			}
		})
	}
}

// TestCPUStop は、STOP がボタンと割り込みの状態で変わる動き（docs/spec/gb/cpu.md の STOP）を確かめる。
// プログラムは STOP（$10）の 2 バイト目に INC A（$3C）を置き、2 バイト目を実行したかを A で見る。
func TestCPUStop(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		held    bool // JOYP で選んでいるボタンが押されている
		pending bool // 割り込みが待っている（IME は 0）
		steps   int  // STOP のあとに、ボタンが押されたことにして（バスを止まっていない状態にして）から step を呼ぶ回数

		wantStop   bool // バスに止めさせた（DIV を 0 にした）
		wantHalted bool
		wantPC     uint16 // STOP を実行した直後の PC
		wantA      byte   // steps 回のあとの A
	}{
		{name: "when no button and no interrupt, STOP is 2 bytes and stops", wantStop: true, wantPC: 0x0002},
		{name: "when no button and interrupt pending, STOP is 1 byte and second byte runs after wake", pending: true, steps: 1, wantStop: true, wantPC: 0x0001, wantA: 1},
		{name: "when button held and no interrupt, STOP is 2 bytes and enters HALT without stopping", held: true, wantHalted: true, wantPC: 0x0002},
		{name: "when button held and interrupt pending, STOP is 1 byte and does nothing", held: true, pending: true, steps: 1, wantPC: 0x0001, wantA: 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			bus := &recordingBus{held: tt.held}
			copy(bus.mem[:], []byte{0x10, 0x3C, 0x00})
			if tt.pending {
				bus.ie, bus.ifl = intVBlank, intVBlank
			}
			c := &cpu{sp: 0xC000, bus: bus}
			c.step()
			if bus.stopping != tt.wantStop {
				t.Errorf("wrong bus stop\nwant:%v\ngot :%v", tt.wantStop, bus.stopping)
			}
			if c.halted != tt.wantHalted {
				t.Errorf("wrong halted\nwant:%v\ngot :%v", tt.wantHalted, c.halted)
			}
			if c.pc != tt.wantPC {
				t.Errorf("wrong PC\nwant:%#04x\ngot :%#04x", tt.wantPC, c.pc)
			}
			bus.stopping = false
			for range tt.steps {
				c.step()
			}
			if c.a != tt.wantA {
				t.Errorf("wrong A (whether second byte ran)\nwant:%d\ngot :%d", tt.wantA, c.a)
			}
		})
	}
}

// TestCPUInterrupt は割り込みの受け付けと、HALT から起きる処理・HALT のバグを確かめる。
func TestCPUInterrupt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		program []byte
		ime     bool
		ie, ifl byte
		// raiseAt が 1 以上なら、raiseAt 回目の step の前に IF に raise を立てる
		raiseAt int
		raise   byte
		steps   int

		wantPC     uint16
		wantIF     byte
		wantA      byte
		wantCycles int    // steps 回の step で進んだ M サイクル数
		wantReturn uint16 // wantPushed が true のとき、スタックに積まれた戻り先
		wantPushed bool
	}{
		{
			name:    "when IME is 1 and interrupt is pending, CPU jumps to vector in 5 M cycles",
			program: []byte{0x00}, ime: true, ie: intTimer, ifl: intTimer, steps: 1,
			wantPC: 0x0050, wantIF: 0, wantCycles: 5, wantReturn: 0x0000, wantPushed: true,
		},
		{
			name:    "when two interrupts are pending, VBlank is taken first and other stays requested",
			program: []byte{0x00}, ime: true, ie: intVBlank | intTimer, ifl: intVBlank | intTimer, steps: 1,
			wantPC: 0x0040, wantIF: intTimer, wantCycles: 5, wantReturn: 0x0000, wantPushed: true,
		},
		{
			name:    "when interrupt is requested but not enabled in IE, CPU does not jump",
			program: []byte{0x00}, ime: true, ie: intVBlank, ifl: intTimer, steps: 1,
			wantPC: 0x0001, wantIF: intTimer, wantCycles: 1,
		},
		{
			name:    "when IME is 0, CPU does not jump",
			program: []byte{0x00}, ie: intTimer, ifl: intTimer, steps: 1,
			wantPC: 0x0001, wantIF: intTimer, wantCycles: 1,
		},
		{
			name:    "when interrupt comes during HALT with IME 1, CPU wakes and jumps",
			program: []byte{0x76, 0x00}, ime: true, ie: intTimer, raiseAt: 3, raise: intTimer, steps: 3,
			wantPC: 0x0050, wantIF: 0, wantCycles: 1 + 1 + 5, wantReturn: 0x0001, wantPushed: true,
		},
		{
			name:    "when interrupt comes during HALT with IME 0, CPU wakes and runs next instruction",
			program: []byte{0x76, 0x3C}, ie: intTimer, raiseAt: 3, raise: intTimer, steps: 3,
			wantPC: 0x0002, wantIF: intTimer, wantA: 1, wantCycles: 1 + 1 + 1,
		},
		{
			name:    "when HALT is executed with IME 0 and interrupt pending, next byte is read twice",
			program: []byte{0x76, 0x3C, 0x00}, ie: intTimer, ifl: intTimer, steps: 3,
			wantPC: 0x0002, wantIF: intTimer, wantA: 2, wantCycles: 3,
		},
		{
			name:    "when HALT bug happens just after EI, interrupt returns to HALT",
			program: []byte{0xFB, 0x76, 0x00}, ie: intTimer, ifl: intTimer, steps: 3,
			wantPC: 0x0050, wantIF: 0, wantCycles: 1 + 1 + 5, wantReturn: 0x0001, wantPushed: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			bus := &recordingBus{ie: tt.ie, ifl: tt.ifl}
			copy(bus.mem[:], tt.program)
			c := &cpu{sp: 0xC000, ime: tt.ime, bus: bus}
			for i := 1; i <= tt.steps; i++ {
				if i == tt.raiseAt {
					bus.ifl |= tt.raise
				}
				c.step()
			}
			if c.pc != tt.wantPC {
				t.Errorf("wrong PC\nwant:%#04x\ngot :%#04x", tt.wantPC, c.pc)
			}
			if bus.ifl != tt.wantIF {
				t.Errorf("wrong IF\nwant:%#02x\ngot :%#02x", tt.wantIF, bus.ifl)
			}
			if c.a != tt.wantA {
				t.Errorf("wrong A\nwant:%#02x\ngot :%#02x", tt.wantA, c.a)
			}
			if got := len(bus.cycles); got != tt.wantCycles {
				t.Errorf("wrong number of M cycles\nwant:%d\ngot :%d", tt.wantCycles, got)
			}
			if !tt.wantPushed && c.sp != 0xC000 {
				t.Errorf("wrong SP, want nothing pushed\nwant:0xc000\ngot :%#04x", c.sp)
			}
			if tt.wantPushed {
				if c.ime {
					t.Error("wrong IME, want 0 after interrupt")
				}
				if got := uint16(bus.mem[0xBFFF])<<8 | uint16(bus.mem[0xBFFE]); c.sp != 0xBFFE || got != tt.wantReturn {
					t.Errorf("wrong return address on stack\nwant:%#04x (SP $BFFE)\ngot :%#04x (SP %#04x)", tt.wantReturn, got, c.sp)
				}
			}
		})
	}
}
