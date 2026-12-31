package gba

import "testing"

// TestWaitStates は、場所と WAITCNT ごとのサイクル数（docs/spec/gba/memory-map.md）を確かめる。
func TestWaitStates(t *testing.T) {
	t.Parallel()

	type cycles struct{ n16, s16, n32, s32 int64 }
	tests := []struct {
		name    string
		waitcnt uint16
		addr    uint32
		want    cycles
	}{
		{"when BIOS, 1 cycle", 0, 0x00000000, cycles{1, 1, 1, 1}},
		{"when IWRAM, 1 cycle", 0, 0x03000000, cycles{1, 1, 1, 1}},
		{"when I/O, 1 cycle", 0, 0x04000000, cycles{1, 1, 1, 1}},
		{"when OAM, 1 cycle", 0, 0x07000000, cycles{1, 1, 1, 1}},
		{"when EWRAM, 3 and 6 cycles", 0, 0x02000000, cycles{3, 3, 6, 6}},
		{"when palette, 1 and 2 cycles", 0, 0x05000000, cycles{1, 1, 2, 2}},
		{"when VRAM, 1 and 2 cycles", 0, 0x06000000, cycles{1, 1, 2, 2}},
		{"when nothing is mapped, 1 cycle", 0, 0x12000000, cycles{1, 1, 1, 1}},
		{"when ROM 0 at power on, waits 4 and 2", 0, 0x08000000, cycles{5, 3, 8, 6}},
		{"when ROM 1 at power on, waits 4 and 4", 0, 0x0A000000, cycles{5, 5, 10, 10}},
		{"when ROM 2 at power on, waits 4 and 8", 0, 0x0D000000, cycles{5, 9, 14, 18}},
		{"when SRAM at power on, waits 4", 0, 0x0E000000, cycles{5, 5, 5, 5}},
		{"when ROM 0 is set to 3 and 1, 4 and 2 cycles", 0x0014, 0x09000000, cycles{4, 2, 6, 4}},
		{"when ROM 1 is set to 2 and 1, 3 and 2 cycles", 0x00C0, 0x0A000000, cycles{3, 2, 5, 4}},
		{"when ROM 2 is set to 8 and 1, 9 and 2 cycles", 0x0700, 0x0C000000, cycles{9, 2, 11, 4}},
		{"when SRAM is set to 8, 9 cycles", 0x0003, 0x0F000000, cycles{9, 9, 9, 9}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			w := newWaitStates()
			w.setWAITCNT(tt.waitcnt)
			r := regionOf(tt.addr)
			got := cycles{w.n16[r], w.s16[r], w.n32[r], w.s32[r]}
			if got != tt.want {
				t.Errorf("wrong cycles\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}
