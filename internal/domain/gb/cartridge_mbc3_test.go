package gb

import (
	"errors"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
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
				r.tick(1)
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
				r.tick(1)
			}
			r.write(tt.reg, 0)
			for range rtcCyclesPerSecond / 2 {
				r.tick(1)
			}
			if r.regs[0] != tt.wantSeconds {
				t.Errorf("wrong seconds\nwant:%d\ngot :%d", tt.wantSeconds, r.regs[0])
			}
		})
	}
}

// TestMBC3Battery は、.sav に外部 RAM と時計を書き、戻すときに保存した時刻からのぶん時計を進めることを確かめる。
// 保存する時計は 1 日目 10:20:30（ラッチした値も同じ）。
func TestMBC3Battery(t *testing.T) {
	t.Parallel()

	saved := time.Unix(1_800_000_000, 0)
	tests := []struct {
		name        string
		nilNow      bool          // 戻すときの now を nil にする
		elapsed     time.Duration // 保存してから戻すまで
		halt        bool
		data        func(sav []byte) []byte // 戻す .sav を作る（nil なら保存したもの）
		wantErr     error
		wantClock   [rtcRegisters]byte // 戻したあとのいまの値（S・M・H・DL・DH）
		wantLatched [rtcRegisters]byte
	}{
		{name: "when restored 90 minutes later, clock is 90 minutes ahead", elapsed: 90 * time.Minute, wantClock: [rtcRegisters]byte{30, 50, 11, 1, 0}, wantLatched: [rtcRegisters]byte{30, 20, 10, 1, 0}},
		{name: "when restored 3 days later, day is 4", elapsed: 72 * time.Hour, wantClock: [rtcRegisters]byte{30, 20, 10, 4, 0}, wantLatched: [rtcRegisters]byte{30, 20, 10, 1, 0}},
		{
			name: "when restored 600 days later, day wraps and carry is set", elapsed: 600 * 24 * time.Hour,
			wantClock: [rtcRegisters]byte{30, 20, 10, 89, rtcDayCarry}, wantLatched: [rtcRegisters]byte{30, 20, 10, 1, 0},
		},
		{name: "when now is nil, clock is not moved", nilNow: true, wantClock: [rtcRegisters]byte{30, 20, 10, 1, 0}, wantLatched: [rtcRegisters]byte{30, 20, 10, 1, 0}},
		{
			name: "when clock is halted, it is not moved", elapsed: time.Hour, halt: true,
			wantClock: [rtcRegisters]byte{30, 20, 10, 1, rtcHalt}, wantLatched: [rtcRegisters]byte{30, 20, 10, 1, rtcHalt},
		},
		{
			name: "when .sav has 4-byte time, clock is moved", elapsed: time.Hour,
			data:      func(sav []byte) []byte { return sav[:len(sav)-4] },
			wantClock: [rtcRegisters]byte{30, 20, 11, 1, 0}, wantLatched: [rtcRegisters]byte{30, 20, 10, 1, 0},
		},
		{name: "when .sav has only RAM, it is accepted and clock is not changed", elapsed: time.Hour, data: func(sav []byte) []byte { return sav[:0x8000] }},
		{name: "when .sav size is wrong, return error", elapsed: time.Hour, data: func(sav []byte) []byte { return sav[:100] }, wantErr: errBatterySize},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			src := newTestMBC3(t, func() time.Time { return saved })
			dh := byte(0)
			if tt.halt {
				dh = rtcHalt
			}
			for i, v := range [rtcRegisters]byte{30, 20, 10, 1, dh} {
				src.write(0x4000, byte(rtcSeconds+i))
				src.write(0xA000, v)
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

			now := func() time.Time { return saved.Add(tt.elapsed) }
			if tt.nilNow {
				now = nil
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
			if dst.clock.regs != tt.wantClock || dst.clock.latched != tt.wantLatched {
				t.Errorf("wrong clock\nwant:%v (latched %v)\ngot :%v (latched %v)", tt.wantClock, tt.wantLatched, dst.clock.regs, dst.clock.latched)
			}
			if dst.changed() {
				t.Errorf("battery is changed after restore")
			}
		})
	}
}

// TestMBC3ClockNeedsFirstSave は、時計のある電池付きの MBC3 は、.sav から戻すまで書き換わったとする
// （ゲームが時計に書かなくても、時計と時刻を一度は .sav に書く）ことを確かめる。
func TestMBC3ClockNeedsFirstSave(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		restore     bool
		wantChanged bool
	}{
		{name: "when .sav has not been restored, battery is changed", restore: false, wantChanged: true},
		{name: "when .sav has been restored, battery is not changed", restore: true, wantChanged: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newTestMBC3(t, nil)
			if tt.restore {
				if err := c.restore(make([]byte, 0x8000+rtcSaveSize)); err != nil {
					t.Fatalf("failed to restore: %v", err)
				}
			}
			if got := c.changed(); got != tt.wantChanged {
				t.Errorf("wrong changed\nwant:%v\ngot :%v", tt.wantChanged, got)
			}
		})
	}
}

// TestRTCLatch は、$6000〜$7FFF に $00 のあと $01 を書いたときだけラッチすることを確かめる。
func TestRTCLatch(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		writes []byte
		want   byte // ラッチした秒（いまの秒は 1）
	}{
		{name: "when $00 then $01 is written, clock is latched", writes: []byte{0, 1}, want: 1},
		{name: "when only $01 is written, clock is not latched", writes: []byte{1}, want: 0},
		{name: "when $00, $02, $01 is written, clock is not latched", writes: []byte{0, 2, 1}, want: 0},
		{name: "when $01 then $00 is written, clock is not latched", writes: []byte{1, 0}, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			r := &rtc{}
			for range rtcCyclesPerSecond {
				r.tick(1)
			}
			for _, v := range tt.writes {
				r.latch(v)
			}
			if got := r.read(rtcSeconds); got != tt.want {
				t.Errorf("wrong latched seconds\nwant:%d\ngot :%d", tt.want, got)
			}
		})
	}
}

// TestMBC3ClockDisabled は、$0A を書く前は時計のレジスタを読み書きできないことを確かめる。
func TestMBC3ClockDisabled(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		sel  byte
		want byte
	}{
		{name: "when RTC is not enabled, RTC register reads open bus", sel: rtcHours, want: openBus},
		{name: "when RAM is not enabled, RAM reads open bus", sel: 0, want: openBus},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ram, err := newExtRAM(0x03, true, false)
			if err != nil {
				t.Fatalf("failed to create RAM: %v", err)
			}
			c := newMBC3(bankedROM(4), ram, true, true, nil)
			c.write(0x4000, tt.sel)
			c.write(0xA000, 0x05)
			if got := c.read(0xA000); got != tt.want {
				t.Errorf("wrong value\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
			c.write(0x0000, 0x0A)
			if got := c.read(0xA000); got != 0 {
				t.Errorf("value written while disabled is kept\nwant:0\ngot :%#02x", got)
			}
		})
	}
}

// TestFactoryNowForClock は、machine.Options の Now がカートリッジの時計まで渡り、.sav を戻すときに時計を進めることを確かめる。
func TestFactoryNowForClock(t *testing.T) {
	t.Parallel()

	saved := time.Unix(1_800_000_000, 0)
	rom := buildROM(t, 0x8000, cartridgeMBC3TimerBattery, 0x00, 0x00)
	m, err := Factory{}.New(rom, machine.Options{Now: func() time.Time { return saved.Add(2 * time.Hour) }})
	if err != nil {
		t.Fatalf("failed to create GB: %v", err)
	}
	sav := (&rtc{}).save(saved)
	if err := m.(machine.Battery).LoadBatteryRAM(sav); err != nil {
		t.Fatalf("failed to load .sav: %v", err)
	}
	if got := m.(*gb).bus.cart.(*mbc3).clock.regs[2]; got != 2 {
		t.Errorf("wrong hours\nwant:2\ngot :%d", got)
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
