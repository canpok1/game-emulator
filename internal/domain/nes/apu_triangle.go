package nes

// 仕様: docs/spec/nes/apu.md

// triangleSequence は三角波の 32 ステップの出力（docs/spec/nes/apu.md の「三角波」）
var triangleSequence = [32]byte{
	15, 14, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 0,
	0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15,
}

// apuTriangle は三角波のチャンネル（線形カウンタを含む）
type apuTriangle struct {
	step        byte   // シーケンサの位置（0〜31）
	timerPeriod uint16 // タイマーの周期 t（11 ビット）
	timerValue  uint16

	length *apuLengthCounter

	control      bool // 線形カウンタの制御フラグ（長さカウンタの停止と兼用）
	linearReload byte // 線形カウンタのリロード値
	linearValue  byte
	reloadFlag   bool // 線形カウンタのリロードフラグ
}

// newAPUTriangle は三角波のチャンネルを作る。length はこのチャンネルの長さカウンタ
func newAPUTriangle(length *apuLengthCounter) *apuTriangle {
	return &apuTriangle{length: length}
}

// writeLinearCounter は $4008（CRRR RRRR）
func (t *apuTriangle) writeLinearCounter(data byte) {
	t.control = (data & 0x80) == 0x80
	t.length.setHalt(t.control)
	t.linearReload = data & 0x7F
}

// writeTimerLow は $400A（タイマーの下位 8 ビット）
func (t *apuTriangle) writeTimerLow(data byte) {
	t.timerPeriod = (t.timerPeriod & 0x0700) | uint16(data)
}

// writeTimerHigh は $400B（LLLL LTTT）。長さカウンタをロードし、線形カウンタのリロードフラグを立てる
func (t *apuTriangle) writeTimerHigh(data byte) {
	t.timerPeriod = (t.timerPeriod & 0x00FF) | (uint16(data&0x07) << 8)
	t.length.load(data >> 3)
	t.reloadFlag = true
}

// clockTimer は CPU サイクルごとに呼ぶ（矩形波と違い APU サイクルではない）。
// タイマーが 0 から t に戻るときに、長さカウンタと線形カウンタがどちらも 0 でなければシーケンサを進める。
// シーケンサを進めたとき（出力が変わりうるとき）だけ true を返す
func (t *apuTriangle) clockTimer() bool {
	if t.timerValue > 0 {
		t.timerValue--
		return false
	}
	t.timerValue = t.timerPeriod
	if t.running() {
		t.step = (t.step + 1) & 0x1F
		return true
	}
	return false
}

// clockQuarterFrame は四分フレームで呼ぶ（線形カウンタ）
func (t *apuTriangle) clockQuarterFrame() {
	if t.reloadFlag {
		t.linearValue = t.linearReload
	} else if t.linearValue > 0 {
		t.linearValue--
	}
	if !t.control {
		t.reloadFlag = false
	}
}

// triangleUltrasonicOutput は周期が可聴域を超えるときに出す値。実機ではフィルタで平均され、振幅の半分ほどの一定値になる
const triangleUltrasonicOutput = 7

// isUltrasonic は、周期が可聴域を超えていて一定の値（triangleUltrasonicOutput）を出すか
func (t *apuTriangle) isUltrasonic() bool {
	return t.timerPeriod < 2
}

// output はミキサーへ出す値（0〜15）。
//   - シーケンサが止まっているあいだは、止まった位置の値を出し続ける（0 にすると止めるたびにプツッと鳴る）
//   - 周期 t が 0・1（約 55.9 kHz・28 kHz）のときは一定の値を出す。48 kHz への間引きは平均をとるだけなので、
//     そのまま出すと折り返して可聴域の高い音になるため（周期 0 を書いて三角波を止めるゲームがある）
func (t *apuTriangle) output() byte {
	if t.isUltrasonic() {
		return triangleUltrasonicOutput
	}
	return triangleSequence[t.step]
}
