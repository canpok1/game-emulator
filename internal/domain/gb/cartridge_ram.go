package gb

import (
	"errors"
	"fmt"
)

// 仕様: docs/spec/gb/cartridge.md の「共通」「ROM と RAM の大きさ」

const (
	// extRAMBankSize は外部 RAM の 1 バンクの大きさ（$A000〜$BFFF）。
	extRAMBankSize = 0x2000
	// ramEnableValue は、$0000〜$1FFF に書くと外部 RAM を使えるようにする値（下位 4 ビット）。
	ramEnableValue = 0x0A
)

// ramSizes は $0149 の値ごとの外部 RAM の大きさ（$00 から順に）。$01 は Pan Docs で「使われていない」とされる値で、RAM が無いものとして扱う。
var ramSizes = [...]int{0, 0, 0x2000, 0x8000, 0x20000, 0x10000}

var (
	// errRAMSize は外部 RAM の大きさの値が使えないときのエラー。
	errRAMSize = errors.New("invalid RAM size")
	// errBatterySize は戻そうとした電池付き RAM の大きさが、カートリッジの外部 RAM と違うときのエラー。
	errBatterySize = errors.New("battery RAM size mismatch")
)

// extRAM はカートリッジの外部 RAM（$A000〜$BFFF にバンクで出す）。
type extRAM struct {
	data    []byte
	enabled bool // $0000〜$1FFF に $xA を書いて使えるようにした
	battery bool // 電池で保たれる（.sav に書く。大きさが 0 なら false）
	dirty   bool // 最後に写すか戻してから書き換わった
}

// newExtRAM はヘッダの RAM の大きさの値 code の外部 RAM を作る。hasRAM が false（種類の名前に RAM が無い）なら、
// code を見ずに大きさ 0 にする（実機は使わない値なので）。battery は種類の名前に電池があるか。
func newExtRAM(code byte, hasRAM, battery bool) (*extRAM, error) {
	if !hasRAM {
		return &extRAM{}, nil
	}
	if int(code) >= len(ramSizes) {
		return nil, fmt.Errorf("failed to create external RAM; ram size code: %#02x: %w", code, errRAMSize)
	}
	size := ramSizes[code]
	return &extRAM{data: make([]byte, size), battery: battery && size > 0}, nil
}

// setEnable は $0000〜$1FFF への書き込みで、外部 RAM を使えるかを決める。
func (r *extRAM) setEnable(v byte) {
	r.enabled = v&0x0F == ramEnableValue
}

// offset は、バンク bank の $A000〜$BFFF のアドレス addr が指す外部 RAM の中の位置を返す。ないバンクは RAM の大きさで折り返す。
func (r *extRAM) offset(bank int, addr uint16) int {
	return (bank*extRAMBankSize + int(addr-extRAMStart)) % len(r.data)
}

// read はバンク bank の addr を読む。使えないとき・RAM が無いときは openBus。
func (r *extRAM) read(bank int, addr uint16) byte {
	if !r.enabled || len(r.data) == 0 {
		return openBus
	}
	return r.data[r.offset(bank, addr)]
}

// write はバンク bank の addr に書く。使えないとき・RAM が無いときは無視する。
func (r *extRAM) write(bank int, addr uint16, data byte) {
	if !r.enabled || len(r.data) == 0 {
		return
	}
	r.data[r.offset(bank, addr)] = data
	r.dirty = true
}

// changed は、最後に snapshot か restore を呼んでから書き換わったかを返す（batteryStore）。
func (r *extRAM) changed() bool {
	return r.dirty
}

// snapshot は中身の写しを返し、書き換わった印を消す（batteryStore）。
func (r *extRAM) snapshot() []byte {
	r.dirty = false
	return append([]byte(nil), r.data...)
}

// restore は中身を data にする。大きさが違えば変えずにエラーを返す（batteryStore）。
func (r *extRAM) restore(data []byte) error {
	if len(data) != len(r.data) {
		return fmt.Errorf("failed to restore external RAM; got: %d, want: %d: %w", len(data), len(r.data), errBatterySize)
	}
	copy(r.data, data)
	r.dirty = false
	return nil
}
