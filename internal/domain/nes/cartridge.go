package nes

import (
	"bytes"
	"errors"
	"fmt"
)

// 仕様: docs/spec/nes/cartridge.md
//
// マッパーごとのバンク切り替えは cartridge_<マッパー名>.go（cartridge_nrom.go など）に置く。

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
	prgBankSize    = 0x4000 // CPU から見た PRG-ROM の窓の大きさ（$8000〜$BFFF と $C000〜$FFFF の 2 つ）。iNES の単位 prgROMUnit とは意味が別で、値はたまたま同じ
	chrBankSize    = 0x1000 // PPU から見た CHR の窓の大きさ（$0000〜$0FFF と $1000〜$1FFF の 2 つ）。8KB の CHR を 4KB ずつ切り替えるマッパーがあるため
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
	// mirroringSingleA は1画面（4面とも本体の VRAM の前半 1KB）。マッパーが切り替える。
	mirroringSingleA
	// mirroringSingleB は1画面（4面とも本体の VRAM の後半 1KB）。マッパーが切り替える。
	mirroringSingleB
)

// inesHeader は iNES ヘッダのうち使うもの。
type inesHeader struct {
	prgROMSize uint8     // 4: PRG-ROM の大きさ（16KB 単位）
	chrROMSize uint8     // 5: CHR-ROM の大きさ（8KB 単位。0 なら CHR-RAM）
	mirroring  mirroring // 6: bit 0・bit 3。ミラーリングを固定するマッパーが使う（実際に使うのは cartridge.banks.mirroring）
	mapper     uint8     // 6 の上位4ビット（下位）と 7 の上位4ビット（上位）
	hasTrainer bool      // 6: bit 2（ヘッダと PRG-ROM の間に 512 バイトのトレーナーがある）
	hasBattery bool      // 6: bit 1（$6000〜$7FFF の RAM が電池で保たれる）
}

// mapper はカートリッジのバンク切り替えの回路。マッパー番号ごとに作る（cartridge_<マッパー名>.go）。
type mapper interface {
	// writeRegister は CPU のアドレス $8000〜$FFFF への書き込みを受け取る。cycle は書き込んだ CPU サイクルの番号（続けたサイクルの書き込みを見分けるため）。
	writeRegister(addr uint16, data byte, cycle uint64)
	// layout は今のバンクの配置を返す。
	layout() bankLayout
	// powerOnCopy は同じ ROM 向けの、電源を入れた直後の状態の回路を新しく作る。
	powerOnCopy() mapper
	// state は状態（ステート）を返す。
	state() mapperState
	// validateState は s がこの回路の状態として読み込めるかを確かめる。
	validateState(s mapperState) error
	// setState は validateState を通った状態を戻す。
	setState(s mapperState)
}

// errMapperState はマッパーの状態が、差しているマッパーのものでないか、値が範囲外のときのエラー。
var errMapperState = errors.New("invalid mapper state")

// mapperState はマッパーの状態（ステートの mapper キー）。マッパーごとのキーを 1 つだけ持つ。状態の無いマッパーは何も持たない。
type mapperState struct {
	MMC1 *mmc1State `json:"mmc1,omitempty"`
}

// bankLayout は、CPU と PPU から見えるアドレスが PRG-ROM・CHR の何バイト目から始まるかと、ネームテーブルのミラーリング。
// マッパーのレジスタに書いたときと状態を戻したときだけ写し直し、ふだんの読み書きではマッパーを呼ばない（PPU は 1 ドットごとに CHR を読むため）。
type bankLayout struct {
	prg       [2]int // $8000〜$BFFF・$C000〜$FFFF の先頭が PRG-ROM の何バイト目か
	chr       [2]int // $0000〜$0FFF・$1000〜$1FFF の先頭が CHR の何バイト目か
	mirroring mirroring
	// prgRAMDisabled は $6000〜$7FFF の PRG-RAM を切り離しているか（読むとオープンバス、書いても変わらない）
	prgRAMDisabled bool
}

// cartridge はカートリッジ。ROM・RAM を持ち、CPU・PPU のアドレスが ROM・RAM のどこにあたるか（バンクの配置）とミラーリングはマッパーが決める。
type cartridge struct {
	header      inesHeader
	prgROM      []byte
	chr         []byte // CHR-ROM。CHR-RAM のときは書き込める
	chrWritable bool
	prgRAM      [prgRAMSize]byte // $6000〜$7FFF
	prgRAMDirty bool             // 最後に BatteryRAM で写すか LoadBatteryRAM で戻してから、prgRAM が書き換わったか（ステートの読み込みも含む）
	mapper      mapper
	banks       bankLayout // mapper.layout() の写し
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
	m, err := newMapper(h)
	if err != nil {
		return nil, fmt.Errorf("failed to load cartridge: %w", err)
	}

	// トレーナーがあれば PRG-ROM はその後ろ（トレーナーの中身は使わない）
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
		mapper: m,
		banks:  m.layout(),
		prgROM: bytes.Clone(rom[begin:prgEnd]),
		chr:    bytes.Clone(rom[prgEnd:chrEnd]),
	}

	if len(c.chr) == 0 {
		c.chr = make([]byte, chrRAMSize)
		c.chrWritable = true
	}
	return c, nil
}

// newMapper はヘッダのマッパー番号の回路を、電源を入れた直後の状態で作る。対応していない番号や ROM の大きさならエラーを返す。
// マッパーを足すときはここに足す。
func newMapper(h inesHeader) (mapper, error) {
	switch h.mapper {
	case 0:
		return newNROM(h)
	case 1:
		return newMMC1(h)
	}
	return nil, fmt.Errorf("failed to create mapper, mapper is not supported; mapper: %d: %w", h.mapper, errUnsupportedMapper)
}

// readPRG は CPU のアドレス $6000〜$FFFF を読む。ok が false なら何もつながっていない（PRG-RAM を切り離している）ので、読む側はオープンバスにする。
func (c *cartridge) readPRG(addr uint16) (data byte, ok bool) {
	if addr < 0x8000 {
		if c.banks.prgRAMDisabled {
			return 0, false
		}
		return c.prgRAM[addr&(prgRAMSize-1)], true
	}
	return c.prgROM[c.banks.prg[(addr>>14)&0x01]+int(addr&(prgBankSize-1))], true
}

// writePRG は CPU のアドレス $6000〜$FFFF に書く。$8000〜$FFFF への書き込みは ROM を変えず、マッパーのレジスタに届く。
// cycle は書き込んだ CPU サイクルの番号。
func (c *cartridge) writePRG(addr uint16, data byte, cycle uint64) {
	if addr < 0x8000 {
		if c.banks.prgRAMDisabled {
			return
		}
		c.prgRAM[addr&(prgRAMSize-1)] = data
		c.prgRAMDirty = true
		return
	}
	c.mapper.writeRegister(addr, data, cycle)
	c.banks = c.mapper.layout()
}

// readCHR は PPU のアドレス $0000〜$1FFF（パターンテーブル）を読む。
func (c *cartridge) readCHR(addr uint16) byte {
	return c.chr[c.chrIndex(addr)]
}

// writeCHR は PPU のアドレス $0000〜$1FFF に書く。CHR-ROM への書き込みは何も起きない。
func (c *cartridge) writeCHR(addr uint16, data byte) {
	if c.chrWritable {
		c.chr[c.chrIndex(addr)] = data
	}
}

// chrIndex は PPU のアドレス $0000〜$1FFF が CHR の何バイト目かを返す。
func (c *cartridge) chrIndex(addr uint16) int {
	return c.banks.chr[(addr>>12)&0x01] + int(addr&(chrBankSize-1))
}

// nametable は PPU のアドレス $2000〜$3EFF が、ミラーリングを考えるとどの面（0〜3）の何バイト目かを返す。
func (c *cartridge) nametable(addr uint16) (table int, offset int) {
	off := addr & 0x0FFF
	t := off >> 10
	switch c.banks.mirroring {
	case mirroringHorizontal:
		t >>= 1 // $2000=$2400、$2800=$2C00
	case mirroringVertical:
		t &= 0x01 // $2000=$2800、$2400=$2C00
	case mirroringFourScreen:
	case mirroringSingleA:
		t = 0
	case mirroringSingleB:
		t = 1
	}
	return int(t), int(off & 0x03FF)
}

// powerOnCopy は電源を入れた直後のカートリッジ（RAM と CHR-RAM が 0）を作る。ROM の中身は共有する。
func (c *cartridge) powerOnCopy() *cartridge {
	cp := &cartridge{header: c.header, prgROM: c.prgROM, chr: c.chr, chrWritable: c.chrWritable}
	if c.chrWritable {
		cp.chr = make([]byte, len(c.chr))
	}
	cp.mapper = c.mapper.powerOnCopy()
	cp.banks = cp.mapper.layout()
	return cp
}
