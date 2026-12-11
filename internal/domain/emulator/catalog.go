package emulator

import (
	"errors"
	"fmt"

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
