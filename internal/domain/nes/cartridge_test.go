package nes

import (
	"errors"
	"reflect"
	"testing"
)

// buildROM はテスト用の iNES の ROM を組み立てる。PRG-ROM の各バイトは下位8ビットのアドレス、CHR-ROM は 0xC0 から数える。
func buildROM(t *testing.T, prgUnits, chrUnits, flags6, flags7 byte) []byte {
	t.Helper()

	rom := []byte{'N', 'E', 'S', 0x1A, prgUnits, chrUnits, flags6, flags7, 0, 0, 0, 0, 0, 0, 0, 0}
	if flags6&0x04 != 0 {
		rom = append(rom, make([]byte, trainerSize)...)
	}
	for i := range int(prgUnits) * prgROMUnit {
		rom = append(rom, byte(i))
	}
	for i := range int(chrUnits) * chrROMUnit {
		rom = append(rom, byte(0xC0+i))
	}
	return rom
}

// patchROM は rom の i バイト目を反転した ROM を返す。
func patchROM(t *testing.T, rom []byte, i int) []byte {
	t.Helper()

	rom[i] ^= 0xFF
	return rom
}

func TestParseINESHeader(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		rom     []byte
		want    inesHeader
		wantErr bool
	}{
		{
			name: "when flags are zero, horizontal mirroring and mapper 0",
			rom:  []byte{'N', 'E', 'S', 0x1A, 2, 1, 0x00, 0x00, 0, 0, 0, 0, 0, 0, 0, 0},
			want: inesHeader{prgROMSize: 2, chrROMSize: 1, mirroring: mirroringHorizontal},
		},
		{
			name: "when flags6 bit 0 is set, vertical mirroring",
			rom:  []byte{'N', 'E', 'S', 0x1A, 1, 1, 0x01, 0x00, 0, 0, 0, 0, 0, 0, 0, 0},
			want: inesHeader{prgROMSize: 1, chrROMSize: 1, mirroring: mirroringVertical},
		},
		{
			name: "when flags6 bit 3 is set, four screen",
			rom:  []byte{'N', 'E', 'S', 0x1A, 1, 1, 0x09, 0x00, 0, 0, 0, 0, 0, 0, 0, 0},
			want: inesHeader{prgROMSize: 1, chrROMSize: 1, mirroring: mirroringFourScreen},
		},
		{
			name: "when trainer and battery bits are set, report them",
			rom:  []byte{'N', 'E', 'S', 0x1A, 1, 0, 0x06, 0x00, 0, 0, 0, 0, 0, 0, 0, 0},
			want: inesHeader{prgROMSize: 1, mirroring: mirroringHorizontal, hasTrainer: true, hasBattery: true},
		},
		{
			name: "when mapper bits are in flags6 and flags7, combine them",
			rom:  []byte{'N', 'E', 'S', 0x1A, 1, 1, 0x10, 0x40, 0, 0, 0, 0, 0, 0, 0, 0},
			want: inesHeader{prgROMSize: 1, chrROMSize: 1, mirroring: mirroringHorizontal, mapper: 0x41},
		},
		{
			name:    "when rom is shorter than header, fail",
			rom:     []byte{'N', 'E', 'S', 0x1A, 1, 1},
			wantErr: true,
		},
		{
			name:    "when magic number is wrong, fail",
			rom:     []byte{'N', 'E', 'X', 0x1A, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseINESHeader(tt.rom)
			if (err != nil) != tt.wantErr {
				t.Fatalf("wrong error\nwant error:%v\ngot :%v", tt.wantErr, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong header\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestNewCartridgeErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		rom        []byte
		wantMapper bool
	}{
		{
			name:       "when mapper is not 0, fail with unsupported mapper",
			rom:        buildROM(t, 2, 1, 0x10, 0x00),
			wantMapper: true,
		},
		{
			name: "when prg-rom is 48KB, fail",
			rom:  buildROM(t, 3, 1, 0x00, 0x00),
		},
		{
			name: "when rom is shorter than header says, fail",
			rom:  buildROM(t, 2, 1, 0x00, 0x00)[:0x8000],
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := newCartridge(tt.rom)
			if err == nil {
				t.Fatal("wrong error\nwant:error\ngot :nil")
			}
			if got := errors.Is(err, errUnsupportedMapper); got != tt.wantMapper {
				t.Errorf("wrong error kind\nwant unsupported mapper:%v\ngot :%v (%v)", tt.wantMapper, got, err)
			}
		})
	}
}

func TestCartridgeReadPRG(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		prgUnits byte
		flags6   byte
		addr     uint16
		want     byte
	}{
		{name: "when prg-rom is 32KB, read $8000", prgUnits: 2, addr: 0x8000, want: 0x00},
		{name: "when prg-rom is 32KB, read $C001 from the upper half", prgUnits: 2, addr: 0xC001, want: 0x01},
		{name: "when prg-rom is 32KB, read $FFFF", prgUnits: 2, addr: 0xFFFF, want: 0xFF},
		{name: "when prg-rom is 16KB, $C005 mirrors $8005", prgUnits: 1, addr: 0xC005, want: 0x05},
		{name: "when trainer exists, prg-rom starts after it", prgUnits: 1, flags6: 0x04, addr: 0x8010, want: 0x10},
		{name: "when prg-ram is not written, read 0", prgUnits: 1, addr: 0x6000, want: 0x00},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, err := newCartridge(buildROM(t, tt.prgUnits, 1, tt.flags6, 0))
			if err != nil {
				t.Fatalf("failed to create cartridge: %v", err)
			}
			if got := c.readPRG(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestCartridgeWritePRG(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		addr uint16
		want byte
	}{
		{name: "when $6000 is written, prg-ram keeps the value", addr: 0x6000, want: 0xAB},
		{name: "when $7FFF is written, prg-ram keeps the value", addr: 0x7FFF, want: 0xAB},
		{name: "when $8003 is written, prg-rom does not change", addr: 0x8003, want: 0x03},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, err := newCartridge(buildROM(t, 2, 1, 0, 0))
			if err != nil {
				t.Fatalf("failed to create cartridge: %v", err)
			}
			c.writePRG(tt.addr, 0xAB)
			if got := c.readPRG(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestCartridgeCHR(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		chrUnits byte
		addr     uint16
		want     byte
	}{
		{name: "when chr-rom exists, writing does not change it", chrUnits: 1, addr: 0x0001, want: 0xC1},
		{name: "when chr-rom is absent, chr-ram keeps the value", chrUnits: 0, addr: 0x1FFF, want: 0x5A},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, err := newCartridge(buildROM(t, 1, tt.chrUnits, 0, 0))
			if err != nil {
				t.Fatalf("failed to create cartridge: %v", err)
			}
			c.writeCHR(tt.addr, 0x5A)
			if got := c.readCHR(tt.addr); got != tt.want {
				t.Errorf("wrong value\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestCartridgeNametable(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		flags6     byte
		addr       uint16
		wantTable  int
		wantOffset int
	}{
		{name: "when horizontal, $2400 is table 0", flags6: 0x00, addr: 0x2400, wantTable: 0, wantOffset: 0},
		{name: "when horizontal, $2800 is table 1", flags6: 0x00, addr: 0x2800, wantTable: 1, wantOffset: 0},
		{name: "when vertical, $2800 is table 0", flags6: 0x01, addr: 0x2800, wantTable: 0, wantOffset: 0},
		{name: "when vertical, $2C05 is table 1", flags6: 0x01, addr: 0x2C05, wantTable: 1, wantOffset: 5},
		{name: "when four screen, $2C00 is table 3", flags6: 0x08, addr: 0x2C00, wantTable: 3, wantOffset: 0},
		{name: "when $3000 is read, it mirrors $2000", flags6: 0x01, addr: 0x3000, wantTable: 0, wantOffset: 0},
		{name: "when $33C0 is read, it mirrors the attribute table at $23C0", flags6: 0x01, addr: 0x33C0, wantTable: 0, wantOffset: 0x3C0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, err := newCartridge(buildROM(t, 1, 1, tt.flags6, 0))
			if err != nil {
				t.Fatalf("failed to create cartridge: %v", err)
			}
			table, offset := c.nametable(tt.addr)
			if table != tt.wantTable || offset != tt.wantOffset {
				t.Errorf("wrong nametable\nwant:%d,%#x\ngot :%d,%#x", tt.wantTable, tt.wantOffset, table, offset)
			}
		})
	}
}

func TestCartridgeHash(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		a, b      []byte
		wantEqual bool
	}{
		{
			name:      "when only header flags differ, hash is the same",
			a:         buildROM(t, 1, 1, 0x00, 0),
			b:         buildROM(t, 1, 1, 0x01, 0),
			wantEqual: true,
		},
		{
			name:      "when only trainer exists, hash is the same",
			a:         buildROM(t, 1, 1, 0x00, 0),
			b:         buildROM(t, 1, 1, 0x04, 0),
			wantEqual: true,
		},
		{
			name:      "when a byte of prg-rom differs, hash differs",
			a:         buildROM(t, 1, 1, 0x00, 0),
			b:         patchROM(t, buildROM(t, 1, 1, 0x00, 0), inesHeaderSize+0x10),
			wantEqual: false,
		},
		{
			name:      "when a byte of chr-rom differs, hash differs",
			a:         buildROM(t, 1, 1, 0x00, 0),
			b:         patchROM(t, buildROM(t, 1, 1, 0x00, 0), inesHeaderSize+prgROMUnit+0x10),
			wantEqual: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ca, err := newCartridge(tt.a)
			if err != nil {
				t.Fatalf("failed to create cartridge: %v", err)
			}
			cb, err := newCartridge(tt.b)
			if err != nil {
				t.Fatalf("failed to create cartridge: %v", err)
			}
			if got := ca.hash == cb.hash; got != tt.wantEqual {
				t.Errorf("wrong hash comparison\nwant equal:%v\ngot :%v", tt.wantEqual, got)
			}
		})
	}
}

func TestNewCartridgeCopiesROM(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		index int
		read  func(c *cartridge) byte
		want  byte
	}{
		{
			name:  "when prg-rom of the source is changed, cartridge keeps the old value",
			index: inesHeaderSize + 0x05,
			read:  func(c *cartridge) byte { return c.readPRG(0x8005) },
			want:  0x05,
		},
		{
			name:  "when chr-rom of the source is changed, cartridge keeps the old value",
			index: inesHeaderSize + prgROMUnit + 0x05,
			read:  func(c *cartridge) byte { return c.readCHR(0x0005) },
			want:  0xC5,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom := buildROM(t, 1, 1, 0, 0)
			c, err := newCartridge(rom)
			if err != nil {
				t.Fatalf("failed to create cartridge: %v", err)
			}
			rom[tt.index] ^= 0xFF
			if got := tt.read(c); got != tt.want {
				t.Errorf("wrong value\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}
