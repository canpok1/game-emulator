package nes

// 仕様: docs/spec/nes/apu.md

// lengthTable は長さカウンタのロード値の表（docs/spec/nes/apu.md の「長さカウンタ」）
var lengthTable = [32]byte{
	10, 254, 20, 2, 40, 4, 80, 6, 160, 8, 60, 10, 14, 12, 26, 14,
	12, 16, 24, 18, 48, 20, 96, 22, 192, 24, 72, 26, 16, 28, 32, 30,
}

// apuLengthCounter はチャンネルの長さカウンタ。0 になるとチャンネルは無音になる
type apuLengthCounter struct {
	enabled bool // $4015 で有効にされているか
	halt    bool // 長さカウンタの停止フラグ（1 なら減らない）
	counter byte
}

// newAPULengthCounter は電源投入時の長さカウンタ（無効・値 0）を作る。
func newAPULengthCounter() *apuLengthCounter {
	return &apuLengthCounter{}
}

// setEnabled は $4015 の書き込み。無効にすると値が 0 になる
func (l *apuLengthCounter) setEnabled(enabled bool) {
	l.enabled = enabled
	if !enabled {
		l.counter = 0
	}
}

// setHalt は停止フラグを設定する
func (l *apuLengthCounter) setHalt(halt bool) {
	l.halt = halt
}

// load は表の番号（$4003 などの bit 3〜7）から値をロードする。チャンネルが無効ならロードしない
func (l *apuLengthCounter) load(index byte) {
	if !l.enabled {
		return
	}
	l.counter = lengthTable[index&0x1F]
}

// clock はフレームカウンタの半フレームで呼ぶ。停止フラグが 0 で値が 0 より大きければ 1 減らす
func (l *apuLengthCounter) clock() {
	if l.halt || l.counter == 0 {
		return
	}
	l.counter--
}

// value はいまの値
func (l *apuLengthCounter) value() byte {
	return l.counter
}

// isActive は値が 0 より大きいか（$4015 の読み出しのビット）
func (l *apuLengthCounter) isActive() bool {
	return l.counter > 0
}
