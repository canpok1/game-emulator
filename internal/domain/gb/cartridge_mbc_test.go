package gb

import (
	"errors"
	"testing"
)

// bankedROM は banks バンクの ROM を作る。各バンクの先頭 2 バイトにバンク番号（下位・上位）を入れる。
func bankedROM(banks int) []byte {
	rom := make([]byte, banks*romBankSize)
	for b := range banks {
		rom[b*romBankSize] = byte(b)
		rom[b*romBankSize+1] = byte(b >> 8)
	}
	return rom
}

// readBank は addr（$0000 か $4000）に出ているバンクの番号を読む。
func readBank(c cartridge, addr uint16) int {
	return int(c.read(addr)) | int(c.read(addr+1))<<8
}

// regWrite はカートリッジのレジスタへの 1 回の書き込み。
type regWrite struct {
	addr uint16
	data byte
}

func TestMBC1ROMBank(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		banks    int
		writes   []regWrite
		wantLow  int // $0000〜$3FFF のバンク
		wantHigh int // $4000〜$7FFF のバンク
	}{
		{name: "when power is on, banks 0 and 1 are mapped", banks: 32, wantLow: 0, wantHigh: 1},
		{name: "when bank 5 is selected, it is at $4000", banks: 32, writes: []regWrite{{0x2000, 5}}, wantLow: 0, wantHigh: 5},
		{name: "when bank 0 is selected, it is read as 1", banks: 32, writes: []regWrite{{0x3FFF, 0}}, wantLow: 0, wantHigh: 1},
		{name: "when upper bits are written to bank register, only 5 bits are used", banks: 32, writes: []regWrite{{0x2000, 0xE3}}, wantLow: 0, wantHigh: 3},
		{name: "when 2-bit register is 1, it is bit 5 of bank", banks: 128, writes: []regWrite{{0x4000, 1}, {0x2000, 2}}, wantLow: 0, wantHigh: 0x22},
		{name: "when bank $20 is selected, $21 is mapped", banks: 128, writes: []regWrite{{0x4000, 1}, {0x2000, 0}}, wantLow: 0, wantHigh: 0x21},
		{name: "when mode is 1, 2-bit register also maps $0000", banks: 128, writes: []regWrite{{0x4000, 2}, {0x6000, 1}}, wantLow: 0x40, wantHigh: 0x41},
		{name: "when bank is larger than ROM, upper bits are cut", banks: 8, writes: []regWrite{{0x2000, 0x0B}}, wantLow: 0, wantHigh: 3},
		{name: "when cut bank is 0 but 5-bit value is not, bank 0 is mapped", banks: 16, writes: []regWrite{{0x2000, 0x10}}, wantLow: 0, wantHigh: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ram := &extRAM{} // 外部 RAM の無いカートリッジ
			c := newMBC1(bankedROM(tt.banks), ram)
			for _, w := range tt.writes {
				c.write(w.addr, w.data)
			}
			if got := readBank(c, 0x0000); got != tt.wantLow {
				t.Errorf("wrong bank at $0000\nwant:%#x\ngot :%#x", tt.wantLow, got)
			}
			if got := readBank(c, 0x4000); got != tt.wantHigh {
				t.Errorf("wrong bank at $4000\nwant:%#x\ngot :%#x", tt.wantHigh, got)
			}
		})
	}
}

func TestMBC1RAM(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		ramCode byte
		writes  []regWrite // 書く前のレジスタ
		addr    uint16     // ここに $5A を書いて読む
		reads   []regWrite // 読む前のレジスタ
		want    byte
	}{
		{name: "when RAM is enabled, value written is read back", ramCode: 0x02, writes: []regWrite{{0x0000, 0x0A}}, addr: 0xA000, want: 0x5A},
		{name: "when RAM is not enabled, it reads open bus", ramCode: 0x02, addr: 0xA000, want: openBus},
		{name: "when $xA is written with upper bits, RAM is enabled", ramCode: 0x02, writes: []regWrite{{0x1FFF, 0xFA}}, addr: 0xA000, want: 0x5A},
		{name: "when RAM is disabled after write, it reads open bus", ramCode: 0x02, writes: []regWrite{{0x0000, 0x0A}}, addr: 0xA000, reads: []regWrite{{0x0000, 0x00}}, want: openBus},
		{
			name: "when mode is 1, RAM bank 1 is separate from bank 0", ramCode: 0x03,
			writes: []regWrite{{0x0000, 0x0A}, {0x6000, 1}, {0x4000, 1}}, addr: 0xA000, reads: []regWrite{{0x4000, 0}}, want: 0x00,
		},
		{
			name: "when mode is 0, RAM bank is always 0", ramCode: 0x03,
			writes: []regWrite{{0x0000, 0x0A}, {0x4000, 1}}, addr: 0xA000, reads: []regWrite{{0x4000, 0}}, want: 0x5A,
		},
		{
			name: "when RAM is 8KB and bank 1 is selected, it wraps to bank 0", ramCode: 0x02,
			writes: []regWrite{{0x0000, 0x0A}, {0x6000, 1}, {0x4000, 1}}, addr: 0xA000, reads: []regWrite{{0x4000, 0}}, want: 0x5A,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ram, err := newExtRAM(tt.ramCode, true, false)
			if err != nil {
				t.Fatalf("failed to create RAM: %v", err)
			}
			c := newMBC1(bankedROM(4), ram)
			for _, w := range tt.writes {
				c.write(w.addr, w.data)
			}
			c.write(tt.addr, 0x5A)
			for _, w := range tt.reads {
				c.write(w.addr, w.data)
			}
			if got := c.read(tt.addr); got != tt.want {
				t.Errorf("wrong RAM value\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
		})
	}
}

func TestMBC5ROMBank(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		banks    int
		writes   []regWrite
		wantHigh int
	}{
		{name: "when power is on, bank 1 is at $4000", banks: 512, wantHigh: 1},
		{name: "when bank 0 is selected, bank 0 is really mapped", banks: 512, writes: []regWrite{{0x2000, 0}}, wantHigh: 0},
		{name: "when low 8 bits are $FF, bank $FF is mapped", banks: 512, writes: []regWrite{{0x2FFF, 0xFF}}, wantHigh: 0xFF},
		{name: "when bit 8 is set, bank $100 and up is mapped", banks: 512, writes: []regWrite{{0x2000, 0x23}, {0x3000, 1}}, wantHigh: 0x123},
		{name: "when only bit 0 of $3000 is used, other bits are ignored", banks: 512, writes: []regWrite{{0x2000, 0x02}, {0x3000, 0xFE}}, wantHigh: 0x02},
		{name: "when bank is larger than ROM, upper bits are cut", banks: 64, writes: []regWrite{{0x2000, 0x45}}, wantHigh: 0x05},
		{name: "when $6000 is written, banks do not change", banks: 64, writes: []regWrite{{0x2000, 3}, {0x6000, 1}}, wantHigh: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ram := &extRAM{} // 外部 RAM の無いカートリッジ
			c := newMBC5(bankedROM(tt.banks), ram, false)
			for _, w := range tt.writes {
				c.write(w.addr, w.data)
			}
			if got := readBank(c, 0x0000); got != 0 {
				t.Errorf("wrong bank at $0000\nwant:0\ngot :%#x", got)
			}
			if got := readBank(c, 0x4000); got != tt.wantHigh {
				t.Errorf("wrong bank at $4000\nwant:%#x\ngot :%#x", tt.wantHigh, got)
			}
		})
	}
}

func TestMBC5RAMBank(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		rumble    bool
		writeBank byte // $5A を書くときの RAM のバンク
		readBank  byte // 読むときの RAM のバンク
		want      byte
	}{
		{name: "when same bank is read, value is read back", writeBank: 3, readBank: 3, want: 0x5A},
		{name: "when other bank is read, value is not there", writeBank: 3, readBank: 2, want: 0x00},
		{name: "when cartridge has no rumble, bit 3 selects bank", writeBank: 8, readBank: 0, want: 0x00},
		{name: "when cartridge has rumble, bit 3 is motor and not bank", rumble: true, writeBank: 8, readBank: 0, want: 0x5A},
		{name: "when bits 4-7 are written, they are ignored", writeBank: 0x13, readBank: 0x03, want: 0x5A},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ram, err := newExtRAM(0x04, true, false) // 128KB（16 バンク）
			if err != nil {
				t.Fatalf("failed to create RAM: %v", err)
			}
			c := newMBC5(bankedROM(4), ram, tt.rumble)
			c.write(0x0000, 0x0A)
			c.write(0x4000, tt.writeBank)
			c.write(0xA123, 0x5A)
			c.write(0x4000, tt.readBank)
			if got := c.read(0xA123); got != tt.want {
				t.Errorf("wrong RAM value\nwant:%#02x\ngot :%#02x", tt.want, got)
			}
		})
	}
}

// TestNewCartridgeRumble は、MBC5 の振動付きの種類だけで、RAM のバンクの bit 3 を振動のモーターに使うことを確かめる。
func TestNewCartridgeRumble(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		cartType   byte
		wantRumble bool
	}{
		{name: "when type is MBC5+RAM+battery, it has no rumble", cartType: cartridgeMBC5RAMBattery, wantRumble: false},
		{name: "when type is MBC5+rumble, it has rumble", cartType: cartridgeMBC5Rumble, wantRumble: true},
		{name: "when type is MBC5+rumble+RAM, it has rumble", cartType: cartridgeMBC5RumbleRAM, wantRumble: true},
		{name: "when type is MBC5+rumble+RAM+battery, it has rumble", cartType: cartridgeMBC5RumbleRAMBattery, wantRumble: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c, err := newCartridge(buildROM(t, 0x8000, tt.cartType, 0x00, 0x00), nil)
			if err != nil {
				t.Fatalf("failed to create cartridge: %v", err)
			}
			if got := c.(*mbc5).rumble; got != tt.wantRumble {
				t.Errorf("wrong rumble\nwant:%v\ngot :%v", tt.wantRumble, got)
			}
		})
	}
}

func TestNewCartridgeRAM(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		cartType    byte
		ramCode     byte
		wantErr     error
		wantBattery bool
		wantSize    int // wantBattery のときの電池付き RAM の大きさ
	}{
		{name: "when MBC1+RAM+battery with 8KB, battery RAM is 8KB", cartType: cartridgeMBC1RAMBattery, ramCode: 0x02, wantBattery: true, wantSize: 0x2000},
		{name: "when MBC1+RAM without battery, there is no battery RAM", cartType: cartridgeMBC1RAM, ramCode: 0x02},
		{name: "when MBC1+RAM+battery but RAM size is 0, there is no battery RAM", cartType: cartridgeMBC1RAMBattery, ramCode: 0x00},
		{name: "when MBC5+RAM+battery with 128KB, battery RAM is 128KB", cartType: cartridgeMBC5RAMBattery, ramCode: 0x04, wantBattery: true, wantSize: 0x20000},
		{name: "when MBC5+rumble+RAM+battery with 32KB, battery RAM is 32KB", cartType: cartridgeMBC5RumbleRAMBattery, ramCode: 0x03, wantBattery: true, wantSize: 0x8000},
		{name: "when RAM size code is $06, return error", cartType: cartridgeMBC1RAMBattery, ramCode: 0x06, wantErr: errRAMSize},
		{name: "when RAM size code is $01 (unused), there is no battery RAM", cartType: cartridgeMBC1RAMBattery, ramCode: 0x01},
		{name: "when RAM size code is $05, battery RAM is 64KB", cartType: cartridgeMBC5RAMBattery, ramCode: 0x05, wantBattery: true, wantSize: 0x10000},
		{name: "when type has no RAM, RAM size code is not used", cartType: cartridgeMBC1, ramCode: 0x06},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom := buildROM(t, 0x8000, tt.cartType, 0x00, 0x00)
			rom[headerRAMSize] = tt.ramCode
			rom[headerChecksum] = headerChecksumOf(rom)
			c, err := newCartridge(rom, nil)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
			}
			if err != nil {
				return
			}
			b := c.battery()
			if got := b != nil; got != tt.wantBattery {
				t.Fatalf("wrong battery\nwant:%v\ngot :%v", tt.wantBattery, got)
			}
			if b != nil && len(b.snapshot()) != tt.wantSize {
				t.Errorf("wrong battery RAM size\nwant:%d\ngot :%d", tt.wantSize, len(b.snapshot()))
			}
		})
	}
}
