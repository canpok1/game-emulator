package gb

import "testing"

func TestSerial(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		sb, sc   byte
		edges    int // serial.edge を呼ぶ回数（serialEdgeBit が 1 から 0 になる回数。2 回で 1 ビット）
		wantSB   byte
		wantSC   byte // 読んだ値
		wantIntr bool
	}{
		{name: "when SC is $00, unused bits read as 1", sb: 0x00, sc: 0x00, wantSB: 0x00, wantSC: 0x7E},
		{name: "when internal clock transfer runs 4 bits, shift in 1s", sb: 0x00, sc: 0x81, edges: 8, wantSB: 0x0F, wantSC: 0xFF},
		{name: "when internal clock transfer runs 8 bits, finish with interrupt", sb: 0x55, sc: 0x81, edges: 16, wantSB: 0xFF, wantSC: 0x7F, wantIntr: true},
		{name: "when external clock, transfer does not progress", sb: 0x55, sc: 0x80, edges: 32, wantSB: 0x55, wantSC: 0xFE},
		{name: "when transfer is not requested, do nothing", sb: 0x55, sc: 0x01, edges: 32, wantSB: 0x55, wantSC: 0x7F},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var intr interrupts
			s := serial{clockHigh: false, intr: &intr}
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
		model   model // 0 なら白黒の GB
		sc      byte  // SC に書く値
		mCycles int
		wantSC  byte
	}{
		// 1 ビットは 128 M サイクル。8 ビットは 1024 M サイクルで、電源投入時の位置によってはそれより 128 M サイクルまで長い
		{name: "when 896 M cycles pass, transfer is still running", sc: 0x81, mCycles: 896, wantSC: 0xFF},
		{name: "when 1152 M cycles pass, transfer has finished", sc: 0x81, mCycles: 1152, wantSC: 0x7F},
		{name: "when DMG selects fast clock, ignore it", sc: 0x83, mCycles: 896, wantSC: 0xFF},
		{name: "when GBC selects slow clock, transfer is still running after 896 M cycles", model: modelCGB, sc: 0x81, mCycles: 896, wantSC: 0xFD},
		// 速いクロックは 1 ビット 4 M サイクル。8 ビットは 32 M サイクルで、始める位置によってはそれより 4 M サイクルまで長い
		{name: "when GBC fast clock runs 28 M cycles, transfer is still running", model: modelCGB, sc: 0x83, mCycles: 28, wantSC: 0xFF},
		{name: "when GBC fast clock runs 36 M cycles, transfer has finished", model: modelCGB, sc: 0x83, mCycles: 36, wantSC: 0x7F},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, tt.model)
			b.write(scAddr, tt.sc)
			for range tt.mCycles {
				b.tick()
			}
			if got := b.read(scAddr); got != tt.wantSC {
				t.Errorf("wrong SC\nwant:$%02X\ngot :$%02X", tt.wantSC, got)
			}
		})
	}
}

func TestSerialRestart(t *testing.T) {
	t.Parallel()

	var intr interrupts
	s := serial{intr: &intr}
	s.write(scAddr, 0x81)
	for range 8 { // 4 ビット送る
		s.edge()
	}
	s.write(scAddr, 0x01) // やめる
	s.write(sbAddr, 0x00)
	s.write(scAddr, 0x81) // 始め直す
	for range 8 {
		s.edge()
	}
	if sb, sc := s.read(sbAddr), s.read(scAddr); sb != 0x0F || sc != 0xFF || intr.flag&intSerial != 0 {
		t.Errorf("wrong serial after restart\nwant:SB $0F, SC $FF, no interrupt\ngot :SB $%02X, SC $%02X, interrupt %v", sb, sc, intr.flag&intSerial != 0)
	}
}

func TestSerialBus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		write *apuWrite // 書く値（nil なら書かない）
		addr  uint16
		want  byte
	}{
		{name: "when power on, SB reads $00", addr: sbAddr, want: 0x00},
		{name: "when power on, SC reads $7E", addr: scAddr, want: 0x7E},
		{name: "when SB is written through bus, read it back", write: &apuWrite{sbAddr, 0x5A}, addr: sbAddr, want: 0x5A},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, modelDMG)
			if tt.write != nil {
				b.write(tt.write.addr, tt.write.v)
			}
			if got := b.read(tt.addr); got != tt.want {
				t.Errorf("wrong value of $%04X\nwant:$%02X\ngot :$%02X", tt.addr, tt.want, got)
			}
		})
	}
}

func TestSerialEdgeFromDIVWrite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		counter   uint16
		wantFlips int
	}{
		{name: "when writing DIV with bit 5 set, flip the clock", counter: 0x0020, wantFlips: 1},
		{name: "when writing DIV with bit 5 clear, do not flip", counter: 0x0010, wantFlips: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			flips := 0
			tm := timer{counter: tt.counter, intr: &interrupts{}, serialEdge: func() { flips++ }}
			tm.write(divAddr, 0)
			if flips != tt.wantFlips {
				t.Errorf("wrong number of serial edges\nwant:%d\ngot :%d", tt.wantFlips, flips)
			}
		})
	}
}
