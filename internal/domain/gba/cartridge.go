package gba

import "fmt"

// 仕様: docs/spec/gba/cartridge.md

const (
	// headerSize は ROM のヘッダの大きさ
	headerSize = 0xC0
	// romWindow は、1 つのウェイトステートの場所の大きさ（ROM の最大の大きさ）
	romWindow = 32 << 20
	romAlign  = 4
)

// cartridge はカートリッジ。
type cartridge struct {
	// rom は ROM の中身（4 の倍数の長さ）
	rom []byte
}

func newCartridge(rom []byte) (*cartridge, error) {
	if len(rom) < headerSize {
		return nil, fmt.Errorf("failed to read GBA ROM, too short; size: %d, required: %d", len(rom), headerSize)
	}
	if len(rom) > romWindow {
		return nil, fmt.Errorf("failed to read GBA ROM, too large; size: %d, limit: %d", len(rom), romWindow)
	}
	// 32 ビットで読んでも終わりを越えないように、長さを 4 の倍数にそろえた写しを持つ
	aligned := make([]byte, (len(rom)+romAlign-1)/romAlign*romAlign)
	copy(aligned, rom)
	return &cartridge{rom: aligned}, nil
}

// readSRAM は、カートリッジの SRAM の場所を読む。セーブはまだ無いので、何もつながっていない値を返す。
func (*cartridge) readSRAM(uint32) byte {
	return 0xFF
}

// writeSRAM は、カートリッジの SRAM の場所に書く。セーブはまだ無いので何もしない。
func (*cartridge) writeSRAM(uint32, byte) {}
