package gb

import (
	"errors"
	"fmt"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

var _ machine.Battery = (*gb)(nil)

// errNoBattery は、電池付き RAM の無いカートリッジに .sav を戻そうとしたときのエラー。
var errNoBattery = errors.New("cartridge has no battery RAM")

// HasBattery は、カートリッジの種類（$0147）が電池付きで、外部 RAM か時計があるかを返す（machine.Battery）。
func (g *gb) HasBattery() bool {
	return g.bus.cart.battery() != nil
}

// BatteryRAM は電池で保たれるもの（外部 RAM と、MBC3 なら後ろに時計）の写しを返し、書き換わった印を消す（machine.Battery）。電池が無ければ nil。
func (g *gb) BatteryRAM() []byte {
	b := g.bus.cart.battery()
	if b == nil {
		return nil
	}
	return b.snapshot()
}

// LoadBatteryRAM は電池で保たれるものを data から戻す（machine.Battery）。大きさが違えば、変えずにエラーを返す。
func (g *gb) LoadBatteryRAM(data []byte) error {
	b := g.bus.cart.battery()
	if b == nil {
		return fmt.Errorf("failed to load battery RAM: %w", errNoBattery)
	}
	if err := b.restore(data); err != nil {
		return fmt.Errorf("failed to load battery RAM: %w", err)
	}
	return nil
}

// BatteryDirty は最後に BatteryRAM（か LoadBatteryRAM）を呼んでから、電池で保たれるものが書き換わったかを返す（machine.Battery）。
func (g *gb) BatteryDirty() bool {
	b := g.bus.cart.battery()
	return b != nil && b.changed()
}
