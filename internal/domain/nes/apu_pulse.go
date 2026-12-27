package nes

// 仕様: docs/spec/nes/apu.md

// pulseDutyTable はデューティ比ごとの波形（ステップ 0〜7）。docs/spec/nes/apu.md の「矩形波」
var pulseDutyTable = [4][8]byte{
	{0, 1, 0, 0, 0, 0, 0, 0},
	{0, 1, 1, 0, 0, 0, 0, 0},
	{0, 1, 1, 1, 1, 0, 0, 0},
	{1, 0, 0, 1, 1, 1, 1, 1},
}

// apuPulse は矩形波のチャンネル（エンベロープ・スイープを含む）
type apuPulse struct {
	onesComplement bool // スイープの負方向を 1 の補数で足すか（矩形波 1 は true、矩形波 2 は false）

	duty        byte
	step        byte   // シーケンサの位置（0〜7）
	timerPeriod uint16 // タイマーの周期 t（11 ビット）
	timerValue  uint16

	envelope *apuEnvelope
	length   *apuLengthCounter

	sweepEnabled bool
	sweepPeriod  byte
	sweepNegate  bool
	sweepShift   byte
	sweepDivider byte
	sweepReload  bool
}

// newAPUPulse は矩形波のチャンネルを作る。onesComplement は矩形波 1 なら true。length はこのチャンネルの長さカウンタ
func newAPUPulse(onesComplement bool, length *apuLengthCounter) *apuPulse {
	return &apuPulse{
		onesComplement: onesComplement,
		envelope:       newAPUEnvelope(),
		length:         length,
	}
}

// writeControl は $4000 / $4004（DDLC VVVV）
func (p *apuPulse) writeControl(data byte) {
	p.duty = data >> 6
	p.length.setHalt((data & 0x20) == 0x20)
	p.envelope.writeControl(data)
}

// writeSweep は $4001 / $4005（EPPP NSSS）。リロードフラグが立つ
func (p *apuPulse) writeSweep(data byte) {
	p.sweepEnabled = (data & 0x80) == 0x80
	p.sweepPeriod = (data >> 4) & 0x07
	p.sweepNegate = (data & 0x08) == 0x08
	p.sweepShift = data & 0x07
	p.sweepReload = true
}

// writeTimerLow は $4002 / $4006（タイマーの下位 8 ビット）
func (p *apuPulse) writeTimerLow(data byte) {
	p.timerPeriod = (p.timerPeriod & 0x0700) | uint16(data)
}

// writeTimerHigh は $4003 / $4007（LLLL LTTT）。長さカウンタをロードし、シーケンサとエンベロープをリスタートする
func (p *apuPulse) writeTimerHigh(data byte) {
	p.timerPeriod = (p.timerPeriod & 0x00FF) | (uint16(data&0x07) << 8)
	p.length.load(data >> 3)
	p.step = 0
	p.envelope.restart()
}

// clockTimer は APU サイクル（CPU 2 サイクル）ごとに呼ぶ。タイマーが 0 から t に戻るときにシーケンサを進める。
// 出力が変わりうるとき（進めて、長さカウンタが 0 でないとき）だけ true を返す
func (p *apuPulse) clockTimer() bool {
	if p.timerValue > 0 {
		p.timerValue--
		return false
	}
	p.timerValue = p.timerPeriod
	p.step = (p.step + 1) & 0x07
	return p.length.isActive()
}

// clockQuarterFrame は四分フレームで呼ぶ（エンベロープ）
func (p *apuPulse) clockQuarterFrame() {
	p.envelope.clock()
}

// clockHalfFrame は半フレームで呼ぶ（スイープ）。長さカウンタは APU が駆動する
func (p *apuPulse) clockHalfFrame() {
	if p.sweepDivider == 0 && p.sweepEnabled && p.sweepShift != 0 && !p.isMuted() {
		p.timerPeriod = p.targetPeriod()
	}
	if p.sweepDivider == 0 || p.sweepReload {
		p.sweepDivider = p.sweepPeriod
		p.sweepReload = false
	} else {
		p.sweepDivider--
	}
}

// targetPeriod はスイープの目標の周期
func (p *apuPulse) targetPeriod() uint16 {
	change := int(p.timerPeriod >> p.sweepShift)
	if p.sweepNegate {
		change = -change
		if p.onesComplement {
			change--
		}
	}
	target := int(p.timerPeriod) + change
	if target < 0 {
		return 0
	}
	return uint16(target)
}

// isMuted は周期が 8 未満か、スイープの目標の周期が $7FF を超えると無音（スイープが無効でも効く）
func (p *apuPulse) isMuted() bool {
	return p.timerPeriod < 8 || p.targetPeriod() > 0x07FF
}

// output はミキサーへ出す値（0〜15）
func (p *apuPulse) output() byte {
	if pulseDutyTable[p.duty][p.step] == 0 || p.isMuted() || !p.length.isActive() {
		return 0
	}
	return p.envelope.output()
}
