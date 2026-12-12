package gb

import (
	"errors"
	"fmt"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

var _ machine.Battery = (*gb)(nil)

// errNoBattery は、電池付き RAM の無いカートリッジに .sav を戻そうとしたときのエラー。
var errNoBattery = errors.New("cartridge has no battery RAM")

// HasBattery は、カートリッジの種類（$0147）が電池付きで、外部 RAM があるかを返す（machine.Battery）。
func (g *gb) HasBattery() bool {
	return g.bus.cart.battery() != nil
}

// BatteryRAM は電池付きの外部 RAM の写しを返し、書き換わった印を消す（machine.Battery）。電池が無ければ nil。
func (g *gb) BatteryRAM() []byte {
	ram := g.bus.cart.battery()
	if ram == nil {
		return nil
	}
	return ram.snapshot()
}

// LoadBatteryRAM は電池付きの外部 RAM の中身を data にする（machine.Battery）。大きさが違えば、変えずにエラーを返す。
func (g *gb) LoadBatteryRAM(data []byte) error {
	ram := g.bus.cart.battery()
	if ram == nil {
		return fmt.Errorf("failed to load battery RAM: %w", errNoBattery)
	}
	if err := ram.restore(data); err != nil {
		return fmt.Errorf("failed to load GB battery RAM: %w", err)
	}
	return nil
}

// BatteryDirty は最後に BatteryRAM（か LoadBatteryRAM）を呼んでから、電池付きの外部 RAM に書いたかを返す（machine.Battery）。
func (g *gb) BatteryDirty() bool {
	ram := g.bus.cart.battery()
	return ram != nil && ram.dirty
}
