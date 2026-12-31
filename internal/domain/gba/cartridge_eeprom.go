package gba

import (
	"encoding/binary"
	"fmt"
)

// 仕様: docs/spec/gba/cartridge.md の「EEPROM」

const (
	eepromSmall = 512
	eepromLarge = 8 << 10
	// eepromBlock は、1 回に読み書きするバイト数
	eepromBlock = 8

	// eepromSmallAddress・eepromLargeAddress は、大きさごとの、番地のビット数
	eepromSmallAddress = 6
	eepromLargeAddress = 14

	// eepromReadExtra・eepromWriteExtra は、頼むビット列の長さのうち、番地を除いた数（読むときは 2 + 1、書くときは 2 + 64 + 1）
	eepromReadExtra  = 3
	eepromWriteExtra = 67
	// eepromReplyBits は、読んだ値を返すビット列の長さ。意味の無い 4 ビットのあとに、値の 64 ビットが続く
	eepromReplyBits = 4 + eepromValueBits
	eepromValueBits = eepromBlock * 8

	// eepromFullROMMax より大きい ROM では、EEPROM は $0DFFFF00 から（ROM の場所の先頭から数えて eepromTailStart から）の 256 バイトだけに見える
	eepromFullROMMax = 16 << 20
	eepromTailStart  = 0x01FFFF00
)

// eeprom は EEPROM。1 ビットずつ、DMA3 で読み書きする。
//
// 大きさ（512 バイトか 8KB）は ROM からは分からない。戻した .sav の大きさか、最初に頼まれたビット列の長さの、早いほうで決める。それまでは 8KB としておく。
//
// アドレスを使わずビット列でやりとりし、つながる場所も SRAM・Flash と違うので、saveChip にはしない。
type eeprom struct {
	saveMemory
	// sized は、大きさが決まったか
	sized bool

	// request は受け取ったビット、left はビット列の残りの数。0 なら受け取っていない
	request []byte
	left    int
	// reply は返す値、replyLeft は残りのビット数
	reply     uint64
	replyLeft int
}

func newEEPROM() *eeprom {
	return &eeprom{saveMemory: newSaveMemory(eepromLarge)}
}

// restore は中身を data にする。大きさが決まっていなければ、data の大きさにする。
func (e *eeprom) restore(data []byte) error {
	if !e.sized && (len(data) == eepromSmall || len(data) == eepromLarge) {
		e.resize(len(data))
	}
	if err := e.saveMemory.restore(data); err != nil {
		return fmt.Errorf("failed to restore EEPROM: %w", err)
	}
	return nil
}

func (e *eeprom) resize(size int) {
	e.data = e.data[:size]
	e.sized = true
}

// begin は、length ビットのビット列を受け取り始める。
func (e *eeprom) begin(length int) {
	e.request = e.request[:0]
	e.left = length
}

// write は 1 ビットを受け取る。ビット列がそろったら、頼まれたことをする。
func (e *eeprom) write(bit byte) {
	if e.left == 0 {
		return
	}
	e.request = append(e.request, bit&1)
	e.left--
	if e.left == 0 {
		e.execute()
	}
}

// execute は、受け取ったビット列（読む：1・1・番地・0、書く：1・0・番地・値・0）のとおりに読み書きする。
func (e *eeprom) execute() {
	length := len(e.request)
	reading := length == eepromSmallAddress+eepromReadExtra || length == eepromLargeAddress+eepromReadExtra
	writing := length == eepromSmallAddress+eepromWriteExtra || length == eepromLargeAddress+eepromWriteExtra
	if (!reading && !writing) || e.request[0] != 1 || (e.request[1] == 1) != reading {
		return
	}
	width := length - eepromReadExtra
	if writing {
		width = length - eepromWriteExtra
	}
	if !e.sized {
		size := eepromLarge
		if width == eepromSmallAddress {
			size = eepromSmall
		}
		e.resize(size)
	}
	block := e.block(bitsValue(e.request[2 : 2+width]))
	if reading {
		e.reply = binary.BigEndian.Uint64(block)
		e.replyLeft = eepromReplyBits
		return
	}
	e.replyLeft = 0 // 前に読んだ値が残っていても、書いたあとは終わったことを表す 1 を返す
	binary.BigEndian.PutUint64(block, bitsValue(e.request[2+width:length-1]))
	e.dirty = true
}

// block は、番地 address の 8 バイトを返す。
func (e *eeprom) block(address uint64) []byte {
	off := int(address) * eepromBlock % len(e.data)
	return e.data[off : off+eepromBlock]
}

// bitsValue は、上位から順に並んだビットを数にする。
func bitsValue(bits []byte) uint64 {
	var v uint64
	for _, b := range bits {
		v = v<<1 | uint64(b)
	}
	return v
}

// read は 1 ビットを返す。返す値が無いときは 1（書き込みが終わっている）。
func (e *eeprom) read() uint32 {
	if e.replyLeft == 0 {
		return 1
	}
	e.replyLeft--
	if e.replyLeft >= eepromValueBits {
		return 0
	}
	return uint32(e.reply >> e.replyLeft & 1)
}

// eepromAt は、addr に EEPROM が見えるかを返す。
func (c *cartridge) eepromAt(addr uint32) bool {
	if c.eeprom == nil || regionOf(addr) != regionEEPROM {
		return false
	}
	return len(c.rom) <= eepromFullROMMax || addr%romWindow >= eepromTailStart
}
