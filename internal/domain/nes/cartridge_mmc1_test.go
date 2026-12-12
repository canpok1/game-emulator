package nes

import (
	"errors"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// buildMMC1ROM はテスト用のマッパー1の iNES の ROM を組み立てる。
// PRG-ROM の 16KB のバンク n の各バイトは n、CHR-ROM の 4KB のバンク n の各バイトは 0x80+n（chrUnits が 0 なら CHR-RAM）。
func buildMMC1ROM(t *testing.T, prgUnits, chrUnits, flags6 byte) []byte {
	t.Helper()

	rom := []byte{'N', 'E', 'S', 0x1A, prgUnits, chrUnits, flags6 | 0x10, 0, 0, 0, 0, 0, 0, 0, 0, 0}
	for i := range int(prgUnits) * prgROMUnit {
		rom = append(rom, byte(i/prgROMUnit))
	}
	for i := range int(chrUnits) * chrROMUnit {
		rom = append(rom, byte(0x80+i/chrBankSize))
	}
	return rom
}

// mmc1Write は MMC1 のレジスタ 1 つ（addr で選ぶ）への 5 ビットの値。
type mmc1Write struct {
	addr  uint16
	value byte
}

// writeMMC1 は writes のレジスタに値の下位 5 ビットを 1 ビットずつ書く（レジスタの値を決めるテスト用）。
// 書き込みは 2 サイクルずつ空け、続けたサイクルの書き込みとして無視されないようにする。cycle は進めた CPU サイクル。
// 書き込み 1 回ずつのデータとサイクルを決めたいテストは mmc1SerialWrite を並べて writePRG を直接呼ぶ。
func writeMMC1(t *testing.T, c *cartridge, cycle *uint64, writes ...mmc1Write) {
	t.Helper()

	for _, w := range writes {
		for i := range mmc1RegisterBits {
			*cycle += 2
			c.writePRG(w.addr, w.value>>i&0x01, *cycle)
		}
	}
}

// newMMC1Cartridge は buildMMC1ROM の ROM のカートリッジを作る。
func newMMC1Cartridge(t *testing.T, prgUnits, chrUnits byte) *cartridge {
	t.Helper()

	c, err := newCartridge(buildMMC1ROM(t, prgUnits, chrUnits, 0))
	if err != nil {
		t.Fatalf("failed to create cartridge: %v", err)
	}
	return c
}

func TestNewMMC1Errors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		prgUnits byte
		chrUnits byte
	}{
		{name: "when prg-rom is 16KB, fail", prgUnits: 1},
		{name: "when prg-rom is 48KB, fail", prgUnits: 3},
		{name: "when prg-rom is 1MB, fail", prgUnits: 64},
		{name: "when chr-rom is 24KB, fail", prgUnits: 2, chrUnits: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := newCartridge(buildMMC1ROM(t, tt.prgUnits, tt.chrUnits, 0))
			if err == nil {
				t.Fatal("wrong error\nwant:error\ngot :nil")
			}
			if errors.Is(err, errUnsupportedMapper) {
				t.Errorf("wrong error kind\nwant:size error\ngot :%v", err)
			}
		})
	}
}

func TestMMC1PRGBanks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		prgUnits byte
		writes   []mmc1Write
		wantLo   byte // $8000 のバンク
		wantHi   byte // $C000 のバンク
	}{
		{name: "when powered on, $C000 is the last bank (mode 3)", prgUnits: 8, wantLo: 0, wantHi: 7},
		{
			name:     "when mode 3 and prg bank is 5, $8000 is 5 and $C000 is the last",
			prgUnits: 8,
			writes:   []mmc1Write{{0xE000, 0x05}},
			wantLo:   5, wantHi: 7,
		},
		{
			name:     "when mode 2 and prg bank is 5, $8000 is the first and $C000 is 5",
			prgUnits: 8,
			writes:   []mmc1Write{{0x8000, 0x08}, {0xE000, 0x05}},
			wantLo:   0, wantHi: 5,
		},
		{
			name:     "when mode 0 and prg bank is 5, switch 32KB ignoring bit 0",
			prgUnits: 8,
			writes:   []mmc1Write{{0x8000, 0x00}, {0xE000, 0x05}},
			wantLo:   4, wantHi: 5,
		},
		{
			name:     "when mode 1 and prg bank is 2, switch 32KB",
			prgUnits: 8,
			writes:   []mmc1Write{{0x8000, 0x04}, {0xE000, 0x02}},
			wantLo:   2, wantHi: 3,
		},
		{
			name:     "when prg bank is larger than the rom, wrap around",
			prgUnits: 4,
			writes:   []mmc1Write{{0xE000, 0x06}},
			wantLo:   2, wantHi: 3,
		},
		{
			name:     "when the fifth write goes to $FFFF, it selects prg bank",
			prgUnits: 8,
			writes:   []mmc1Write{{0xFFFF, 0x03}},
			wantLo:   3, wantHi: 7,
		},
		{
			name:     "when 512KB and chr bank 0 bit 4 is 0, use the first 256KB including the fixed bank",
			prgUnits: 32,
			writes:   []mmc1Write{{0xE000, 0x02}},
			wantLo:   2, wantHi: 15,
		},
		{
			name:     "when 512KB and chr bank 0 bit 4 is 1, use the second 256KB including the fixed bank",
			prgUnits: 32,
			writes:   []mmc1Write{{0xA000, 0x10}, {0xE000, 0x02}},
			wantLo:   18, wantHi: 31,
		},
		{
			name:     "when 512KB in mode 2, the fixed first bank is in the selected 256KB",
			prgUnits: 32,
			writes:   []mmc1Write{{0x8000, 0x08}, {0xA000, 0x10}, {0xE000, 0x03}},
			wantLo:   16, wantHi: 19,
		},
		{
			name:     "when 512KB in 8KB chr mode, chr bank 1 bit 4 is ignored",
			prgUnits: 32,
			writes:   []mmc1Write{{0xC000, 0x10}, {0xE000, 0x02}},
			wantLo:   2, wantHi: 15,
		},
		{
			name:     "when 256KB, chr bank 0 bit 4 does not change prg",
			prgUnits: 16,
			writes:   []mmc1Write{{0xA000, 0x10}, {0xE000, 0x02}},
			wantLo:   2, wantHi: 15,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newMMC1Cartridge(t, tt.prgUnits, 0)
			var cycle uint64
			writeMMC1(t, c, &cycle, tt.writes...)
			lo, _ := c.readPRG(0x8123)
			hi, _ := c.readPRG(0xC123)
			checkEqual(t, "$8000 bank", tt.wantLo, lo)
			checkEqual(t, "$C000 bank", tt.wantHi, hi)
		})
	}
}

func TestMMC1CHRBanks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		writes []mmc1Write
		want0  byte // PPU $0000 の 4KB のバンク（0x80+n）
		want1  byte // PPU $1000 の 4KB のバンク
	}{
		{name: "when powered on, 8KB bank 0", want0: 0x80, want1: 0x81},
		{
			name:   "when 8KB mode and chr bank 0 is 5, use 4KB banks 4 and 5",
			writes: []mmc1Write{{0xA000, 0x05}},
			want0:  0x84, want1: 0x85,
		},
		{
			name:   "when 4KB mode, chr bank 0 and 1 switch separately",
			writes: []mmc1Write{{0x8000, 0x1C}, {0xA000, 0x05}, {0xC000, 0x02}},
			want0:  0x85, want1: 0x82,
		},
		{
			name:   "when 8KB mode, chr bank 1 is ignored",
			writes: []mmc1Write{{0xC000, 0x07}},
			want0:  0x80, want1: 0x81,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newMMC1Cartridge(t, 2, 4) // CHR-ROM 32KB（4KB × 8）
			var cycle uint64
			writeMMC1(t, c, &cycle, tt.writes...)
			checkEqual(t, "$0000 bank", tt.want0, c.readCHR(0x0123))
			checkEqual(t, "$1000 bank", tt.want1, c.readCHR(0x1123))
		})
	}
}

func TestMMC1CHRRAM(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		writes []mmc1Write
		addr   uint16
	}{
		{name: "when chr-ram in 8KB mode, $1FFF keeps the value", addr: 0x1FFF},
		{name: "when 512KB selects the second 256KB, chr-ram still keeps the value", writes: []mmc1Write{{0xA000, 0x10}}, addr: 0x0005},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newMMC1Cartridge(t, 32, 0)
			var cycle uint64
			writeMMC1(t, c, &cycle, tt.writes...)
			c.writeCHR(tt.addr, 0x5A)
			checkEqual(t, "chr", byte(0x5A), c.readCHR(tt.addr))
		})
	}
}

func TestMMC1Mirroring(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		control byte
		want    [4]int // $2000・$2400・$2800・$2C00 の面
	}{
		{name: "when control is 0, one screen A", control: 0x0C, want: [4]int{0, 0, 0, 0}},
		{name: "when control is 1, one screen B", control: 0x0D, want: [4]int{1, 1, 1, 1}},
		{name: "when control is 2, vertical", control: 0x0E, want: [4]int{0, 1, 0, 1}},
		{name: "when control is 3, horizontal", control: 0x0F, want: [4]int{0, 0, 1, 1}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newMMC1Cartridge(t, 2, 0)
			var cycle uint64
			writeMMC1(t, c, &cycle, mmc1Write{0x8000, tt.control})
			var got [4]int
			for i := range got {
				got[i], _ = c.nametable(0x2000 + uint16(i)*0x0400)
			}
			checkEqual(t, "tables", tt.want, got)
		})
	}
}

// mmc1SerialWrite はシリアル書き込み 1 回（データの bit 0 か bit 7 と、書いた CPU サイクル）。
type mmc1SerialWrite struct {
	addr  uint16
	data  byte
	cycle uint64
}

func TestMMC1SerialWrite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		writes []mmc1SerialWrite
		wantLo byte // $8000 のバンク
		wantHi byte // $C000 のバンク
	}{
		{
			name: "when bit 7 is set in the middle, drop the bits sent so far",
			writes: []mmc1SerialWrite{
				{0xE000, 1, 10}, {0xE000, 1, 20}, {0xE000, 0x80, 30},
				{0xE000, 0, 40}, {0xE000, 1, 50}, {0xE000, 0, 60}, {0xE000, 0, 70}, {0xE000, 0, 80},
			},
			wantLo: 2, wantHi: 7,
		},
		{
			name: "when bit 7 is set, control becomes prg mode 3",
			writes: []mmc1SerialWrite{
				// 制御を 0x08（モード 2）にしてから、リセットでモード 3 に戻す
				{0x8000, 0, 10}, {0x8000, 0, 20}, {0x8000, 0, 30}, {0x8000, 1, 40}, {0x8000, 0, 50},
				{0x8000, 0x80, 60},
				{0xE000, 1, 70}, {0xE000, 0, 80}, {0xE000, 0, 90}, {0xE000, 0, 100}, {0xE000, 0, 110},
			},
			wantLo: 1, wantHi: 7,
		},
		{
			name: "when written on consecutive cycles (read-modify-write), ignore the second write",
			writes: []mmc1SerialWrite{
				{0xE000, 1, 10}, {0xE000, 0, 11}, // 2 回目は無視されるので 1 ビットだけ入る
				{0xE000, 1, 20}, {0xE000, 0, 30}, {0xE000, 0, 40}, {0xE000, 0, 50},
			},
			wantLo: 3, wantHi: 7,
		},
		{
			name: "when reset is written on the next cycle, it is not ignored",
			writes: []mmc1SerialWrite{
				{0xE000, 1, 10}, {0xE000, 0x80, 11},
				{0xE000, 0, 20}, {0xE000, 1, 30}, {0xE000, 1, 40}, {0xE000, 0, 50}, {0xE000, 0, 60},
			},
			wantLo: 6, wantHi: 7,
		},
		{
			name: "when only the fifth write goes to $E000, it selects prg bank",
			writes: []mmc1SerialWrite{
				{0x8000, 1, 10}, {0xA000, 0, 20}, {0xC000, 1, 30}, {0x8000, 0, 40}, {0xE000, 0, 50},
			},
			wantLo: 5, wantHi: 7,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newMMC1Cartridge(t, 8, 0)
			for _, w := range tt.writes {
				c.writePRG(w.addr, w.data, w.cycle)
			}
			lo, _ := c.readPRG(0x8000)
			hi, _ := c.readPRG(0xC000)
			checkEqual(t, "$8000 bank", tt.wantLo, lo)
			checkEqual(t, "$C000 bank", tt.wantHi, hi)
		})
	}
}

func TestMMC1PRGRAM(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		prgBank   byte
		wantOK    bool
		wantValue byte
		wantDirty bool
	}{
		{name: "when prg bank bit 4 is 0, prg-ram is readable and writable", prgBank: 0x00, wantOK: true, wantValue: 0xAB, wantDirty: true},
		{name: "when prg bank bit 4 is 1, prg-ram is disconnected", prgBank: 0x10, wantOK: false, wantValue: 0x00, wantDirty: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newMMC1Cartridge(t, 2, 0)
			var cycle uint64
			writeMMC1(t, c, &cycle, mmc1Write{0xE000, tt.prgBank})
			c.writePRG(0x6010, 0xAB, cycle+2)
			got, ok := c.readPRG(0x6010)
			checkEqual(t, "ok", tt.wantOK, ok)
			checkEqual(t, "value", tt.wantValue, got)
			checkEqual(t, "dirty", tt.wantDirty, c.prgRAMDirty)
		})
	}
}

func TestMMC1PowerOnCopy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		writes []mmc1Write
		serial []mmc1SerialWrite // writes のあとに書く、途中までのシリアル書き込み
		orig   byte              // 元のカートリッジの $8000 のバンク（変わらないこと）
	}{
		{name: "when registers were written, power-on copy has the power-on registers", writes: []mmc1Write{{0x8000, 0x1E}, {0xA000, 0x13}, {0xE000, 0x15}}, orig: 21},
		{name: "when bits were sent halfway, power-on copy drops them", writes: []mmc1Write{{0xE000, 0x15}}, serial: []mmc1SerialWrite{{0xE000, 1, 1000}, {0xE000, 1, 1010}}, orig: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			c := newMMC1Cartridge(t, 32, 0)
			var cycle uint64
			writeMMC1(t, c, &cycle, tt.writes...)
			for _, w := range tt.serial {
				c.writePRG(w.addr, w.data, w.cycle)
			}
			cp := c.powerOnCopy()
			lo, _ := cp.readPRG(0x8000)
			hi, okHi := cp.readPRG(0xC000)
			_, okRAM := cp.readPRG(0x6000)
			table, _ := cp.nametable(0x2400)
			checkEqual(t, "$8000 bank", byte(0), lo)
			checkEqual(t, "$C000 bank", byte(15), hi)
			checkEqual(t, "rom ok", true, okHi)
			checkEqual(t, "prg-ram ok", true, okRAM)
			checkEqual(t, "$2400 table", 0, table)
			// 送りかけのビットが残っていなければ、次の 5 回で PRG バンクが決まる。前の書き込みの次のサイクルで書いても無視されない
			var cpCycle uint64
			writeMMC1(t, cp, &cpCycle, mmc1Write{0xE000, 0x02})
			got, _ := cp.readPRG(0x8000)
			checkEqual(t, "$8000 bank after 5 writes", byte(2), got)
			// 元のカートリッジは変わらない
			orig, _ := c.readPRG(0x8000)
			checkEqual(t, "original $8000 bank", tt.orig, orig)
		})
	}
}

func TestNESMMC1Program(t *testing.T) {
	t.Parallel()

	// RAM の $0300 に置いた命令を実行し、CPU から見た MMC1 の動きを確かめる（PRG-ROM 64KB、16KB のバンク n の各バイトは n）
	tests := []struct {
		name  string
		code  []byte
		steps int
		read  func(n *nes) byte // 実行のあとに確かめる値
		want  byte
	}{
		{
			// INC はダミーの書き戻し（$03、bit 0 = 1）と本当の書き込み（$04）を続けたサイクルで書くので、本当の書き込みは無視される。
			// あとの 4 回と合わせて %11111 = 15 → 4 バンクなので 3。無視しないと %11101 = 13 → 1 になる
			name: "when INC writes on consecutive cycles, MMC1 ignores the second write",
			code: []byte{
				0xEE, 0x00, 0xE0, // INC $E000（$C000〜 は最後のバンク 3 なので $03 を読む）
				0xA9, 0x01, // LDA #$01
				0x8D, 0x00, 0xE0, 0x8D, 0x00, 0xE0, 0x8D, 0x00, 0xE0, 0x8D, 0x00, 0xE0, // STA $E000 × 4
			},
			steps: 6,
			read:  func(n *nes) byte { return n.bus.peek(0x8000) },
			want:  3,
		},
		{
			name: "when prg-ram is disabled, reading $6000 returns open bus",
			code: []byte{
				0xA9, 0x55, 0x8D, 0x00, 0x60, // LDA #$55; STA $6000（PRG-RAM は使える）
				0xA9, 0x00, 0x8D, 0x00, 0xE0, 0x8D, 0x00, 0xE0, 0x8D, 0x00, 0xE0, 0x8D, 0x00, 0xE0, // STA $E000 × 4（0）
				0xA9, 0x01, 0x8D, 0x00, 0xE0, // LDA #$01; STA $E000（5 回目、bit 4 = 1 で PRG-RAM を切り離す）
				0xAD, 0x00, 0x60, // LDA $6000
			},
			steps: 10,
			read:  func(n *nes) byte { return n.cpu.a },
			want:  0x60, // 切り離した $6000 を読むと、直前にデータバスに載ったオペランドの上位バイト $60 が読める
		},
		{
			name: "when prg-ram is disabled, peek (debug read) still returns its contents",
			code: []byte{
				0xA9, 0x55, 0x8D, 0x00, 0x60, // LDA #$55; STA $6000（PRG-RAM は使える）
				0xA9, 0x00, 0x8D, 0x00, 0xE0, 0x8D, 0x00, 0xE0, 0x8D, 0x00, 0xE0, 0x8D, 0x00, 0xE0, // STA $E000 × 4（0）
				0xA9, 0x01, 0x8D, 0x00, 0xE0, // LDA #$01; STA $E000（5 回目、bit 4 = 1 で PRG-RAM を切り離す）
				0xAD, 0x00, 0x60, // LDA $6000
			},
			steps: 10,
			read:  func(n *nes) byte { return n.bus.peek(0x6000) },
			want:  0x55,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cart, err := newCartridge(buildMMC1ROM(t, 4, 0, 0))
			if err != nil {
				t.Fatalf("failed to create cartridge: %v", err)
			}
			n := newNES(cart, 0)
			n.step(machine.Input{}) // 電源投入の RESET を済ませる
			copy(n.bus.ram[0x0300:], tt.code)
			n.cpu.pc = 0x0300
			for range tt.steps {
				n.cpu.step()
			}
			checkEqual(t, "value", tt.want, tt.read(n))
		})
	}
}
