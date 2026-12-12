package gb

import "testing"

func TestSerial(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		sb, sc   byte
		edges    int // シリアルのクロックの元のビットが 1 から 0 になる回数（2 回で 1 ビット）
		wantSB   byte
		wantSC   byte // 読んだ値
		wantIntr bool
	}{
		{name: "when nothing is written, read power-on values", sb: 0x00, sc: 0x00, wantSB: 0x00, wantSC: 0x7E},
		{name: "when internal clock transfer runs 4 bits, shift in 1s", sb: 0x00, sc: 0x81, edges: 8, wantSB: 0x0F, wantSC: 0xFF},
		{name: "when internal clock transfer runs 8 bits, finish with interrupt", sb: 0x55, sc: 0x81, edges: 16, wantSB: 0xFF, wantSC: 0x7F, wantIntr: true},
		{name: "when external clock, transfer does not progress", sb: 0x55, sc: 0x80, edges: 32, wantSB: 0x55, wantSC: 0xFE},
		{name: "when transfer is not requested, do nothing", sb: 0x55, sc: 0x01, edges: 32, wantSB: 0x55, wantSC: 0x7F},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var intr interrupts
			s := serial{clock: false, intr: &intr}
			s.write(sbAddr, tt.sb)
			s.write(scAddr, tt.sc)
			for range tt.edges {
				s.edge()
			}
			sb, sc := s.read(sbAddr), s.read(scAddr)
			if gotIntr := intr.flag&intSerial != 0; sb != tt.wantSB || sc != tt.wantSC || gotIntr != tt.wantIntr {
				t.Errorf("wrong serial\nwant:SB $%02X, SC $%02X, interrupt %v\ngot :SB $%02X, SC $%02X, interrupt %v", tt.wantSB, tt.wantSC, tt.wantIntr, sb, sc, gotIntr)
			}
		})
	}
}

func TestSerialFromTimer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		mCycles int
		wantSC  byte
	}{
		// 1 ビットは 128 M サイクル。8 ビットは 1024 M サイクルで、電源投入時の位置によってはそれより 128 M サイクルまで長い
		{name: "when 896 M cycles pass, transfer is still running", mCycles: 896, wantSC: 0xFF},
		{name: "when 1152 M cycles pass, transfer has finished", mCycles: 1152, wantSC: 0x7F},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0)
			b.write(scAddr, 0x81)
			for range tt.mCycles {
				b.tick()
			}
			if got := b.read(scAddr); got != tt.wantSC {
				t.Errorf("wrong SC\nwant:$%02X\ngot :$%02X", tt.wantSC, got)
			}
		})
	}
}
