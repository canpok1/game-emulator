package emulator

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// ステートのファイルは、ハードが作る JSON（Machine.SaveState）を外側で包み、どのハード・どの ROM の状態かを付ける。
// 形式は docs/development/state-format.md に書く。

const (
	// stateFormat はステートのファイルの format の値。
	stateFormat = "game-emulator-state"
	// stateVersion は外側の形式の版。ハードの中身の版はハードの JSON が持つ。
	stateVersion = 1
	// nesGoStateFormat は nes-go の状態のファイルの format の値。中身は NES の JSON と同じキーなので、NES にそのまま渡す。
	nesGoStateFormat = "nes-go-state"
)

var (
	// errStateFormat はステートのファイルではないか、壊れているときのエラー。
	errStateFormat = errors.New("not a state file or broken")
	// errStateVersion はステートのファイルの形式の版が、このプログラムの知らない版のときのエラー。
	errStateVersion = errors.New("unsupported state file version")
	// errStateForAnotherSystem はステートのファイルが、いま動かしているハードのものではないときのエラー。
	// 別の ROM のものだったときは machine.ErrStateForAnotherROM。
	errStateForAnotherSystem = errors.New("state file is for another system")
)

// stateFile はステートのファイル全体。
type stateFile struct {
	Format    string          `json:"format"`
	Version   int             `json:"version"`
	System    machine.System  `json:"system"`
	ROMSHA256 string          `json:"rom_sha256"`
	Machine   json.RawMessage `json:"machine"`
}

// romSHA256 は ROM ファイルの中身全体の SHA-256（16 進の小文字）。
func romSHA256(rom []byte) string {
	sum := sha256.Sum256(rom)
	return hex.EncodeToString(sum[:])
}

// SaveState は m の状態を、ハード（m.Info().System）と ROM（ファイルの中身全体）の印を付けたステートのファイルの中身にする。
func SaveState(m machine.Machine, rom []byte) ([]byte, error) {
	system := m.Info().System
	inner, err := m.SaveState()
	if err != nil {
		return nil, fmt.Errorf("failed to save state; system: %v: %w", system, err)
	}
	f := stateFile{Format: stateFormat, Version: stateVersion, System: system, ROMSHA256: romSHA256(rom), Machine: inner}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("failed to encode state: %w", err)
	}
	return append(data, '\n'), nil
}

// LoadState はステートのファイルの中身から m の状態を戻す。いま動かしているハードと ROM のファイルだけを受け付け、
// 失敗したときは状態を変えない。
//
// nes-go の状態のファイル（format が nes-go-state）も読める。中身は NES の JSON と同じキーなので NES にそのまま渡し、
// ROM が同じかは NES が中の rom_sha256（nes-go の決め方）で確かめるので、rom_sha256 の無いファイルは断る。
// nes-go の形式を知っているのはここだけにする（ハードの中身は NES が読む）。
func LoadState(m machine.Machine, rom []byte, data []byte) error {
	system := m.Info().System
	var f stateFile
	if err := json.Unmarshal(data, &f); err != nil {
		return fmt.Errorf("failed to load state: %w: %w", errStateFormat, err)
	}

	if f.Format == nesGoStateFormat {
		if system != machine.SystemNES {
			return fmt.Errorf("failed to load state, nes-go state is only for NES; system: %v: %w", system, errStateForAnotherSystem)
		}
		if f.ROMSHA256 == "" {
			return fmt.Errorf("failed to load nes-go state, rom_sha256 is missing: %w", errStateFormat)
		}
		if err := m.LoadState(data); err != nil {
			return fmt.Errorf("failed to load nes-go state: %w", err)
		}
		return nil
	}

	switch {
	case f.Format != stateFormat:
		return fmt.Errorf("failed to load state, format is unknown; format: %q: %w", f.Format, errStateFormat)
	case f.Version < 1:
		return fmt.Errorf("failed to load state, version is missing or invalid; version: %v: %w", f.Version, errStateFormat)
	case f.Version > stateVersion:
		return fmt.Errorf("failed to load state, version is newer; version: %v, supported: 1-%v: %w", f.Version, stateVersion, errStateVersion)
	case f.System != system:
		return fmt.Errorf("failed to load state, system mismatch; want: %v, got: %v: %w", system, f.System, errStateForAnotherSystem)
	case f.ROMSHA256 != romSHA256(rom):
		return fmt.Errorf("failed to load state, rom mismatch; system: %v: %w", system, machine.ErrStateForAnotherROM)
	case len(f.Machine) == 0:
		return fmt.Errorf("failed to load state, machine is missing: %w", errStateFormat)
	}
	if err := m.LoadState(f.Machine); err != nil {
		return fmt.Errorf("failed to load state; system: %v: %w", system, err)
	}
	return nil
}
