package nes

import (
	hexenc "encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// ステート（状態の保存と読み込み）。形式は docs/development/state-format.md に書く。
//
//   - JSON で、部品の種類（nes・cpu・ppu・apu・bus・mapper）をキーにして部品ごとの状態を置く。キーは英語の snake_case
//   - 読み込むときは、電源を入れた直後の値を初期値にして、JSON にあるキーだけ上書きする。知らないキーは無視する
//   - 形式の版（stateVersion）は、キーの意味が変わって古い JSON を正しく読めなくなるときだけ上げる
//   - 外側の version・system・rom_sha256 はエミュレータの機能がこの JSON を包んで付けるので、ここには含めない。
//     別の ROM の状態でないかもエミュレータの機能が確かめる

// stateVersion は NES の状態の形式の版。この版だけを読む（古い版と nes-go の状態のファイルは読まない）。
const stateVersion = 2

var (
	// errStateFormat は状態の JSON が壊れているか、値が範囲外のときのエラー。
	errStateFormat = errors.New("broken NES state")
	// errStateVersion は状態の形式の版が、このプログラムの知らない版のときのエラー。
	errStateVersion = errors.New("unsupported NES state version")
)

// nesState は NES 全体の状態。
type nesState struct {
	Version int          `json:"version"`
	NES     machineState `json:"nes"`
	CPU     cpuState     `json:"cpu"`
	PPU     ppuState     `json:"ppu"`
	APU     apuState     `json:"apu"`
	Bus     busState     `json:"bus"`
	Mapper  mapperState  `json:"mapper"`
}

// machineState は命令とフレームの区切りのどこにいるか。
type machineState struct {
	PPUDelayCycles int  `json:"ppu_delay_cycle"`
	FrameEnded     bool `json:"frame_ended"`
	Cycles         int  `json:"cpu_cycle"`
}

func (n *nes) state() nesState {
	// 先送りしている PPU の計算は VRAM も変えうるので、どの部品の状態を写すより先に済ませる
	n.ppu.catchUp()
	return nesState{
		Version: stateVersion,
		NES: machineState{
			PPUDelayCycles: n.ppuDelayCycles,
			FrameEnded:     n.frameEnded,
			Cycles:         n.cycles,
		},
		CPU:    n.cpu.state(),
		PPU:    n.ppu.state(),
		APU:    n.apu.state(),
		Bus:    n.bus.state(),
		Mapper: n.bus.cart.mapper.state(),
	}
}

// SaveState はいまの状態を JSON にする。RunFrame の合間に呼ぶ。
// RunFrame はフレームを描き終えたところで返るので、読み込んだあとの次の RunFrame の入力から続きを再生できる。
func (n *nes) SaveState() ([]byte, error) {
	data, err := json.MarshalIndent(n.state(), "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to encode NES state: %w", err)
	}
	return data, nil
}

// LoadState は SaveState が作った JSON から状態を戻す。失敗したときは状態を変えない。
func (n *nes) LoadState(data []byte) error {
	// 版を先に確かめる（古い版はキーの形が違い、読むと壊れたものに見えるため）
	var v struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return fmt.Errorf("failed to load NES state: %w: %w", errStateFormat, err)
	}
	if v.Version < 1 {
		return fmt.Errorf("failed to load NES state, version is missing or invalid; version: %v: %w", v.Version, errStateFormat)
	}
	if v.Version < stateVersion {
		return fmt.Errorf("failed to load NES state, version is old; version: %v, supported: %v: %w", v.Version, stateVersion, machine.ErrStateTooOld)
	}
	if v.Version > stateVersion {
		return fmt.Errorf("failed to load NES state, version is newer; version: %v, supported: %v: %w", v.Version, stateVersion, errStateVersion)
	}
	// 電源を入れた直後の値を初期値にする。カートリッジの RAM も電源を入れた直後（0）にする
	s := newNES(n.bus.cart.powerOnCopy(), 0).state()
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("failed to load NES state: %w: %w", errStateFormat, err)
	}
	if err := errors.Join(s.validate(n.bus.cart.chrWritable), n.bus.cart.mapper.validateState(s.Mapper)); err != nil {
		return fmt.Errorf("failed to load NES state: %w: %w", errStateFormat, err)
	}

	// ここから先は失敗しない
	n.ppuDelayCycles = s.NES.PPUDelayCycles
	n.frameEnded = s.NES.FrameEnded
	n.cycles = s.NES.Cycles
	n.cpu.setState(s.CPU)
	n.ppu.setState(s.PPU)
	n.apu.setState(s.APU)
	n.bus.cart.mapper.setState(s.Mapper)
	n.bus.setState(s.Bus) // マッパーの状態を戻してから（バンクの配置を写し直すため）
	return nil
}

// validate は値が範囲に入っているか、領域の大きさが合っているかを確かめる。
// chrWritable はカートリッジが CHR-RAM か（CHR-RAM のときだけ chr_ram を持つ）。
func (s *nesState) validate(chrWritable bool) error {
	return errors.Join(
		checkStateRange("nes.ppu_delay_cycle", s.NES.PPUDelayCycles, powerOnPPUDelayCycles),
		checkStateRange("nes.cpu_cycle", s.NES.Cycles, math.MaxInt),
		s.PPU.validate(),
		s.APU.validate(),
		s.Bus.validate(chrWritable),
	)
}

// checkStateRange は状態の値が 0〜maxValue に入っているかを確かめる。範囲外の値をそのまま使うと、表を引くところで範囲外になる。
func checkStateRange(key string, v, maxValue int) error {
	if v < 0 || v > maxValue {
		return fmt.Errorf("failed to validate NES state, value is out of range; key: %v, value: %v, max: %v", key, v, maxValue)
	}
	return nil
}

// checkStateSize は状態のバイト列の大きさを確かめる。
func checkStateSize(key string, b []byte, size int) error {
	if len(b) != size {
		return fmt.Errorf("failed to validate NES state, size mismatch; key: %v, want: %v, got: %v", key, size, len(b))
	}
	return nil
}

// hexBytes は JSON では 16 進の文字列（"00ff..."、1 バイト 2 文字）で表すバイト列。
type hexBytes []byte

// MarshalJSON は 16 進の文字列にする。
func (h hexBytes) MarshalJSON() ([]byte, error) {
	data, err := json.Marshal(hexenc.EncodeToString(h))
	if err != nil {
		return nil, fmt.Errorf("failed to encode hex bytes: %w", err)
	}
	return data, nil
}

// UnmarshalJSON は 16 進の文字列を読む。
func (h *hexBytes) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("failed to decode hex bytes: %w", err)
	}
	b, err := hexenc.DecodeString(s)
	if err != nil {
		return fmt.Errorf("failed to decode hex bytes: %w", err)
	}
	*h = b
	return nil
}
