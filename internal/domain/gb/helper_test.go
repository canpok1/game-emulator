package gb

import "testing"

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
