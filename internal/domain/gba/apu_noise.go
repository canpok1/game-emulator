package gba

// 仕様: docs/spec/gba/apu.md の「チャンネル 4」

const noiseLengthMax = 64

// noiseShort は SOUND4CNT_H の、乱数を短い周期（7 ビット）にするビット。
const noiseShort = 1 << 3

// noiseChannel は雑音のチャンネル。
type noiseChannel struct {
	on       bool
	length   soundLength
	envelope envelope
	// lfsr は乱数、high は高いほうを出しているか、left は次に進むまでのサイクル数
	lfsr uint16
	high bool
	left int64
}

// writeEnvelope は、長さ・エンベロープのレジスタに書いたときの処理。reg は書いたあとの値。
func (c *noiseChannel) writeEnvelope(v, mask, reg uint16) {
	if mask&0xFF != 0 {
		c.length.load(noiseLengthMax - (v & 0x3F))
	}
	if reg&envelopeSound == 0 {
		c.on = false
	}
}

// writeControl は、乱数の進み方・長さを使うか・鳴らし始めのレジスタに書いたときの処理。envelope は SOUND4CNT_L、reg は書いたあとの SOUND4CNT_H。
func (c *noiseChannel) writeControl(v, mask, envelope, reg uint16) {
	if mask&soundUseLength != 0 {
		c.length.used = v&soundUseLength != 0
	}
	if v&mask&soundTrigger == 0 {
		return
	}
	c.on = envelope&envelopeSound != 0
	c.length.trigger(noiseLengthMax)
	c.envelope.trigger(envelope)
	c.lfsr = 0x4000
	if reg&noiseShort != 0 {
		c.lfsr = 0x40
	}
	c.high = false
	c.left = noiseInterval(reg)
}

// noiseInterval は、乱数を進める間隔（サイクル数）を返す。
func noiseInterval(reg uint16) int64 {
	cycles := int64(reg&7) * 64
	if cycles == 0 { // 分周 0 は 0.5 とみなす
		cycles = 32
	}
	return cycles << (reg >> 4 & 0xF)
}

// run は cycles だけ進め、音の大きさの合計（大きさ × サイクル数）を返す。reg は SOUND4CNT_H。
func (c *noiseChannel) run(cycles int64, reg uint16) int64 {
	if !c.on {
		return 0
	}
	var high int64 // 高いほうを出したサイクル数
	for left := cycles; left > 0; {
		n := min(left, c.left)
		if c.high {
			high += n
		}
		left -= n
		c.left -= n
		if c.left == 0 {
			c.left = noiseInterval(reg)
			c.step(reg)
		}
	}
	return (2*high - cycles) * c.envelope.volume * psgLevel
}

// step は乱数を 1 つ進める。
func (c *noiseChannel) step(reg uint16) {
	c.high = c.lfsr&1 != 0
	c.lfsr >>= 1
	if !c.high {
		return
	}
	if reg&noiseShort != 0 {
		c.lfsr ^= 0x60
	} else {
		c.lfsr ^= 0x6000
	}
}
