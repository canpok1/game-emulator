package gb

import (
	"errors"
	"fmt"
	"time"
)

// 仕様: docs/spec/gb/cartridge.md
//
// MBC ごとのバンク切り替えは cartridge_<MBC 名>.go に置く。

// ヘッダのアドレス（ROM の先頭からの位置）。
const (
	headerTitleStart    = 0x0134 // タイトル。ヘッダのチェックサムはここから計算する
	headerCGBFlag       = 0x0143 // GBC のフラグ
	headerCartridgeType = 0x0147 // カートリッジの種類
	headerROMSize       = 0x0148 // ROM の大きさ
	headerRAMSize       = 0x0149 // 外部 RAM の大きさ
	headerChecksum      = 0x014D // ヘッダのチェックサム（$0134〜$014C から計算する）
	headerEnd           = 0x0150 // ヘッダの終わりの次。ROM の長さはこれ以上
)

const (
	// cgbOnly は GBC のフラグのうち、GBC 専用のソフトの値。白黒の GB では動かないので断る。
	cgbOnly = 0xC0
	// romBankSize は ROM の 1 バンクの大きさ。ROM の大きさは romBankSize × 2 × 2^($0148 の値)。
	romBankSize = 0x4000
	// maxROMSizeCode は $0148 の値の最大（8MB）。これより大きい値（$52〜$54 など）は非公式の資料にしか無く、使われていないので断る。
	maxROMSizeCode = 0x08
	// cartridgeROMOnly は $0147 の「ROM だけ」（MBC なし）。
	cartridgeROMOnly = 0x00
	// romOnlySize は MBC の無いカートリッジの ROM の大きさ（$0000〜$7FFF）。
	romOnlySize = 0x8000
	// openBus は何もつながっていないアドレスを読んだときの値。
	openBus = 0xFF
)

var (
	// errROMTooShort は ROM がヘッダより短いときのエラー。
	errROMTooShort = errors.New("ROM is shorter than header")
	// errHeaderChecksum はヘッダのチェックサムが合わないときのエラー。
	errHeaderChecksum = errors.New("header checksum mismatch")
	// errCGBOnly は GBC 専用のソフトのときのエラー。
	errCGBOnly = errors.New("ROM is for Game Boy Color only")
	// errROMSize は ROM の大きさの値が使えないか、ファイルの大きさと合わないときのエラー。
	errROMSize = errors.New("invalid ROM size")
	// errUnsupportedCartridge はカートリッジの種類（MBC）に対応していないときのエラー。
	errUnsupportedCartridge = errors.New("unsupported cartridge type")
)

// cartridgeHeader はヘッダのうち使うもの。
type cartridgeHeader struct {
	cgbFlag       byte // $0143
	cartridgeType byte // $0147
	romSizeCode   byte // $0148
	ramSizeCode   byte // $0149（外部 RAM の大きさ）
}

// cartridge はカートリッジ。CPU から見た $0000〜$7FFF（ROM と MBC のレジスタ）と $A000〜$BFFF（外部 RAM）を受け持つ。
type cartridge interface {
	// read は addr（$0000〜$7FFF か $A000〜$BFFF）を読む。
	read(addr uint16) byte
	// write は addr（$0000〜$7FFF か $A000〜$BFFF）に書く。$0000〜$7FFF への書き込みは MBC のレジスタへの書き込み。
	write(addr uint16, data byte)
	// battery は電池で保たれるもの（.sav に読み書きするもの）を返す。電池が無ければ nil。
	battery() batteryStore
	// tick は 1 M サイクル進める（MBC3 の時計）。
	tick()
	// powerOnCopy は、同じ ROM を差した同じ種類のカートリッジの、電源を入れた直後のもの（RAM の中身は 0）を返す（ステートを読み込むときの初期値）。
	powerOnCopy() cartridge
	// state はステートに入れるカートリッジの状態を返す。
	state() cartridgeState
	// validateState は s がこのカートリッジの状態として読み込めるかを確かめる。
	validateState(s cartridgeState) error
	// setState は validateState を通った状態を戻す。
	setState(s cartridgeState)
}

// batteryStore は電池で保たれるもの（外部 RAM と MBC3 の時計）。.sav の中身に写し、.sav から戻す。
type batteryStore interface {
	// snapshot は .sav に書く中身を返し、書き換わった印を消す。
	snapshot() []byte
	// restore は .sav の中身を戻し、書き換わった印を消す。大きさが合わなければ、変えずにエラーを返す。
	restore(data []byte) error
	// changed は、最後に snapshot か restore を呼んでから書き換わったかを返す。
	changed() bool
}

// カートリッジの種類（$0147）。
const (
	cartridgeMBC1                 = 0x01
	cartridgeMBC1RAM              = 0x02
	cartridgeMBC1RAMBattery       = 0x03
	cartridgeMBC3TimerBattery     = 0x0F
	cartridgeMBC3TimerRAMBattery  = 0x10
	cartridgeMBC3                 = 0x11
	cartridgeMBC3RAM              = 0x12
	cartridgeMBC3RAMBattery       = 0x13
	cartridgeMBC5                 = 0x19
	cartridgeMBC5RAM              = 0x1A
	cartridgeMBC5RAMBattery       = 0x1B
	cartridgeMBC5Rumble           = 0x1C
	cartridgeMBC5RumbleRAM        = 0x1D
	cartridgeMBC5RumbleRAMBattery = 0x1E
)

// newCartridge は ROM のヘッダを読み、カートリッジの種類に合ったカートリッジを作る。
// now は MBC3 の時計が .sav から戻すときに、電源を切っていたあいだを進めるのに使う（nil なら進めない）。
func newCartridge(rom []byte, now func() time.Time) (cartridge, error) {
	h, err := parseHeader(rom)
	if err != nil {
		return nil, err
	}
	// MBC はバンク番号を ROM のバンク数（2 のべき乗）で切り捨てるので、ヘッダの大きさに合わせる
	rom = rom[:h.romSize()]
	t := h.cartridgeType
	switch t {
	case cartridgeROMOnly:
		return newROMOnly(rom), nil
	case cartridgeMBC1, cartridgeMBC1RAM, cartridgeMBC1RAMBattery:
		ram, err := newExtRAM(h.ramSizeCode, t != cartridgeMBC1, t == cartridgeMBC1RAMBattery)
		if err != nil {
			return nil, fmt.Errorf("failed to create MBC1 cartridge; type: %#02x: %w", t, err)
		}
		return newMBC1(rom, ram), nil
	case cartridgeMBC3TimerBattery, cartridgeMBC3TimerRAMBattery, cartridgeMBC3, cartridgeMBC3RAM, cartridgeMBC3RAMBattery:
		hasRAM := t == cartridgeMBC3TimerRAMBattery || t == cartridgeMBC3RAM || t == cartridgeMBC3RAMBattery
		hasBattery := t == cartridgeMBC3TimerBattery || t == cartridgeMBC3TimerRAMBattery || t == cartridgeMBC3RAMBattery
		// 電池は外部 RAM ではなく MBC3 が持つ（RAM の無い、時計だけの電池付きもあるため）
		ram, err := newExtRAM(h.ramSizeCode, hasRAM, false)
		if err != nil {
			return nil, fmt.Errorf("failed to create MBC3 cartridge; type: %#02x: %w", t, err)
		}
		hasClock := t == cartridgeMBC3TimerBattery || t == cartridgeMBC3TimerRAMBattery
		return newMBC3(rom, ram, hasClock, hasBattery, now), nil
	case cartridgeMBC5, cartridgeMBC5RAM, cartridgeMBC5RAMBattery, cartridgeMBC5Rumble, cartridgeMBC5RumbleRAM, cartridgeMBC5RumbleRAMBattery:
		hasRAM := t != cartridgeMBC5 && t != cartridgeMBC5Rumble
		ram, err := newExtRAM(h.ramSizeCode, hasRAM, t == cartridgeMBC5RAMBattery || t == cartridgeMBC5RumbleRAMBattery)
		if err != nil {
			return nil, fmt.Errorf("failed to create MBC5 cartridge; type: %#02x: %w", t, err)
		}
		rumble := t == cartridgeMBC5Rumble || t == cartridgeMBC5RumbleRAM || t == cartridgeMBC5RumbleRAMBattery
		return newMBC5(rom, ram, rumble), nil
	default:
		return nil, fmt.Errorf("failed to create cartridge, type is not supported; type: %#02x: %w", t, errUnsupportedCartridge)
	}
}

// batteryOf は、ram が電池で保たれるなら ram を、そうでなければ nil を返す。
func batteryOf(ram *extRAM) batteryStore {
	if ram.battery {
		return ram
	}
	return nil
}

// parseHeader は ROM のヘッダを読み、白黒の GB で動かせる ROM かを確かめる。
func parseHeader(rom []byte) (cartridgeHeader, error) {
	if len(rom) < headerEnd {
		return cartridgeHeader{}, fmt.Errorf("failed to read cartridge header; size: %d: %w", len(rom), errROMTooShort)
	}
	if got, want := rom[headerChecksum], headerChecksumOf(rom); got != want {
		return cartridgeHeader{}, fmt.Errorf("failed to read cartridge header; checksum: %#02x, computed: %#02x: %w", got, want, errHeaderChecksum)
	}
	h := cartridgeHeader{
		cgbFlag:       rom[headerCGBFlag],
		cartridgeType: rom[headerCartridgeType],
		romSizeCode:   rom[headerROMSize],
		ramSizeCode:   rom[headerRAMSize],
	}
	if h.cgbFlag == cgbOnly {
		return cartridgeHeader{}, fmt.Errorf("failed to read cartridge header; cgb flag: %#02x: %w", h.cgbFlag, errCGBOnly)
	}
	if h.romSizeCode > maxROMSizeCode {
		return cartridgeHeader{}, fmt.Errorf("failed to read cartridge header; rom size code: %#02x: %w", h.romSizeCode, errROMSize)
	}
	// ファイルがヘッダの大きさより短いと、ないバンクを読むことになるので断る。長いぶんは使わない（実機は ROM の大きさを確かめない）
	if want := h.romSize(); len(rom) < want {
		return cartridgeHeader{}, fmt.Errorf("failed to read cartridge header, file is smaller than header says; size: %d, header: %d: %w", len(rom), want, errROMSize)
	}
	return h, nil
}

// romSize はヘッダの ROM の大きさ（バイト）を返す。
func (h cartridgeHeader) romSize() int {
	return (romBankSize * 2) << h.romSizeCode
}

// headerChecksumOf は $0134〜$014C から計算したヘッダのチェックサムを返す。起動 ROM はこれが $014D と違うと止まる。
func headerChecksumOf(rom []byte) byte {
	var x byte
	for _, b := range rom[headerTitleStart:headerChecksum] {
		x = x - b - 1
	}
	return x
}

// romOnly は MBC の無いカートリッジ。32KB の ROM を $0000〜$7FFF にそのまま置く。外部 RAM は無い。
type romOnly struct {
	rom []byte
}

// newROMOnly は rom（32KB 以上。parseHeader で確かめたもの）を差した MBC の無いカートリッジを作る。32KB より後ろは使わない。
func newROMOnly(rom []byte) *romOnly {
	return &romOnly{rom: rom[:romOnlySize]}
}

// read は ROM を読む。外部 RAM（$A000〜$BFFF）は無いので openBus を返す。
func (c *romOnly) read(addr uint16) byte {
	if addr < romOnlySize {
		return c.rom[addr]
	}
	return openBus
}

// write は何もしない（MBC も外部 RAM も無い）。
func (*romOnly) write(uint16, byte) {}

// battery は nil を返す（外部 RAM が無い）。
func (*romOnly) battery() batteryStore {
	return nil
}

// tick は何もしない（時計が無い）。
func (*romOnly) tick() {}
