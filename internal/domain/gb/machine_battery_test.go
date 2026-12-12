package gb

import (
	"bytes"
	"errors"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// newBatteryGB は、MBC1+RAM+電池（RAM 8KB）か、電池が無いなら ROM だけのカートリッジを差した GB を作る。
func newBatteryGB(t *testing.T, battery bool) *gb {
	t.Helper()

	cartType := byte(cartridgeROMOnly)
	if battery {
		cartType = cartridgeMBC1RAMBattery
	}
	rom := buildROM(t, 0x8000, cartType, 0x00, 0x00)
	if battery {
		rom[headerRAMSize] = 0x02
		rom[headerChecksum] = headerChecksumOf(rom)
	}
	m, err := Factory{}.New(rom, machine.Options{})
	if err != nil {
		t.Fatalf("failed to create GB: %v", err)
	}
	return m.(*gb)
}

func TestBattery(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		battery   bool
		load      []byte // nil でなければ LoadBatteryRAM で戻す
		write     bool   // RAM を使えるようにして $A000 に $5A を書く（load より前）
		wantHas   bool
		wantErr   error
		wantDirty bool
		wantRAM0  byte // BatteryRAM の先頭
	}{
		{name: "when cartridge has no battery, HasBattery is false", wantHas: false},
		{name: "when cartridge has no battery, LoadBatteryRAM returns error", load: make([]byte, 0x2000), wantErr: errNoBattery},
		{name: "when cartridge has battery and nothing is written, it is not dirty", battery: true, wantHas: true},
		{name: "when RAM is written, it is dirty and BatteryRAM has the value", battery: true, write: true, wantHas: true, wantDirty: true, wantRAM0: 0x5A},
		{name: "when .sav of right size is loaded, RAM has its value", battery: true, load: bytes.Repeat([]byte{0x33}, 0x2000), wantHas: true, wantRAM0: 0x33},
		{name: "when .sav of wrong size is loaded, return error and RAM is not changed", battery: true, load: bytes.Repeat([]byte{0x33}, 0x100), wantHas: true, wantErr: errBatterySize},
		{
			name: "when .sav is loaded after RAM is written, it is not dirty", battery: true, write: true, load: bytes.Repeat([]byte{0x33}, 0x2000),
			wantHas: true, wantRAM0: 0x33,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newBatteryGB(t, tt.battery)
			if got := g.HasBattery(); got != tt.wantHas {
				t.Errorf("wrong HasBattery\nwant:%v\ngot :%v", tt.wantHas, got)
			}
			if tt.write {
				g.bus.write(0x0000, 0x0A)
				g.bus.write(0xA000, 0x5A)
			}
			if tt.load != nil {
				if err := g.LoadBatteryRAM(tt.load); !errors.Is(err, tt.wantErr) {
					t.Fatalf("wrong error\nwant:%v\ngot :%v", tt.wantErr, err)
				}
			}
			if got := g.BatteryDirty(); got != tt.wantDirty {
				t.Errorf("wrong BatteryDirty\nwant:%v\ngot :%v", tt.wantDirty, got)
			}
			if !tt.wantHas {
				return
			}
			ram := g.BatteryRAM()
			if ram[0] != tt.wantRAM0 {
				t.Errorf("wrong battery RAM\nwant:%#02x\ngot :%#02x", tt.wantRAM0, ram[0])
			}
			if g.BatteryDirty() {
				t.Errorf("battery RAM is still dirty after BatteryRAM")
			}
		})
	}
}
