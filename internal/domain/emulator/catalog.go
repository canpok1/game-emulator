package emulator

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// errUnknownROM は、登録したどのハードの ROM でもないときのエラー。
var errUnknownROM = errors.New("unknown ROM")

// Catalog は登録したハードの Factory の表。ROM を開くときに、どのハードのものかを判定する。
type Catalog struct {
	factories []machine.Factory
}

// NewCatalog は factories を登録した Catalog を作る。判定は登録した順に行う。
func NewCatalog(factories ...machine.Factory) *Catalog {
	return &Catalog{factories: factories}
}

// Open は ROM（name はファイル名、rom は中身）を判定し、そのハードの電源を入れた Machine を返す。
func (c *Catalog) Open(name string, rom []byte, opts machine.Options) (machine.Machine, machine.System, error) {
	for _, f := range c.factories {
		if !f.Detect(name, rom) {
			continue
		}
		m, err := f.New(rom, opts)
		if err != nil {
			return nil, "", fmt.Errorf("failed to open ROM; name: %v, system: %v: %w", name, f.System(), err)
		}
		return m, f.System(), nil
	}
	return nil, "", fmt.Errorf("failed to open ROM, no system detects it; name: %v: %w", name, errUnknownROM)
}

// Extensions は、登録したハードの ROM の拡張子（「.nes」のように点から、小文字）を、登録した順に返す。
func (c *Catalog) Extensions() []string {
	var exts []string
	for _, f := range c.factories {
		exts = append(exts, f.Extensions()...)
	}
	return exts
}

// IsROMName は、ファイル名の拡張子が登録したハードのどれかの ROM の拡張子かを返す（大文字小文字は問わない）。
func (c *Catalog) IsROMName(name string) bool {
	ext := strings.ToLower(filepath.Ext(name))
	for _, f := range c.factories {
		if slices.Contains(f.Extensions(), ext) {
			return true
		}
	}
	return false
}

// Check は ROM を開けるかを確かめ、ハードの種類を返す。開けないときは理由のエラーを返す（ROM の一覧に理由を出すため）。
func (c *Catalog) Check(name string, rom []byte) (machine.System, error) {
	_, system, err := c.Open(name, rom, machine.Options{})
	return system, err
}

// IsUnknownROM は、err がどのハードの ROM でもないことによるものかを返す。
func IsUnknownROM(err error) bool {
	return errors.Is(err, errUnknownROM)
}
