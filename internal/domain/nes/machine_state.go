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
//   - JSON で、部品の種類（nes・cpu・ppu・apu・bus）をキーにして部品ごとの状態を置く。キーは nes-go の状態のファイルと同じ
//   - 読み込むときは、電源を入れた直後の値を初期値にして、JSON にあるキーだけ上書きする。知らないキーは無視する
//   - 形式の版（stateVersion）は、キーの意味が変わって古い JSON を正しく読めなくなるときだけ上げる
//   - 外側の version・system・rom_sha256 はエミュレータの機能がこの JSON を包んで付けるので、ここには含めない。
//     別の ROM の状態でないかもエミュレータの機能が確かめる

// stateVersion は NES の状態の形式の版。これより新しい版は読み込みを断る。
const stateVersion = 1

// maxStateCycles は状態に入る CPU サイクル数（前の命令のサイクル数・止まるサイクル数）の上限。
// 1 命令（7）＋ OAMDMA（514）＋ DMC の DMA に余裕を見た値。これより大きいと、次の命令の前に PPU をその 3 倍進めることになる。
const maxStateCycles = 1024

var (
	// errStateFormat は状態の JSON が壊れているか、値が範囲外のときのエラー。
	errStateFormat = errors.New("broken NES state")
	// errStateVersion は状態の形式の版が、このプログラムの知らない版のときのエラー。
	errStateVersion = errors.New("unsupported NES state version")
)

// nesState は NES 全体の状態。
type nesState struct {
	Version int `json:"version"`
	// ROMSHA256 は nes-go の状態のファイルだけが持つ、PRG-ROM と CHR-ROM の SHA-256。あれば ROM が同じか確かめる。
	// 保存するときは書かない（ROM の印はエミュレータの機能が外側に付ける）
	ROMSHA256 string       `json:"rom_sha256,omitempty"`
	NES       machineState `json:"nes"`
	CPU       cpuState     `json:"cpu"`
	PPU       ppuState     `json:"ppu"`
	APU       apuState     `json:"apu"`
	Bus       busState     `json:"bus"`
}

// machineState は命令とフレームの区切りのどこにいるか。
type machineState struct {
	PPUDelayCycles  int  `json:"ppu_delay_cycle"`
	CPUBeforeCycles int  `json:"cpu_before_cycle"`
	FrameEnded      bool `json:"frame_ended"`
	Cycles          int  `json:"cpu_cycle"`
}

func (n *nes) state() nesState {
	return nesState{
		Version: stateVersion,
		NES: machineState{
			PPUDelayCycles:  n.ppuDelayCycles,
			CPUBeforeCycles: n.cpuBeforeCycles,
			FrameEnded:      n.frameEnded,
			Cycles:          n.cycles,
		},
		CPU: n.cpu.state(),
		PPU: n.ppu.state(),
		APU: n.apu.state(),
		Bus: n.bus.state(),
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
	// 電源を入れた直後の値を初期値にする。カートリッジの RAM も電源を入れた直後（0）にする
	s := newNES(n.bus.cart.powerOnCopy(), 0).state()
	s.Version = 0
	// ignore_writes が無い状態（nes-go のファイルなど）は、電源投入直後の期間を過ぎたものとして扱う
	s.PPU.IgnoreWrites = false
	// interrupt_poll が無い状態（nes-go と前の版のファイル）は、読み込んだ時点の線と I から決める（cpu.setState）
	s.CPU.InterruptPoll = nil
	// io_latch_decay が無い状態は、I/O ラッチの全ビットを入れ直した直後として扱う（ppu.setState）
	s.PPU.IOLatchDecay = nil
	// sprite_evaluation が無い状態は、スプライト評価を始める前として扱う（ppu.setState）
	s.PPU.SpriteEvaluation = nil
	s.PPU.SpriteFetch = nil
	s.PPU.SpriteZeroHitPending = false
	// address_bus が無い状態は、取得が前のドットで出したアドレスとする（ppu.setState）。data_access が無い状態は途中のものが無い
	s.PPU.AddressBus = nil
	s.PPU.DataAccess = nil
	// mask_delay・oam_corruption が無い状態は待っているものが無い
	s.PPU.MaskDelay = nil
	s.PPU.OAMCorruption = nil
	if err := json.Unmarshal(data, &s); err != nil {
		return fmt.Errorf("failed to load NES state: %w: %w", errStateFormat, err)
	}
	if s.Version < 1 {
		return fmt.Errorf("failed to load NES state, version is missing or invalid; version: %v: %w", s.Version, errStateFormat)
	}
	if s.Version > stateVersion {
		return fmt.Errorf("failed to load NES state, version is newer; version: %v, supported: 1-%v: %w", s.Version, stateVersion, errStateVersion)
	}
	if s.ROMSHA256 != "" && s.ROMSHA256 != hexenc.EncodeToString(n.bus.cart.hash[:]) {
		return fmt.Errorf("failed to load NES state, rom_sha256 mismatch: %w", machine.ErrStateForAnotherROM)
	}
	if err := s.validate(n.bus.cart.chrWritable); err != nil {
		return fmt.Errorf("failed to load NES state: %w: %w", errStateFormat, err)
	}

	// ここから先は失敗しない
	n.ppuDelayCycles = s.NES.PPUDelayCycles
	n.cpuBeforeCycles = s.NES.CPUBeforeCycles
	n.frameEnded = s.NES.FrameEnded
	n.cycles = s.NES.Cycles
	n.cpu.setState(s.CPU)
	n.ppu.setState(s.PPU)
	n.apu.setState(s.APU)
	n.bus.setState(s.Bus)
	return nil
}

// validate は値が範囲に入っているか、領域の大きさが合っているかを確かめる。
// chrWritable はカートリッジが CHR-RAM か（CHR-RAM のときだけ chr_ram を持つ）。
func (s *nesState) validate(chrWritable bool) error {
	return errors.Join(
		checkStateRange("nes.ppu_delay_cycle", s.NES.PPUDelayCycles, powerOnPPUDelayCycles),
		checkStateRange("nes.cpu_before_cycle", s.NES.CPUBeforeCycles, maxStateCycles),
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
