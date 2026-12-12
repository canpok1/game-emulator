package gb

import (
	"errors"
	"testing"
	"time"
)

func TestMBC3ROMBank(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		write    byte
		wantHigh int
	}{
		{name: "when bank 0 is selected, it is read as 1", write: 0, wantHigh: 1},
		{name: "when bank $20 is selected, it is really $20", write: 0x20, wantHigh: 0x20},
		{name: "when bank $7F is selected, it is $7F", write: 0x7F, wantHigh: 0x7F},
		{name: "when bit 7 is set, it is ignored", write: 0x85, wantHigh: 0x05},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newMBC3(bankedROM(128), &extRAM{}, false, false, nil)
			c.write(0x2000, tt.write)
			if got := readBank(c, 0x4000); got != tt.wantHigh {
				t.Errorf("wrong bank at $4000\nwant:%#x\ngot :%#x", tt.wantHigh, got)
			}
			if got := readBank(c, 0x0000); got != 0 {
				t.Errorf("wrong bank at $0000\nwant:0\ngot :%#x", got)
			}
		})
	}
}

// newTestMBC3 は RAM 32KB と時計を持つ電池付きの MBC3 を作り、RAM と時計を使えるようにする。now は .sav を戻すときの時刻。
func newTestMBC3(t *testing.T, now func() time.Time) *mbc3 {
	t.Helper()

	ram, err := newExtRAM(0x03, true, false)
	if err != nil {
		t.Fatalf("failed to create RAM: %v", err)
	}
	c := newMBC3(bankedROM(4), ram, true, true, now)
	c.write(0x0000, 0x0A)
	return c
}

func TestMBC3RAMAndClock(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		writes  []regWrite // $4000 などへの書き込みと、$A000 への書き込みを順に
		readSel byte       // 読む前に $4000 に書く値
		want    byte
	}{
		{name: "when RAM bank 2 is written and read, value is read back", writes: []regWrite{{0x4000, 2}, {0xA000, 0x5A}}, readSel: 2, want: 0x5A},
		{name: "when other RAM bank is read, value is not there", writes: []regWrite{{0x4000, 2}, {0xA000, 0x5A}}, readSel: 1, want: 0x00},
		{name: "when RTC hours is written, it is read back", writes: []regWrite{{0x4000, rtcHours}, {0xA000, 0x15}}, readSel: rtcHours, want: 0x15},
		{name: "when RTC seconds is written with high bits, only 6 bits are kept", writes: []regWrite{{0x4000, rtcSeconds}, {0xA000, 0xFF}}, readSel: rtcSeconds, want: 0x3F},
		{name: "when RTC day high is written, unused bits read 0", writes: []regWrite{{0x4000, rtcDayHigh}, {0xA000, 0xFF}}, readSel: rtcDayHigh, want: 0xC1},
		{name: "when $0D is selected, it reads open bus", readSel: 0x0D, want: openBus},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newTestMBC3(t, nil)
			for _, w := range tt.writes {
				c.write(w.addr, w.data)
			}
			c.write(0x4000, tt.readSel)
			if got := c.read(0xA000); got != tt.want {
				t.Errorf("wrong value\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
		})
	}
}

// TestRTCTick は、時計が 1 秒（rtcCyclesPerSecond M サイクル）ごとに進み、ラッチしたときだけ読む値が変わることを確かめる。
func TestRTCTick(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		start  [rtcRegisters]byte // S・M・H・DL・DH
		cycles int
		latch  bool
		want   [rtcRegisters]byte // ラッチした値
	}{
		{name: "when 1 second passes and clock is latched, seconds is 1", cycles: rtcCyclesPerSecond, latch: true, want: [rtcRegisters]byte{1, 0, 0, 0, 0}},
		{name: "when 1 second passes without latch, read value does not change", cycles: rtcCyclesPerSecond, want: [rtcRegisters]byte{}},
		{name: "when just under 1 second passes, seconds is 0", cycles: rtcCyclesPerSecond - 1, latch: true, want: [rtcRegisters]byte{}},
		{name: "when halt bit is set, clock does not move", start: [rtcRegisters]byte{0, 0, 0, 0, rtcHalt}, cycles: rtcCyclesPerSecond, latch: true, want: [rtcRegisters]byte{0, 0, 0, 0, rtcHalt}},
		{name: "when 23:59:59 on day 255 ticks, it becomes day 256", start: [rtcRegisters]byte{59, 59, 23, 255, 0}, cycles: rtcCyclesPerSecond, latch: true, want: [rtcRegisters]byte{0, 0, 0, 0, rtcDayBit8}},
		{name: "when day 511 ends, day is 0 and carry is set", start: [rtcRegisters]byte{59, 59, 23, 255, rtcDayBit8}, cycles: rtcCyclesPerSecond, latch: true, want: [rtcRegisters]byte{0, 0, 0, 0, rtcDayCarry}},
		{name: "when seconds is 63, it becomes 0 without carry", start: [rtcRegisters]byte{63, 5, 0, 0, 0}, cycles: rtcCyclesPerSecond, latch: true, want: [rtcRegisters]byte{0, 5, 0, 0, 0}},
		{name: "when seconds is 60, it becomes 61", start: [rtcRegisters]byte{60, 5, 0, 0, 0}, cycles: rtcCyclesPerSecond, latch: true, want: [rtcRegisters]byte{61, 5, 0, 0, 0}},
		{name: "when hours is 24 at 59:59, hours becomes 25", start: [rtcRegisters]byte{59, 59, 24, 0, 0}, cycles: rtcCyclesPerSecond, latch: true, want: [rtcRegisters]byte{0, 0, 25, 0, 0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := &rtc{}
			for i, v := range tt.start {
				r.write(rtcSeconds+i, v)
			}
			for range tt.cycles {
				r.tick()
			}
			if tt.latch {
				r.latch(0)
				r.latch(1)
			}
			if r.latched != tt.want {
				t.Errorf("wrong latched clock\nwant:%v\ngot :%v", tt.want, r.latched)
			}
		})
	}
}

// TestRTCSecondsWriteResetsSubSecond は、秒に書くと秒の中の進みが 0 に戻り、ほかのレジスタでは戻らないことを確かめる。
func TestRTCSecondsWriteResetsSubSecond(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		reg         int
		wantSeconds byte // 半秒進めて reg に書き、さらに半秒進めたあとの秒
	}{
		{name: "when seconds is written, next tick is 1 second later", reg: rtcSeconds, wantSeconds: 0},
		{name: "when minutes is written, next tick keeps its timing", reg: rtcMinutes, wantSeconds: 1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := &rtc{}
			for range rtcCyclesPerSecond / 2 {
				r.tick()
			}
			r.write(tt.reg, 0)
			for range rtcCyclesPerSecond / 2 {
				r.tick()
			}
			if r.regs[0] != tt.wantSeconds {
				t.Errorf("wrong seconds\nwant:%d\ngot :%d", tt.wantSeconds, r.regs[0])
			}
		})
	}
}

// TestMBC3Battery は、.sav に外部 RAM と時計を書き、戻すときに保存した時刻からのぶん時計を進めることを確かめる。
func TestMBC3Battery(t *testing.T) {
	t.Parallel()

	saved := time.Unix(1_800_000_000, 0)
	tests := []struct {
		name        string
		elapsed     time.Duration // 保存してから戻すまで（now が nil なら -1）
		halt        bool
		data        func(sav []byte) []byte // 戻す .sav を作る（nil なら保存したもの）
		wantErr     error
		wantMinutes byte
		wantHours   byte
	}{
		{name: "when restored 90 minutes later, clock is 90 minutes ahead", elapsed: 90 * time.Minute, wantMinutes: 30, wantHours: 1},
		{name: "when now is nil, clock is not moved", elapsed: -1},
		{name: "when clock is halted, it is not moved", elapsed: time.Hour, halt: true},
		{name: "when .sav has only RAM, it is accepted and clock is not changed", elapsed: time.Hour, data: func(sav []byte) []byte { return sav[:0x8000] }},
		{name: "when .sav size is wrong, return error", elapsed: time.Hour, data: func(sav []byte) []byte { return sav[:100] }, wantErr: errRTCSaveSize},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			src := newTestMBC3(t, func() time.Time { return saved })
			if tt.halt {
				src.write(0x4000, rtcDayHigh)
				src.write(0xA000, rtcHalt)
			}
			src.write(0x4000, 0)
			src.write(0xA000, 0x77)
			if !src.changed() {
				t.Fatalf("battery is not changed after write")
			}
			sav := src.snapshot()
			if len(sav) != 0x8000+rtcSaveSize || src.changed() {
				t.Fatalf("wrong snapshot; size: %d, changed: %v", len(sav), src.changed())
			}
			if tt.data != nil {
				sav = tt.data(sav)
			}

			var now func() time.Time
			if tt.elapsed >= 0 {
				now = func() time.Time { return saved.Add(tt.elapsed) }
			}
			dst := newTestMBC3(t, now)
			err := dst.restore(sav)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if err != nil {
				return
			}
			if got := dst.ram.data[0]; got != 0x77 {
				t.Errorf("wrong RAM\nwant:0x77\ngot :%#02x", got)
			}
			if dst.clock.regs[1] != tt.wantMinutes || dst.clock.regs[2] != tt.wantHours {
				t.Errorf("wrong clock\nwant:%02d:%02d\ngot :%02d:%02d", tt.wantHours, tt.wantMinutes, dst.clock.regs[2], dst.clock.regs[1])
			}
		})
	}
}

func TestNewCartridgeMBC3(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		cartType    byte
		ramCode     byte
		wantClock   bool
		wantBattery bool
		wantSave    int // 電池があるときの .sav の大きさ
	}{
		{name: "when MBC3+timer+battery, .sav is only clock", cartType: cartridgeMBC3TimerBattery, wantClock: true, wantBattery: true, wantSave: rtcSaveSize},
		{name: "when MBC3+timer+RAM+battery, .sav is RAM and clock", cartType: cartridgeMBC3TimerRAMBattery, ramCode: 0x03, wantClock: true, wantBattery: true, wantSave: 0x8000 + rtcSaveSize},
		{name: "when MBC3+RAM+battery, .sav is only RAM", cartType: cartridgeMBC3RAMBattery, ramCode: 0x02, wantBattery: true, wantSave: 0x2000},
		{name: "when MBC3+RAM, there is no battery", cartType: cartridgeMBC3RAM, ramCode: 0x02},
		{name: "when MBC3, there is no RAM, clock or battery", cartType: cartridgeMBC3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom := buildROM(t, 0x8000, tt.cartType, 0x00, 0x00)
			rom[headerRAMSize] = tt.ramCode
			rom[headerChecksum] = headerChecksumOf(rom)
			c, err := newCartridge(rom, nil)
			if err != nil {
				t.Fatalf("failed to create cartridge: %v", err)
			}
			m := c.(*mbc3)
			if got := m.clock != nil; got != tt.wantClock {
				t.Errorf("wrong clock\nwant:%v\ngot :%v", tt.wantClock, got)
			}
			b := c.battery()
			if got := b != nil; got != tt.wantBattery {
				t.Fatalf("wrong battery\nwant:%v\ngot :%v", tt.wantBattery, got)
			}
			if b != nil && len(b.snapshot()) != tt.wantSave {
				t.Errorf("wrong .sav size\nwant:%d\ngot :%d", tt.wantSave, len(b.snapshot()))
			}
		})
	}
}
