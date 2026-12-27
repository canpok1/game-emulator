package nes

// 仕様: docs/spec/nes/apu.md

// noisePeriodTable はノイズのタイマーの周期（NTSC、CPU サイクル）。docs/spec/nes/apu.md の「ノイズ」
var noisePeriodTable = [16]uint16{
	4, 8, 16, 32, 64, 96, 128, 160, 202, 254, 380, 508, 762, 1016, 2034, 4068,
}

// apuNoise はノイズのチャンネル（エンベロープを含む）
type apuNoise struct {
	mode        bool   // 短周期モード（$400E の bit 7）
	timerPeriod uint16 // シフトレジスタを進める間隔（CPU サイクル）
	timerValue  uint16
	shift       uint16 // 15 ビットの LFSR

	envelope *apuEnvelope
	length   *apuLengthCounter
}

// newAPUNoise はノイズのチャンネルを作る。length はこのチャンネルの長さカウンタ。シフトレジスタは電源投入時に 1
func newAPUNoise(length *apuLengthCounter) *apuNoise {
	return &apuNoise{
		timerPeriod: noisePeriodTable[0],
		shift:       1,
		envelope:    newAPUEnvelope(),
		length:      length,
	}
}

// writeControl は $400C（--LC VVVV）
func (n *apuNoise) writeControl(data byte) {
	n.length.setHalt((data & 0x20) == 0x20)
	n.envelope.writeControl(data)
}

// writePeriod は $400E（M--- PPPP）
func (n *apuNoise) writePeriod(data byte) {
	n.mode = (data & 0x80) == 0x80
	n.timerPeriod = noisePeriodTable[data&0x0F]
}

// writeLength は $400F（LLLL L---）。長さカウンタをロードし、エンベロープをリスタートする
func (n *apuNoise) writeLength(data byte) {
	n.length.load(data >> 3)
	n.envelope.restart()
}

// clockTimer は CPU サイクルごとに呼ぶ。timerPeriod サイクルごとにシフトレジスタを 1 ビット右へ進める。
// 出力が変わりうるとき（進めて、長さカウンタが 0 でないとき）だけ true を返す
func (n *apuNoise) clockTimer() bool {
	if n.timerValue > 0 {
		n.timerValue--
		return false
	}
	n.timerValue = n.timerPeriod - 1
	n.clockShift()
	return n.length.isActive()
}

// clockShift はシフトレジスタを 1 ビット右へ進める
func (n *apuNoise) clockShift() {
	// 帰還は bit 0 と、短周期モードなら bit 6、そうでなければ bit 1 の XOR。bit 14 に入れる
	other := n.shift >> 1
	if n.mode {
		other = n.shift >> 6
	}
	feedback := (n.shift ^ other) & 0x01
	n.shift = (n.shift >> 1) | (feedback << 14)
}

// clockQuarterFrame は四分フレームで呼ぶ（エンベロープ）
func (n *apuNoise) clockQuarterFrame() {
	n.envelope.clock()
}

// output はミキサーへ出す値（0〜15）。シフトレジスタの bit 0 が 1 か、長さカウンタが 0 なら無音
func (n *apuNoise) output() byte {
	if (n.shift&0x01) == 0x01 || !n.length.isActive() {
		return 0
	}
	return n.envelope.output()
}
