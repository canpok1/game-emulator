package gb

// 仕様: docs/spec/gb/apu.md の「CH1・CH2 矩形波」

// apuDuty はデューティ（NRx1 の bit 7〜6）ごとの 8 歩の波形。1 の歩で音量を出す（Audio Registers の NR11 の図）。
var apuDuty = [4][8]byte{
	{0, 0, 0, 0, 0, 0, 0, 1}, // 12.5%
	{1, 0, 0, 0, 0, 0, 0, 1}, // 25%
	{1, 0, 0, 0, 0, 1, 1, 1}, // 50%
	{0, 1, 1, 1, 1, 1, 1, 0}, // 75%
}

const (
	// apuPeriodMax は周期の値（11 ビット）の最大。周期のカウンタはここからあふれると周期の値を入れ直す。
	apuPeriodMax = 0x7FF
	// apuPeriodHighMask は NRx4 のうち周期の上位 3 ビット。
	apuPeriodHighMask = 0x07
	// apuTrigger・apuLengthEnable は NRx4 のトリガーと「長さを使う」のビット。
	apuTrigger      = 0x80
	apuLengthEnable = 0x40
	// apuPulseLengthMask は NR11・NR21 の長さ（bit 5〜0）。
	apuPulseLengthMask = 0x3F
	apuDutyShift       = 6
)

// apuPulse は矩形波のチャンネル（CH1・CH2）。周期のカウンタは M サイクル（1048576 Hz）ごとに進む。
type apuPulse struct {
	active   bool
	duty     byte // NRx1 の bit 7〜6
	length   apuLength
	envelope apuEnvelope
	period   uint16 // 周期の値（NRx3・NRx4）
	timer    uint16 // 次に波形を 1 歩進めるまでの M サイクル数
	step     byte   // 波形のどの歩か（0〜7）。トリガーでは戻らず、APU の電源の入り切りで 0 に戻る
	// clocking は、APU の電源を入れてから一度トリガーしたこと。それまで波形の歩は進まない。止まったあとも歩は進み続ける（Audio Details の Obscure Behavior）
	clocking bool
	// silent は、APU の電源を入れてから波形をまだ 1 歩も進めていないこと（そのあいだは 0 を出す。同じく Obscure Behavior）
	silent bool
}

// newAPUPulse は APU の電源を入れた直後の矩形波を作る。
func newAPUPulse() apuPulse {
	return apuPulse{length: apuLength{max: 64}, silent: true}
}

// writeLength は NRx1 を書く。
func (p *apuPulse) writeLength(v byte) {
	p.duty = v >> apuDutyShift
	p.length.load(int(v & apuPulseLengthMask))
}

// writeEnvelope は NRx2 を書く。DAC が切れたらチャンネルも止まる。
func (p *apuPulse) writeEnvelope(v byte) {
	p.envelope.reg = v
	if !p.envelope.dacOn() {
		p.active = false
	}
}

// writePeriodLow は NRx3 を書く。
func (p *apuPulse) writePeriodLow(v byte) {
	p.period = p.period&^0xFF | uint16(v)
}

// writePeriodHigh は NRx4 の周期の上位 3 ビットを書く。
func (p *apuPulse) writePeriodHigh(v byte) {
	p.period = p.period&0xFF | uint16(v&apuPeriodHighMask)<<8
}

// trigger はチャンネルをトリガーする（長さは apu.writeControl、エンベロープは apuEnvelope.trigger が扱う）。波形の歩は戻さない。
func (p *apuPulse) trigger() {
	p.timer = periodTimer(p.period)
	p.active = p.envelope.dacOn()
	p.clocking = true
}

// periodTimer は、周期の値 period のときに、周期のカウンタがあふれるまでの回数（2048 − 周期の値）。
func periodTimer(period uint16) uint16 {
	return apuPeriodMax + 1 - period
}

// tick は 1 M サイクル進める。
func (p *apuPulse) tick() {
	if !p.clocking {
		return
	}
	p.timer--
	if p.timer > 0 {
		return
	}
	p.timer = periodTimer(p.period)
	p.step = (p.step + 1) & 7
	p.silent = false
}

// output はデジタルの出力（0〜15）。
func (p *apuPulse) output() byte {
	if !p.active || p.silent {
		return 0
	}
	return apuDuty[p.duty][p.step] * p.envelope.volume
}

// apuSweep は CH1 の周波数のスイープ（NR10）。
type apuSweep struct {
	reg     byte
	shadow  uint16 // 影の周期
	enabled bool
	timer   byte
	// negated は、トリガーしてから減らす向きで計算したこと（そのあと NR10 の向きを足す向きにするとチャンネルが止まる）
	negated bool
}

// NR10 のビット。
const (
	sweepPaceShift = 4
	sweepPaceMask  = 0x07
	sweepDown      = 0x08
	sweepStepMask  = 0x07
)

func (s *apuSweep) pace() byte { return s.reg >> sweepPaceShift & sweepPaceMask }
func (s *apuSweep) step() byte { return s.reg & sweepStepMask }

// next は新しい周期（影の周期 ± 影の周期 >> 変化の量）を返す。減らす向きで計算したら negated を立てる。
func (s *apuSweep) next() uint16 {
	delta := s.shadow >> s.step()
	if s.reg&sweepDown != 0 {
		s.negated = true
		return s.shadow - delta
	}
	return s.shadow + delta
}
