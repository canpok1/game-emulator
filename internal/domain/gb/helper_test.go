package gb

import (
	"fmt"
	"testing"
)

// buildROM は大きさ size（バイト）の ROM を作る。ヘッダのカートリッジの種類・ROM の大きさの値・GBC のフラグを入れ、
// ヘッダのチェックサムを正しい値にする。
func buildROM(t *testing.T, size int, cartridgeType, romSizeCode, cgbFlag byte) []byte {
	t.Helper()

	rom := make([]byte, size)
	if size < headerEnd {
		return rom
	}
	rom[headerCGBFlag] = cgbFlag
	rom[headerCartridgeType] = cartridgeType
	rom[headerROMSize] = romSizeCode
	rom[headerChecksum] = headerChecksumOf(rom)
	return rom
}

// recordingBus は 64KB がすべて RAM の、CPU のテスト用のバス（cpuBus）。M サイクルごとの読み書きを記録する。
type recordingBus struct {
	mem    [0x10000]byte
	cycles []string // M サイクルごとに "r-m addr val"・"-wm addr val"・"---"
}

func (b *recordingBus) read(addr uint16) byte {
	v := b.mem[addr]
	b.cycles = append(b.cycles, fmt.Sprintf("r-m %d %d", addr, v))
	return v
}

func (b *recordingBus) write(addr uint16, data byte) {
	b.mem[addr] = data
	b.cycles = append(b.cycles, fmt.Sprintf("-wm %d %d", addr, data))
}

func (b *recordingBus) idle() {
	b.cycles = append(b.cycles, "---")
}
