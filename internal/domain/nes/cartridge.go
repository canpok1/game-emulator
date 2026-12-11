package nes

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
)

// 仕様: docs/spec/nes/cartridge.md

// inesMagic は iNES ファイルの先頭 4 バイト。
var inesMagic = []byte{'N', 'E', 'S', 0x1A}

// errUnsupportedMapper はマッパーに対応していないときのエラー。
var errUnsupportedMapper = errors.New("unsupported mapper")

const (
	inesHeaderSize = 0x0010
	trainerSize    = 0x0200
	prgROMUnit     = 0x4000
	chrROMUnit     = 0x2000
	chrRAMSize     = 0x2000
	prgRAMSize     = 0x2000
)

// mirroring はネームテーブルのミラーリング。
type mirroring uint8

const (
	// mirroringHorizontal は水平ミラーリング（$2000=$2400、$2800=$2C00）。
	mirroringHorizontal mirroring = iota
	// mirroringVertical は垂直ミラーリング（$2000=$2800、$2400=$2C00）。
	mirroringVertical
	// mirroringFourScreen は4画面（カートリッジが VRAM を足して4面を独立に持つ）。
	mirroringFourScreen
)

// inesHeader は iNES ヘッダのうち使うもの。
type inesHeader struct {
	prgROMSize uint8 // 4: PRG-ROM の大きさ（16KB 単位）
	chrROMSize uint8 // 5: CHR-ROM の大きさ（8KB 単位。0 なら CHR-RAM）
	mirroring  mirroring
	mapper     uint8 // 6 の上位4ビット（下位）と 7 の上位4ビット（上位）
	hasTrainer bool  // 6: bit 2（ヘッダと PRG-ROM の間に 512 バイトのトレーナーがある）
	hasBattery bool  // 6: bit 1（$6000〜$7FFF の RAM が電池で保たれる）
}

// cartridge はマッパー0（NROM）のカートリッジ。
type cartridge struct {
	header      inesHeader
	prgROM      []byte
	chr         []byte // CHR-ROM。CHR-RAM のときは書き込める
	chrWritable bool
	prgRAM      [prgRAMSize]byte // $6000〜$7FFF
	prgRAMDirty bool             // 最後に BatteryRAM で写すか LoadBatteryRAM で戻してから、prgRAM が書き換わったか（ステートの読み込みも含む）
	hash        [32]byte         // PRG-ROM と CHR-ROM の SHA-256
}

// isINES は ROM の中身が iNES 形式かを返す。
func isINES(rom []byte) bool {
	return bytes.HasPrefix(rom, inesMagic)
}

// parseINESHeader は iNES ヘッダを読む。
func parseINESHeader(rom []byte) (inesHeader, error) {
	if len(rom) < inesHeaderSize {
		return inesHeader{}, fmt.Errorf("failed to parse ines header, rom is too short; size: %d", len(rom))
	}
	if !isINES(rom) {
		return inesHeader{}, fmt.Errorf("failed to parse ines header, magic number is wrong; got: %#v", rom[:4])
	}

	flags6 := rom[6]
	flags7 := rom[7]

	m := mirroringHorizontal
	if flags6&0x01 != 0 {
		m = mirroringVertical
	}
	if flags6&0x08 != 0 {
		m = mirroringFourScreen
	}

	return inesHeader{
		prgROMSize: rom[4],
		chrROMSize: rom[5],
		mirroring:  m,
		mapper:     (flags7 & 0xF0) | (flags6 >> 4),
		hasTrainer: flags6&0x04 != 0,
		hasBattery: flags6&0x02 != 0,
	}, nil
}

// newCartridge は iNES 形式の ROM の中身からカートリッジを作る。中身は写して持つ。
func newCartridge(rom []byte) (*cartridge, error) {
	h, err := parseINESHeader(rom)
	if err != nil {
		return nil, fmt.Errorf("failed to load cartridge: %w", err)
	}
	if h.mapper != 0 {
		return nil, fmt.Errorf("failed to load cartridge, only mapper 0 is supported; mapper: %d: %w", h.mapper, errUnsupportedMapper)
	}
	if h.prgROMSize != 1 && h.prgROMSize != 2 {
		return nil, fmt.Errorf("failed to load cartridge, prg-rom size of mapper 0 must be 16KB or 32KB; units: %d", h.prgROMSize)
	}

	// トレーナーがあれば PRG-ROM はその後ろ（マッパー0 ではトレーナーの中身は使わない）
	begin := inesHeaderSize
	if h.hasTrainer {
		begin += trainerSize
	}
	prgEnd := begin + int(h.prgROMSize)*prgROMUnit
	chrEnd := prgEnd + int(h.chrROMSize)*chrROMUnit
	if len(rom) < chrEnd {
		return nil, fmt.Errorf("failed to load cartridge, rom is shorter than header says; size: %d, want: %d", len(rom), chrEnd)
	}

	c := &cartridge{
		header: h,
		prgROM: bytes.Clone(rom[begin:prgEnd]),
		chr:    bytes.Clone(rom[prgEnd:chrEnd]),
	}

	sum := sha256.New()
	sum.Write(c.prgROM)
	sum.Write(c.chr)
	copy(c.hash[:], sum.Sum(nil))

	if len(c.chr) == 0 {
		c.chr = make([]byte, chrRAMSize)
		c.chrWritable = true
	}
	return c, nil
}

// readPRG は CPU のアドレス $6000〜$FFFF を読む。
func (c *cartridge) readPRG(addr uint16) byte {
	if addr < 0x8000 {
		return c.prgRAM[addr&(prgRAMSize-1)]
	}
	// 16KB なら $C000〜 は $8000〜 のミラー
	if len(c.prgROM) <= prgROMUnit {
		return c.prgROM[(addr-0x8000)&(prgROMUnit-1)]
	}
	return c.prgROM[addr-0x8000]
}

// writePRG は CPU のアドレス $6000〜$FFFF に書く。PRG-ROM への書き込みは何も起きない。
func (c *cartridge) writePRG(addr uint16, data byte) {
	if addr < 0x8000 {
		c.prgRAM[addr&(prgRAMSize-1)] = data
		c.prgRAMDirty = true
	}
}

// readCHR は PPU のアドレス $0000〜$1FFF（パターンテーブル）を読む。
func (c *cartridge) readCHR(addr uint16) byte {
	return c.chr[addr&0x1FFF]
}

// writeCHR は PPU のアドレス $0000〜$1FFF に書く。CHR-ROM への書き込みは何も起きない。
func (c *cartridge) writeCHR(addr uint16, data byte) {
	if c.chrWritable {
		c.chr[addr&0x1FFF] = data
	}
}

// nametable は PPU のアドレス $2000〜$3EFF が、ミラーリングを考えるとどの面（0〜3）の何バイト目かを返す。
func (c *cartridge) nametable(addr uint16) (table int, offset int) {
	off := addr & 0x0FFF
	t := off >> 10
	switch c.header.mirroring {
	case mirroringHorizontal:
		t >>= 1 // $2000=$2400、$2800=$2C00
	case mirroringVertical:
		t &= 0x01 // $2000=$2800、$2400=$2C00
	case mirroringFourScreen:
	}
	return int(t), int(off & 0x03FF)
}

// powerOnCopy は電源を入れた直後のカートリッジ（RAM と CHR-RAM が 0）を作る。ROM の中身は共有する。
func (c *cartridge) powerOnCopy() *cartridge {
	cp := &cartridge{header: c.header, prgROM: c.prgROM, chr: c.chr, chrWritable: c.chrWritable, hash: c.hash}
	if c.chrWritable {
		cp.chr = make([]byte, len(c.chr))
	}
	return cp
}
