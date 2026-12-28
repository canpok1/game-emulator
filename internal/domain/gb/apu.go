package gb

// 仕様: docs/spec/gb/apu.md

// 音のレジスタのアドレス。
const (
	nr10Addr = 0xFF10
	nr11Addr = 0xFF11
	nr12Addr = 0xFF12
	nr13Addr = 0xFF13
	nr14Addr = 0xFF14
	nr21Addr = 0xFF16
	nr22Addr = 0xFF17
	nr23Addr = 0xFF18
	nr24Addr = 0xFF19
	nr30Addr = 0xFF1A
	nr31Addr = 0xFF1B
	nr32Addr = 0xFF1C
	nr33Addr = 0xFF1D
	nr34Addr = 0xFF1E
	nr41Addr = 0xFF20
	nr42Addr = 0xFF21
	nr43Addr = 0xFF22
	nr44Addr = 0xFF23
	nr50Addr = 0xFF24
	nr51Addr = 0xFF25
	nr52Addr = 0xFF26
	// apuEnd は音のレジスタと波形 RAM の終わり（含まない）。
	apuEnd = waveRAMStart + waveRAMSize
)

// apuReadMask は $FF10〜$FF2F を読んだときに 1 になるビット（書くだけのビットと、使われていないビット）。
// Pan Docs の各レジスタの読み書きの説明と同じで、値は mooneye-test-suite の boot_hwio の表に合わせた。
var apuReadMask = [nr52Addr - nr10Addr + 1]byte{
	0x80, 0x3F, 0x00, 0xFF, 0xBF, // NR10〜NR14
	0xFF, 0x3F, 0x00, 0xFF, 0xBF, // $FF15・NR21〜NR24
	0x7F, 0xFF, 0x9F, 0xFF, 0xBF, // NR30〜NR34
	0xFF, 0xFF, 0x00, 0x00, 0xBF, // $FF1F・NR41〜NR44
	0x00, 0x00, 0x70, // NR50〜NR52
}

const (
	// nr52Power は NR52 の APU の電源のビット。
	nr52Power = 0x80
	// apuVolumeShift・apuVolumeMask は NR50 の左の音量（bit 6〜4）と右の音量（bit 2〜0）。
	apuVolumeShift = 4
	apuVolumeMask  = 0x07
	// divAPUBit は、DIV-APU を進めるシステムカウンタのビット（DIV の bit 4。システムカウンタは DIV より 6 ビット下から数える）。
	divAPUBit = 4 + divShift
	// waveLengthMask は NR31 の長さ（8 ビット）。
	waveLengthMask = 0xFF
)

// 電源投入（起動 ROM のあと）の音のレジスタの値（docs/spec/gb/memory-map.md の「電源投入時の I/O レジスタ」）。
// 起動 ROM は CH1 で音を鳴らすので、CH1 は鳴っているまま（音量はもう 0 まで下がっている）とする。
const (
	powerOnNR10 = 0x80
	powerOnNR11 = 0xBF
	powerOnNR12 = 0xF3
	powerOnNR50 = 0x77
	powerOnNR51 = 0xF3
)

// apu は GB の音。4 つのチャンネル・DIV-APU・ミキサーを持ち、M サイクルごとに tick で進める。
type apu struct {
	power  bool
	ch1    apuPulse
	sweep  apuSweep
	ch2    apuPulse
	ch3    apuWave
	ch4    apuNoise
	nr50   byte
	nr51   byte
	divAPU byte // DIV-APU のカウンタ（電源を切っても変わらない）

	sampler *apuSampler // サンプルを作らないときは nil
	// deferred は、時間だけ進めて計算を先送りしている M サイクル数（catchUp）
	deferred int
}

// newAPU は電源投入（起動 ROM のあと）の APU を作る。sampleRate が 0 以下なら音のサンプルを作らない。
func newAPU(sampleRate int) *apu {
	a := &apu{ch1: newAPUPulse(), ch2: newAPUPulse(), ch3: newAPUWave([waveRAMSize]byte{}), ch4: newAPUNoise()}
	if sampleRate > 0 {
		a.sampler = newAPUSampler(sampleRate)
	}
	a.write(nr52Addr, nr52Power)
	a.write(nr10Addr, powerOnNR10)
	a.write(nr11Addr, powerOnNR11)
	a.write(nr12Addr, powerOnNR12)
	a.write(nr50Addr, powerOnNR50)
	a.write(nr51Addr, powerOnNR51)
	// 起動 ROM が鳴らした CH1 を鳴っているままにする（NR12 で DAC が入っている）。音量は 0 のまま（エンベロープは取り込まない）
	a.ch1.trigger()
	return a
}

// powerOn は APU の電源を入れる。レジスタは電源を切ったときに 0 にしてあるので、CH3 のバッファを 0 に戻すだけ。
func (a *apu) powerOn() {
	a.power = true
	a.ch3.sample = 0
}

// powerOff は APU の電源を切る。レジスタをすべて 0 にする。波形 RAM と、DMG では長さのタイマーは残る。
func (a *apu) powerOff() {
	a.power = false
	a.ch1 = keepLength(newAPUPulse(), a.ch1.length)
	a.sweep = apuSweep{}
	a.ch2 = keepLength(newAPUPulse(), a.ch2.length)
	wave := newAPUWave(a.ch3.ram)
	wave.length.remain = a.ch3.length.remain
	a.ch3 = wave
	noise := newAPUNoise()
	noise.length.remain = a.ch4.length.remain
	a.ch4 = noise
	a.nr50 = 0
	a.nr51 = 0
}

// keepLength は p の長さのタイマーの残りを l にした p を返す（「長さを使う」は 0 に戻す）。
func keepLength(p apuPulse, l apuLength) apuPulse {
	p.length.remain = l.remain
	return p
}

// read は音のレジスタか波形 RAM の addr（$FF10〜$FF3F）を読む。
func (a *apu) read(addr uint16) byte {
	a.catchUp()
	if addr >= waveRAMStart {
		return a.ch3.readRAM(addr)
	}
	if addr > nr52Addr {
		return openBus
	}
	return a.readRegister(addr) | apuReadMask[addr-nr10Addr]
}

// readRegister は音のレジスタ addr の、読めるビットを返す（読めないビットは read が 1 にする）。
func (a *apu) readRegister(addr uint16) byte {
	switch addr {
	case nr10Addr:
		return a.sweep.reg
	case nr11Addr:
		return a.ch1.duty << apuDutyShift
	case nr12Addr:
		return a.ch1.envelope.reg
	case nr14Addr:
		return lengthEnableBit(a.ch1.length)
	case nr21Addr:
		return a.ch2.duty << apuDutyShift
	case nr22Addr:
		return a.ch2.envelope.reg
	case nr24Addr:
		return lengthEnableBit(a.ch2.length)
	case nr30Addr:
		if a.ch3.dacOn {
			return waveDACOn
		}
		return 0
	case nr32Addr:
		return a.ch3.level << waveLevelShift
	case nr34Addr:
		return lengthEnableBit(a.ch3.length)
	case nr42Addr:
		return a.ch4.envelope.reg
	case nr43Addr:
		return a.ch4.poly
	case nr44Addr:
		return lengthEnableBit(a.ch4.length)
	case nr50Addr:
		return a.nr50
	case nr51Addr:
		return a.nr51
	case nr52Addr:
		return a.readNR52()
	default:
		return 0
	}
}

// readNR52 は NR52 の電源のビットと、鳴っているチャンネルのビット（bit 3〜0）を返す。
func (a *apu) readNR52() byte {
	var v byte
	if a.power {
		v |= nr52Power
	}
	for i, on := range []bool{a.ch1.active, a.ch2.active, a.ch3.active, a.ch4.active} {
		if on {
			v |= 1 << i
		}
	}
	return v
}

// lengthEnableBit は NRx4 の「長さを使う」のビットを返す。
func lengthEnableBit(l apuLength) byte {
	if l.enabled {
		return apuLengthEnable
	}
	return 0
}

// write は音のレジスタか波形 RAM の addr（$FF10〜$FF3F）に書く。
// APU の電源が切れているあいだは、NR52・波形 RAM と、長さのタイマー（NR11・NR21・NR31・NR41 の長さ。DMG）にしか書けない。
func (a *apu) write(addr uint16, v byte) {
	a.catchUp()
	switch {
	case addr >= waveRAMStart:
		a.ch3.writeRAM(addr, v)
	case addr == nr52Addr:
		switch on := v&nr52Power != 0; {
		case on && !a.power:
			a.powerOn()
		case !on && a.power:
			a.powerOff()
		}
	case a.power:
		a.writeRegister(addr, v) // NRx4 は、周期の上位ビットを書いてからトリガーする（トリガーは新しい周期を使う）
	default:
		a.writeLengthOnly(addr, v)
	}
}

// writeLengthOnly は、電源が切れているあいだに長さのタイマーだけを書く。
func (a *apu) writeLengthOnly(addr uint16, v byte) {
	switch addr {
	case nr11Addr:
		a.ch1.length.load(int(v & apuPulseLengthMask))
	case nr21Addr:
		a.ch2.length.load(int(v & apuPulseLengthMask))
	case nr31Addr:
		a.ch3.length.load(int(v & waveLengthMask))
	case nr41Addr:
		a.ch4.length.load(int(v & noiseLengthMask))
	}
}

// writeRegister は電源が入っているときに音のレジスタ addr に書く。
func (a *apu) writeRegister(addr uint16, v byte) {
	switch addr {
	case nr10Addr:
		a.writeSweep(v)
	case nr11Addr:
		a.ch1.writeLength(v)
	case nr12Addr:
		a.ch1.writeEnvelope(v)
	case nr13Addr:
		a.ch1.writePeriodLow(v)
	case nr14Addr:
		a.ch1.writePeriodHigh(v)
		a.writeControl(&a.ch1.active, &a.ch1.length, v, func() {
			a.ch1.envelope.trigger(a.envelopeExtra())
			a.ch1.trigger()
			a.triggerSweep()
		})
	case nr21Addr:
		a.ch2.writeLength(v)
	case nr22Addr:
		a.ch2.writeEnvelope(v)
	case nr23Addr:
		a.ch2.writePeriodLow(v)
	case nr24Addr:
		a.ch2.writePeriodHigh(v)
		a.writeControl(&a.ch2.active, &a.ch2.length, v, func() {
			a.ch2.envelope.trigger(a.envelopeExtra())
			a.ch2.trigger()
		})
	default:
		a.writeWaveNoise(addr, v)
	}
}

// writeWaveNoise は CH3・CH4・NR50・NR51 のレジスタ addr に書く（writeRegister の続き）。
func (a *apu) writeWaveNoise(addr uint16, v byte) {
	switch addr {
	case nr30Addr:
		a.ch3.writeDAC(v)
	case nr31Addr:
		a.ch3.length.load(int(v & waveLengthMask))
	case nr32Addr:
		a.ch3.level = v >> waveLevelShift & waveLevelMask
	case nr33Addr:
		a.ch3.period = a.ch3.period&^0xFF | uint16(v)
	case nr34Addr:
		a.ch3.period = a.ch3.period&0xFF | uint16(v&apuPeriodHighMask)<<8
		a.writeControl(&a.ch3.active, &a.ch3.length, v, a.ch3.trigger)
	case nr41Addr:
		a.ch4.length.load(int(v & noiseLengthMask))
	case nr42Addr:
		a.ch4.writeEnvelope(v)
	case nr43Addr:
		a.ch4.poly = v
	case nr44Addr:
		a.writeControl(&a.ch4.active, &a.ch4.length, v, func() {
			a.ch4.envelope.trigger(a.envelopeExtra())
			a.ch4.trigger()
		})
	case nr50Addr:
		a.nr50 = v
	case nr51Addr:
		a.nr51 = v
	}
}

// lengthClocksNext は、次の DIV-APU が長さのタイマーを進める回か（divEvent はカウンタを 1 進めてから奇数なら進める）。
func (a *apu) lengthClocksNext() bool {
	return a.divAPU&1 == 0
}

// envelopeExtra は、次の DIV-APU がエンベロープを進める回なら 1（トリガーでタイマーを 1 多くする）、ほかは 0。
func (a *apu) envelopeExtra() byte {
	if (a.divAPU+1)&7 == 7 {
		return 1
	}
	return 0
}

// writeControl は NRx4 の「長さを使う」とトリガーを書く。trigger はチャンネルごとのトリガー（active を決める）。
//
// 次の DIV-APU が長さを進めない回のときの 2 つの動き（Audio Details の Obscure Behavior）も真似る。
//   - 「長さを使う」を 0 から 1 にしたら、残りがあれば 1 減らす。0 になり、トリガーもしないならチャンネルを止める
//   - 長さを使うトリガーで、切れていた長さを最大に戻すときは、最大 − 1 にする
func (a *apu) writeControl(active *bool, l *apuLength, v byte, trigger func()) {
	enable := v&apuLengthEnable != 0
	skipsLength := !a.lengthClocksNext()
	if skipsLength && enable && !l.enabled && l.remain > 0 {
		l.remain--
		if l.remain == 0 && v&apuTrigger == 0 {
			*active = false
		}
	}
	l.enabled = enable
	if v&apuTrigger == 0 {
		return
	}
	if l.remain == 0 {
		l.remain = l.max
		if skipsLength && enable {
			l.remain--
		}
	}
	trigger()
}

// writeSweep は NR10 を書く。減らす向きで計算したあとに足す向きにすると、CH1 が止まる。
func (a *apu) writeSweep(v byte) {
	if a.sweep.negated && v&sweepDown == 0 {
		a.ch1.active = false
	}
	a.sweep.reg = v
}

// triggerSweep は CH1 のトリガーでスイープを始め直す。
func (a *apu) triggerSweep() {
	s := &a.sweep
	s.shadow = a.ch1.period
	s.timer = periodOrEight(s.pace())
	s.enabled = s.pace() != 0 || s.step() != 0
	s.negated = false
	if s.step() != 0 && s.next() > apuPeriodMax {
		a.ch1.active = false
	}
}

// clockSweep は 128 Hz の 1 回。タイマーが切れたら新しい周期を計算し、あふれたら CH1 を止める。
func (a *apu) clockSweep() {
	s := &a.sweep
	if s.timer > 0 {
		s.timer--
	}
	if s.timer > 0 {
		return
	}
	s.timer = periodOrEight(s.pace())
	if !s.enabled || s.pace() == 0 {
		return
	}
	period := s.next()
	if period > apuPeriodMax {
		a.ch1.active = false
		return
	}
	if s.step() == 0 {
		return
	}
	s.shadow = period
	a.ch1.period = period
	if s.next() > apuPeriodMax {
		a.ch1.active = false
	}
}

// divEvent は DIV-APU を 1 進める（DIV の bit 4 が 1 から 0 になったとき、タイマーが呼ぶ）。
// 2 回に 1 回長さ、4 回に 1 回スイープ、8 回に 1 回エンベロープを進める。どの回で進めるかは Pan Docs に無いので SameBoy に合わせた。
func (a *apu) divEvent() {
	a.catchUp()
	a.divAPU++
	if !a.power {
		return
	}
	if a.divAPU&1 == 1 {
		a.clockLengths()
	}
	if a.divAPU&3 == 3 {
		a.clockSweep()
	}
	if a.divAPU&7 == 7 {
		a.ch1.envelope.clock()
		a.ch2.envelope.clock()
		a.ch4.envelope.clock()
	}
}

// clockLengths は 4 つのチャンネルの長さのタイマーを進め、切れたチャンネルを止める。
func (a *apu) clockLengths() {
	if a.ch1.length.clock() {
		a.ch1.active = false
	}
	if a.ch2.length.clock() {
		a.ch2.active = false
	}
	if a.ch3.length.clock() {
		a.ch3.active = false
	}
	if a.ch4.length.clock() {
		a.ch4.active = false
	}
}

// tick は 1 M サイクル進める。running が false（STOP で止まっている）のときはチャンネルを進めず、いまの出力でサンプルだけ作る
// （出力側は進めた M サイクルぶんのサンプルで速さを合わせるため）。
func (a *apu) tick(running bool) {
	if running && a.power {
		a.ch1.tick()
		a.ch2.tick()
		a.ch3.tick()
		a.ch4.tick()
	}
	if a.sampler != nil {
		a.sampler.add(a.mix())
	}
}

// mix はミキサーの出力（左右、それぞれ −32〜32）と、DAC が 1 つでも入っているかを返す。
func (a *apu) mix() (left, right float64, anyDAC bool) {
	dacs := [4]bool{a.ch1.envelope.dacOn(), a.ch2.envelope.dacOn(), a.ch3.dacOn, a.ch4.envelope.dacOn()}
	outs := [4]byte{a.ch1.output(), a.ch2.output(), a.ch3.output(), a.ch4.output()}
	for i := range dacs {
		if !dacs[i] {
			continue
		}
		anyDAC = true
		// DAC はデジタルの 0〜15 をアナログの 1〜−1 に直す（0 が +1）
		v := 1 - float64(outs[i])/7.5
		if a.nr51&(1<<(i+4)) != 0 {
			left += v
		}
		if a.nr51&(1<<i) != 0 {
			right += v
		}
	}
	left *= float64(a.nr50>>apuVolumeShift&apuVolumeMask + 1)
	right *= float64(a.nr50&apuVolumeMask + 1)
	return left, right, anyDAC
}
