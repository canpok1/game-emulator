package nes

import (
	"bytes"
	"errors"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// newBatteryNES は flags6 のヘッダで作った NES を、machine.Battery として返す。
func newBatteryNES(t *testing.T, flags6 byte) machine.Battery {
	t.Helper()
	m, err := Factory{}.New(buildROM(t, 1, 1, flags6, 0), machine.Options{})
	if err != nil {
		t.Fatalf("failed to create NES: %v", err)
	}
	b, ok := m.(machine.Battery)
	if !ok {
		t.Fatalf("NES does not implement machine.Battery")
	}
	return b
}

func TestNESHasBattery(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		flags6 byte
		want   bool
	}{
		{name: "when flags 6 bit 1 is set, has battery", flags6: 0x02, want: true},
		{name: "when flags 6 bit 1 is clear, has no battery", flags6: 0x01, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := newBatteryNES(t, tt.flags6).HasBattery(); got != tt.want {
				t.Errorf("wrong has battery\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestNESBatteryRAM(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		writes    map[uint16]byte // CPU から書くアドレスと値
		load      []byte          // 先に LoadBatteryRAM に渡すもの。nil なら呼ばない
		wantErr   error
		wantDirty bool
		wantRAM   map[int]byte // BatteryRAM の位置と値
	}{
		{
			name:      "when nothing is written, not dirty",
			wantDirty: false,
			wantRAM:   map[int]byte{0: 0},
		},
		{
			name:      "when PRG-RAM is written by CPU, dirty and RAM has it",
			writes:    map[uint16]byte{0x6000: 0x12, 0x7FFF: 0x34},
			wantDirty: true,
			wantRAM:   map[int]byte{0: 0x12, prgRAMSize - 1: 0x34},
		},
		{
			name:      "when PRG-ROM is written, not dirty",
			writes:    map[uint16]byte{0x8000: 0x12},
			wantDirty: false,
		},
		{
			name:      "when RAM is loaded, it is read back and not dirty",
			load:      bytes.Repeat([]byte{0xAB}, prgRAMSize),
			wantDirty: false,
			wantRAM:   map[int]byte{0: 0xAB, prgRAMSize - 1: 0xAB},
		},
		{
			name:    "when loaded RAM has wrong size, fail and keep RAM",
			load:    make([]byte, prgRAMSize-1),
			wantErr: errBatterySize,
			wantRAM: map[int]byte{0: 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBatteryNES(t, 0x02)
			if tt.load != nil {
				if err := b.LoadBatteryRAM(tt.load); !errors.Is(err, tt.wantErr) {
					t.Fatalf("wrong load error\nwant:%v\ngot :%v", tt.wantErr, err)
				}
			}
			for addr, v := range tt.writes {
				b.(*nes).bus.write(addr, v)
			}
			if got := b.BatteryDirty(); got != tt.wantDirty {
				t.Errorf("wrong dirty\nwant:%v\ngot :%v", tt.wantDirty, got)
			}
			ram := b.BatteryRAM()
			if len(ram) != prgRAMSize {
				t.Fatalf("wrong RAM size\nwant:%d\ngot :%d", prgRAMSize, len(ram))
			}
			for i, v := range tt.wantRAM {
				if ram[i] != v {
					t.Errorf("wrong RAM[%#x]\nwant:%#x\ngot :%#x", i, v, ram[i])
				}
			}
			if b.BatteryDirty() {
				t.Errorf("wrong dirty after BatteryRAM\nwant:false\ngot :true")
			}
		})
	}
}

func TestNESLoadStateMarksBatteryDirty(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		broken    bool // 壊れたステートを読ませる
		wantDirty bool
	}{
		{name: "when state is loaded, battery RAM is dirty", wantDirty: true},
		{name: "when state is broken, battery RAM is not dirty", broken: true, wantDirty: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBatteryNES(t, 0x02)
			m := b.(machine.Machine)
			data, err := m.SaveState()
			if err != nil {
				t.Fatalf("failed to save state: %v", err)
			}
			if tt.broken {
				data = []byte("{")
			}
			b.BatteryRAM()
			_ = m.LoadState(data)
			if got := b.BatteryDirty(); got != tt.wantDirty {
				t.Errorf("wrong dirty after load state\nwant:%v\ngot :%v", tt.wantDirty, got)
			}
		})
	}
}
