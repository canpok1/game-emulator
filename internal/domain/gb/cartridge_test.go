package gb

import (
	"errors"
	"testing"
)

func TestHeaderChecksumOf(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		title byte // $0134 に入れる値（ほかの $0135〜$014C は 0）
		want  byte
	}{
		// 0 − (0 + 1) × 25 = −25 = $E7
		{name: "when header is all zero, return $E7", title: 0x00, want: 0xE7},
		// $E7 − $41 = $A6
		{name: "when $0134 is $41, subtract it", title: 0x41, want: 0xA6},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom := make([]byte, headerEnd)
			rom[headerTitleStart] = tt.title
			if got := headerChecksumOf(rom); got != tt.want {
				t.Errorf("wrong checksum\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
		})
	}
}

func TestNewCartridge(t *testing.T) {
	t.Parallel()

	brokenChecksum := buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x00)
	brokenChecksum[headerChecksum]++

	tests := []struct {
		name    string
		rom     []byte
		wantErr error
	}{
		{name: "when ROM only of 32KB, create cartridge", rom: buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x00)},
		{name: "when CGB flag is $80, create cartridge", rom: buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x80)},
		{name: "when ROM is shorter than header, return error", rom: make([]byte, headerEnd-1), wantErr: errROMTooShort},
		{name: "when header checksum differs, return error", rom: brokenChecksum, wantErr: errHeaderChecksum},
		{name: "when CGB only, return error", rom: buildROM(t, 0x8000, cartridgeROMOnly, 0x00, cgbOnly), wantErr: errCGBOnly},
		{name: "when ROM size code is unknown, return error", rom: buildROM(t, 0x8000, cartridgeROMOnly, 0x52, 0x00), wantErr: errROMSize},
		{name: "when ROM size code is the largest $08, accept it", rom: buildROM(t, 0x800000, cartridgeROMOnly, maxROMSizeCode, 0x00)},
		{name: "when ROM size code is $09, return error", rom: buildROM(t, 0x800000, cartridgeROMOnly, maxROMSizeCode+1, 0x00), wantErr: errROMSize},
		{name: "when file is smaller than header says, return error", rom: buildROM(t, 0x8000, cartridgeROMOnly, 0x01, 0x00), wantErr: errROMSize},
		{name: "when file is only as long as header, return error", rom: buildROM(t, headerEnd, cartridgeROMOnly, 0x00, 0x00), wantErr: errROMSize},
		{name: "when file is larger than header says, ignore the rest", rom: buildROM(t, 0x10000, cartridgeROMOnly, 0x00, 0x00)},
		{name: "when cartridge has MBC1, create cartridge", rom: buildROM(t, 0x8000, cartridgeMBC1, 0x00, 0x00)},
		{name: "when cartridge has MBC5, create cartridge", rom: buildROM(t, 0x8000, cartridgeMBC5, 0x00, 0x00)},
		{name: "when cartridge has MBC2, return error", rom: buildROM(t, 0x8000, 0x05, 0x00, 0x00), wantErr: errUnsupportedCartridge},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := newCartridge(tt.rom, nil)
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
		})
	}
}

func TestROMOnly(t *testing.T) {
	t.Parallel()

	rom := buildROM(t, 0x8000, cartridgeROMOnly, 0x00, 0x00)
	rom[0x0000] = 0x11
	rom[0x2000] = 0x44
	rom[0x4000] = 0x22
	rom[0x7FFF] = 0x33

	tests := []struct {
		name  string
		write bool // 読む前に addr へ $99 を書く
		addr  uint16
		want  byte
	}{
		{name: "when reading $0000, return ROM", addr: 0x0000, want: 0x11},
		{name: "when reading $4000, return ROM without bank switch", addr: 0x4000, want: 0x22},
		{name: "when reading $7FFF, return last byte of ROM", addr: 0x7FFF, want: 0x33},
		{name: "when writing to ROM, keep ROM", write: true, addr: 0x2000, want: 0x44},
		{name: "when reading external RAM, return open bus", addr: 0xA000, want: openBus},
		{name: "when writing external RAM, still read open bus", write: true, addr: 0xBFFF, want: openBus},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cart, err := newCartridge(rom, nil)
			if err != nil {
				t.Fatalf("failed to create cartridge: %v", err)
			}
			if tt.write {
				cart.write(tt.addr, 0x99)
			}
			if got := cart.read(tt.addr); got != tt.want {
				t.Errorf("wrong value; addr: %#04x\nwant:%#02x\ngot :%#02x", tt.addr, tt.want, got)
			}
		})
	}
}
