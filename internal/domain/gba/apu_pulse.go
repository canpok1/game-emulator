package gba

// 仕様: docs/spec/gba/apu.md の「チャンネル 1・2」

const (
	pulseLengthMax = 64
	// psgLevel は、音量 1 あたりの、チャンネル 1・2・4 の波の高さ（10 ビットの単位）
	psgLevel = 8
)

// dutyPatterns は、SOUND1CNT_H の bit 6〜7 ごとの波の形（bit 0 から順に出す。1 が高いほう）。
var dutyPatterns = [4]uint8{0b00000001, 0b00000011, 0b00001111, 0b00111111}

// pulseChannel は矩形波のチャンネル。
type pulseChannel struct {
	on        bool
	frequency uint16
	length    soundLength
	envelope  envelope
	// position は波の形のどこか（0〜7）、left は次に進むまでのサイクル数
	position uint8
	left     int64
}

// writeDuty は、波の形・長さ・エンベロープのレジスタに書いたときの処理。reg は書いたあとの値。
func (c *pulseChannel) writeDuty(v, mask, reg uint16) {
	if mask&0xFF != 0 {
		c.length.load(pulseLengthMax - (v & 0x3F))
	}
	if reg&envelopeSound == 0 {
		c.on = false
	}
}

// writeControl は、周波数と鳴らし始めのレジスタに書く。envelope は波の形などのレジスタの値。鳴らし始めたら true を返す。
func (c *pulseChannel) writeControl(v, mask, envelope uint16) bool {
	merge(&c.frequency, v, mask&soundFrequency)
	if mask&soundUseLength != 0 {
		c.length.used = v&soundUseLength != 0
	}
	if v&mask&soundTrigger == 0 {
		return false
	}
	c.on = envelope&envelopeSound != 0
	c.length.trigger(pulseLengthMax)
	c.envelope.trigger(envelope)
	c.left = c.interval()
	return true
}

// interval は、波の形を 1 つ進める間隔（サイクル数）を返す。
func (c *pulseChannel) interval() int64 {
	return int64(soundFrequency+1-c.frequency) * 16
}

// run は cycles だけ進め、音の大きさの合計（大きさ × サイクル数）を返す。reg は波の形のレジスタ。
func (c *pulseChannel) run(cycles int64, reg uint16) int64 {
	if !c.on {
		return 0
	}
	pattern := dutyPatterns[reg>>6&3]
	var high int64 // 高いほうを出したサイクル数
	for left := cycles; left > 0; {
		n := min(left, c.left)
		if pattern>>c.position&1 != 0 {
			high += n
		}
		left -= n
		c.left -= n
		if c.left == 0 {
			c.left = c.interval()
			c.position = (c.position + 1) & 7
		}
	}
	return (2*high - cycles) * c.envelope.volume * psgLevel
}
