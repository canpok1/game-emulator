package gba

// 仕様: docs/spec/gba/cartridge.md の「Flash」

const (
	flashBankSize   = 64 << 10
	flashSectorSize = 4 << 10

	// flashUnlock1・flashUnlock2 は、コマンドの前に順に決まった値（$AA・$55）を書く場所
	flashUnlock1      = 0x5555
	flashUnlock2      = 0x2AAA
	flashUnlock1Value = 0xAA
	flashUnlock2Value = 0x55
)

// コマンド。
const (
	flashEnterID     = 0x90
	flashLeaveID     = 0xF0
	flashErase       = 0x80
	flashEraseChip   = 0x10
	flashEraseSector = 0x30
	flashWrite       = 0xA0
	flashSelectBank  = 0xB0
)

// flashState は、次の書き込みを何とみなすか。
type flashState uint8

const (
	flashReady     flashState = iota
	flashUnlocking            // $5555 に $AA を書いた
	flashCommand              // 続けて $2AAA に $55 を書いた。次はコマンド
	flashData                 // 次は、書き込む値
	flashBank                 // 次は、バンクの番号
)

// flash は Flash メモリ。消去と書き込みはすぐ終わる。
type flash struct {
	saveMemory
	state flashState
	// erasing は、消去のコマンドの 1 つ目（flashErase）を受け取ったか。2 つ目も $AA・$55 から始まるので、state とは別に、次のコマンドまで覚えておく
	erasing bool
	// showID は、先頭の 2 バイトに、メーカーとチップの番号を出しているか
	showID bool
	bank   uint32
}

func newFlash(size int) *flash {
	return &flash{saveMemory: newSaveMemory(size)}
}

// id は、メーカーとチップの番号を返す。64KB はパナソニック、128KB は三洋のもの。
func (f *flash) id() [2]byte {
	if len(f.data) > flashBankSize {
		return [2]byte{0x62, 0x13}
	}
	return [2]byte{0x32, 0x1B}
}

func (f *flash) read(addr uint32) byte {
	off := addr % flashBankSize
	if f.showID && off < 2 {
		return f.id()[off]
	}
	return f.data[f.bank*flashBankSize+off]
}

func (f *flash) write(addr uint32, v byte) {
	off := addr % flashBankSize
	state := f.state
	f.state = flashReady
	switch {
	case state == flashData:
		f.set(f.bank*flashBankSize+off, v)
	case state == flashBank:
		if off == 0 {
			f.bank = uint32(v) % uint32(len(f.data)/flashBankSize)
		}
	case state == flashReady && off == flashUnlock1 && v == flashUnlock1Value:
		f.state = flashUnlocking
	case state == flashReady && off == flashUnlock1 && v == flashLeaveID:
		f.showID, f.erasing = false, false
	case state == flashUnlocking && off == flashUnlock2 && v == flashUnlock2Value:
		f.state = flashCommand
	case state == flashCommand:
		f.command(off, v)
	}
}

// command は、コマンド v を実行する。
func (f *flash) command(off uint32, v byte) {
	erasing := f.erasing
	f.erasing = false
	if erasing && v == flashEraseSector {
		f.erase(f.bank*flashBankSize+off&^(flashSectorSize-1), flashSectorSize)
		return
	}
	if off != flashUnlock1 {
		return
	}
	switch v {
	case flashEnterID:
		f.showID = true
	case flashLeaveID:
		f.showID = false
	case flashErase:
		f.erasing = true
	case flashEraseChip:
		if erasing {
			f.erase(0, uint32(len(f.data)))
		}
	case flashWrite:
		f.state = flashData
	case flashSelectBank:
		if len(f.data) > flashBankSize {
			f.state = flashBank
		}
	}
}

// erase は、start から size バイトを、何も書いていない値にする。
func (f *flash) erase(start, size uint32) {
	for off := start; off < start+size; off++ {
		f.set(off, erasedByte)
	}
}
