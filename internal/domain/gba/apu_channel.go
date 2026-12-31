package gba

// 仕様: docs/spec/gba/apu.md の「長さ・エンベロープ・スイープ」

// SOUNDnCNT のうち、周波数を持つレジスタのビット。
const (
	soundFrequency = 0x7FF
	soundUseLength = 1 << 14
	soundTrigger   = 1 << 15
)

// エンベロープのビット（SOUND1CNT_H・SOUND2CNT_L・SOUND4CNT_L）。
const (
	envelopeUp = 1 << 11
	// envelopeSound は、初めの音量と向きのビット。全部 0 なら、チャンネルは鳴らない
	envelopeSound = 0xF800
	volumeMax     = 15
)

// soundLength は、音を止めるまでの長さ（256 Hz で数える）。
type soundLength struct {
	left uint16
	used bool
}

func (l *soundLength) load(left uint16) {
	l.left = left
}

// clock は 256 Hz の 1 回。チャンネルが鳴っているか（on）を受け取り、このあとも鳴っているかを返す。
func (l *soundLength) clock(on bool) bool {
	if !l.used || l.left == 0 {
		return on
	}
	l.left--
	return on && l.left > 0
}

// trigger は鳴らし始めの処理。長さが切れていたら、最大の長さに戻す。
func (l *soundLength) trigger(limit uint16) {
	if l.left == 0 {
		l.left = limit
	}
}

// envelope は、音量を時間とともに変える。値は、鳴らし始めにレジスタから写す。
type envelope struct {
	volume int64
	up     bool
	// interval は音量を変える間隔（64 Hz で数える。0 なら変えない）、left は次に変えるまで
	interval, left uint8
}

func (e *envelope) trigger(reg uint16) {
	e.volume = int64(reg >> 12)
	e.up = reg&envelopeUp != 0
	e.interval = uint8(reg >> 8 & 7)
	e.left = e.interval
}

// clock は 64 Hz の 1 回。
func (e *envelope) clock() {
	if e.interval == 0 {
		return
	}
	e.left--
	if e.left > 0 {
		return
	}
	e.left = e.interval
	switch {
	case e.up && e.volume < volumeMax:
		e.volume++
	case !e.up && e.volume > 0:
		e.volume--
	}
}

// SOUND1CNT_L のビット。
const (
	sweepShift = 7
	sweepDown  = 1 << 3
)

// sweep はチャンネル 1 の周波数を時間とともに変える。
type sweep struct {
	// frequency は、計算の元にする周波数の値
	frequency uint16
	on        bool
	left      uint8
}

// interval は、周波数を変える間隔（128 Hz で数える）を返す。0 は 8 回と数えるだけで、周波数は変えない。
func (*sweep) interval(reg uint16) uint8 {
	if n := uint8(reg >> 4 & 7); n != 0 {
		return n
	}
	return 8
}

// next は、次の周波数の値を返す。大きすぎれば、チャンネル c を止める（止めるかを決めるためだけに呼ぶこともある）。
func (s *sweep) next(c *pulseChannel, reg uint16) uint16 {
	delta := s.frequency >> (reg & sweepShift)
	if reg&sweepDown != 0 {
		return s.frequency - delta
	}
	v := s.frequency + delta
	if v > soundFrequency {
		c.on = false
	}
	return v
}

// trigger は、チャンネル c の鳴らし始めの処理。reg は SOUND1CNT_L。
func (s *sweep) trigger(c *pulseChannel, reg uint16) {
	s.frequency = c.frequency
	s.left = s.interval(reg)
	s.on = reg&0x77 != 0
	if reg&sweepShift != 0 {
		s.next(c, reg)
	}
}

// clock は 128 Hz の 1 回。
func (s *sweep) clock(c *pulseChannel, reg uint16) {
	if !s.on {
		return
	}
	s.left--
	if s.left > 0 {
		return
	}
	s.left = s.interval(reg)
	if reg>>4&7 == 0 {
		return
	}
	v := s.next(c, reg)
	if !c.on || reg&sweepShift == 0 {
		return
	}
	s.frequency, c.frequency = v, v
	s.next(c, reg)
}
