package gb

import "testing"

func TestNewCPU(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		checksum byte
		wantF    byte
	}{
		{name: "when header checksum is $00, H and C are 0", checksum: 0x00, wantF: flagZ},
		{name: "when header checksum is not $00, H and C are 1", checksum: 0xE7, wantF: flagZ | flagH | flagC},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newCPU(&recordingBus{}, tt.checksum)
			got := [10]uint16{uint16(c.a), uint16(c.f), uint16(c.b), uint16(c.c), uint16(c.d), uint16(c.e), uint16(c.h), uint16(c.l), c.sp, c.pc}
			want := [10]uint16{0x01, uint16(tt.wantF), 0x00, 0x13, 0x00, 0xD8, 0x01, 0x4D, 0xFFFE, 0x0100}
			if got != want {
				t.Errorf("wrong registers (A F B C D E H L SP PC)\nwant:%#v\ngot :%#v", want, got)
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
		name       string
		program    []byte
		steps      int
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			bus := &recordingBus{}
			copy(bus.mem[:], tt.program)
			// RETI の戻り先（$0000）を SP の先に置く
			c := &cpu{sp: 0xC000, bus: bus}
			for range tt.steps {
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
