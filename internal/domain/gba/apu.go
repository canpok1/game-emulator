package gba

import "github.com/canpok1/game-emulator/internal/domain/machine"

// 仕様: docs/spec/gba/apu.md

// 音のレジスタの、I/O レジスタの先頭からの位置。
const (
	regSOUND1CNTL = 0x060
	regSOUND1CNTH = 0x062
	regSOUND1CNTX = 0x064
	regSOUND2CNTL = 0x068
	regSOUND2CNTH = 0x06C
	regSOUND3CNTL = 0x070
	regSOUND3CNTH = 0x072
	regSOUND3CNTX = 0x074
	regSOUND4CNTL = 0x078
	regSOUND4CNTH = 0x07C
	regSOUNDCNTL  = 0x080
	regSOUNDCNTH  = 0x082
	regSOUNDCNTX  = 0x084
	regSOUNDBIAS  = 0x088
	regWaveRAM    = 0x090
	regFIFOA      = 0x0A0
	regFIFOB      = 0x0A4
	regSoundEnd   = 0x0A8
)

const (
	// soundMaster は SOUNDCNT_X の、音全体を動かすビット
	soundMaster = 1 << 7
	// soundBiasInitial は、BIOS の起動の処理が終わったあとの SOUNDBIAS
	soundBiasInitial = 0x200
	soundBiasMask    = 0x3FE // 音の真ん中の値のビット

	// sequencerCycles は、長さ・スイープ・エンベロープを進める間隔（512 Hz）
	sequencerCycles = clockHz / 512
)

// apuReadable は、音のレジスタの読めるビット（regSOUND1CNTL から 2 バイトごと）。書くだけのビットと使われていないビットは 0 が読める。
var apuReadable = [(regWaveRAM - regSOUND1CNTL) / 2]uint16{
	0:                                   0x007F,
	(regSOUND1CNTH - regSOUND1CNTL) / 2: 0xFFC0,
	(regSOUND1CNTX - regSOUND1CNTL) / 2: 0x4000,
	(regSOUND2CNTL - regSOUND1CNTL) / 2: 0xFFC0,
	(regSOUND2CNTH - regSOUND1CNTL) / 2: 0x4000,
	(regSOUND3CNTL - regSOUND1CNTL) / 2: 0x00E0,
	(regSOUND3CNTH - regSOUND1CNTL) / 2: 0xE000,
	(regSOUND3CNTX - regSOUND1CNTL) / 2: 0x4000,
	(regSOUND4CNTL - regSOUND1CNTL) / 2: 0xFF00,
	(regSOUND4CNTH - regSOUND1CNTL) / 2: 0x40FF,
	(regSOUNDCNTL - regSOUND1CNTL) / 2:  0xFF77,
	(regSOUNDCNTH - regSOUND1CNTL) / 2:  0x770F,
	(regSOUNDCNTX - regSOUND1CNTL) / 2:  soundMaster,
	(regSOUNDBIAS - regSOUND1CNTL) / 2:  0xC000 | soundBiasMask,
}

// apu は音。サイクルごとには進めず、レジスタを読み書きするときなどに、前に進めた時刻から今までをまとめて進める（catchUp）。
type apu struct {
	// at は、どの時刻まで進めたか
	at int64
	// regs は、音のレジスタの読めるビット
	regs [len(apuReadable)]uint16
	// nextStep は次にシーケンサーを進める時刻、step は何回目か（0〜7）
	nextStep int64
	step     uint8

	pulse1, pulse2 pulseChannel
	sweep          sweep
	wave           waveChannel
	noise          noiseChannel
	fifo           [2]soundFIFO

	sampler sampler
}

func (a *apu) powerOn() {
	a.nextStep = sequencerCycles
	*a.reg(regSOUNDBIAS) = soundBiasInitial
}

// reg は、先頭から off の位置のレジスタの値を持つ場所を返す。
func (a *apu) reg(off uint32) *uint16 {
	return &a.regs[(off-regSOUND1CNTL)/2]
}

func (a *apu) enabled() bool {
	return *a.reg(regSOUNDCNTX)&soundMaster != 0
}

// read は、時刻 now に音のレジスタを読む。先に overflowTimers を呼び、now までの FIFO を進めておくこと（write も同じ）。
// 読めないレジスタなら ok が false。
func (a *apu) read(off uint32, now int64) (v uint16, ok bool) {
	switch {
	case off >= regFIFOA || (off > regSOUNDBIAS+2 && off < regWaveRAM):
		return 0, false
	case off >= regWaveRAM:
		return a.wave.readRAM(off-regWaveRAM, *a.reg(regSOUND3CNTL)), true
	case off == regSOUNDCNTX:
		a.catchUp(now)
		return *a.reg(off) | a.playing(), true
	default:
		return *a.reg(off), true
	}
}

// playing は、鳴っているチャンネル 1〜4 のビットを返す。
func (a *apu) playing() uint16 {
	var v uint16
	for i, on := range [...]bool{a.pulse1.on, a.pulse2.on, a.wave.on, a.noise.on} {
		if on {
			v |= 1 << i
		}
	}
	return v
}

// write は、時刻 now に、音のレジスタのうち mask のビットに v を書く。
func (a *apu) write(off uint32, v, mask uint16, now int64) {
	a.catchUp(now)
	switch {
	case off >= regFIFOA:
		a.fifo[(off-regFIFOA)/4].write(v, mask)
		return
	case off >= regWaveRAM:
		a.wave.writeRAM(off-regWaveRAM, *a.reg(regSOUND3CNTL), v, mask)
		return
	case off < regSOUNDCNTH && !a.enabled():
		return // 音全体が止まっているあいだは、チャンネル 1〜4 のレジスタに書けない
	}
	r := a.reg(off)
	merge(r, v, mask&a.readable(off))
	switch off {
	case regSOUNDCNTH:
		for i := range a.fifo {
			if v&mask&(fifoReset<<(4*i)) != 0 {
				a.fifo[i].reset()
			}
		}
	case regSOUNDCNTX:
		if !a.enabled() {
			a.turnOff()
		}
	default:
		a.writeChannel(off, v, mask)
	}
}

func (*apu) readable(off uint32) uint16 {
	return apuReadable[(off-regSOUND1CNTL)/2]
}

// turnOff は、音全体を止める。チャンネル 1〜4 のレジスタは 0 になる。波形 RAM は残る。
func (a *apu) turnOff() {
	clear(a.regs[:(regSOUNDCNTH-regSOUND1CNTL)/2])
	a.pulse1, a.pulse2, a.sweep = pulseChannel{}, pulseChannel{}, sweep{}
	a.wave = waveChannel{ram: a.wave.ram}
	a.noise = noiseChannel{}
}

// writeChannel は、チャンネル 1〜4 のレジスタに書いたときの処理をする。値はもう regs に入っている。
func (a *apu) writeChannel(off uint32, v, mask uint16) {
	switch off {
	case regSOUND1CNTH:
		a.pulse1.writeDuty(v, mask, *a.reg(off))
	case regSOUND1CNTX:
		if a.pulse1.writeControl(v, mask, *a.reg(regSOUND1CNTH)) {
			a.sweep.trigger(&a.pulse1, *a.reg(regSOUND1CNTL))
		}
	case regSOUND2CNTL:
		a.pulse2.writeDuty(v, mask, *a.reg(off))
	case regSOUND2CNTH:
		a.pulse2.writeControl(v, mask, *a.reg(regSOUND2CNTL))
	case regSOUND3CNTL:
		if *a.reg(off)&wavePlay == 0 {
			a.wave.on = false
		}
	case regSOUND3CNTH:
		if mask&0xFF != 0 {
			a.wave.length.load(waveLengthMax - (v & 0xFF))
		}
	case regSOUND3CNTX:
		a.wave.writeControl(v, mask, *a.reg(regSOUND3CNTL))
	case regSOUND4CNTL:
		a.noise.writeEnvelope(v, mask, *a.reg(off))
	case regSOUND4CNTH:
		a.noise.writeControl(v, mask, *a.reg(regSOUND4CNTL), *a.reg(off))
	}
}

// catchUp は、時刻 now まで進める。
func (a *apu) catchUp(now int64) {
	for a.at < now {
		cycles := min(now, a.nextStep) - a.at
		if a.sampler.rate > 0 {
			cycles = min(cycles, a.sampler.remaining())
		}
		a.run(cycles)
		if a.at == a.nextStep {
			a.nextStep += sequencerCycles
			a.stepSequencer()
		}
	}
}

// run は、進めた時刻（at）を cycles だけ進めて、そのあいだの音を足す。途中で、音の大きさや割り当てが変わらない長さで呼ぶ。
func (a *apu) run(cycles int64) {
	a.at += cycles
	var left, right int64
	if a.enabled() {
		left, right = a.mix(cycles)
	}
	if a.sampler.rate > 0 {
		a.sampler.add(left, right, cycles, int64(*a.reg(regSOUNDBIAS)&soundBiasMask))
	}
}

// mix は、全部のチャンネルを cycles だけ進め、左右の音の大きさの合計（大きさ × サイクル数）を返す。
// 大きさは、SOUNDBIAS と同じ 10 ビットの単位の mixScale 倍。
func (a *apu) mix(cycles int64) (left, right int64) {
	// volume は、下位 8 ビットが左右の音量、上位 8 ビットがチャンネルごとの左右の割り当て
	volume, control := *a.reg(regSOUNDCNTL), *a.reg(regSOUNDCNTH)
	outs := [...]int64{
		a.pulse1.run(cycles, *a.reg(regSOUND1CNTH)),
		a.pulse2.run(cycles, *a.reg(regSOUND2CNTL)),
		a.wave.run(cycles, *a.reg(regSOUND3CNTL), *a.reg(regSOUND3CNTH)),
		a.noise.run(cycles, *a.reg(regSOUND4CNTH)),
	}
	for i, out := range outs {
		if volume>>(8+i)&1 != 0 {
			right += out
		}
		if volume>>(12+i)&1 != 0 {
			left += out
		}
	}
	// 全体の音量は 1〜8、SOUNDCNT_H の割合は 0 = 1 倍（25%）、1 = 2 倍（50%）、2 = 4 倍（100%。禁止の 3 も同じ）。両方の最大をかけると mixScale になる
	ratio := min(control&3, 2)
	right = right * int64((volume&7)+1) << ratio
	left = left * int64((volume>>4&7)+1) << ratio

	for i := range a.fifo {
		out := int64(a.fifo[i].sample) * 2 * mixScale * cycles // 100% は 4 倍なので、50% は 2 倍
		if control>>(2+i)&1 != 0 {
			out *= 2
		}
		flags := control >> (4 * i)
		if flags&fifoRight != 0 {
			right += out
		}
		if flags&fifoLeft != 0 {
			left += out
		}
	}
	return left, right
}

// stepSequencer は 512 Hz の 1 回。2 回に 1 回長さ、4 回に 1 回スイープ、8 回に 1 回エンベロープを進める。
func (a *apu) stepSequencer() {
	a.step = (a.step + 1) & 7
	if !a.enabled() {
		return
	}
	if a.step%2 == 1 {
		a.pulse1.on = a.pulse1.length.clock(a.pulse1.on)
		a.pulse2.on = a.pulse2.length.clock(a.pulse2.on)
		a.wave.on = a.wave.length.clock(a.wave.on)
		a.noise.on = a.noise.length.clock(a.noise.on)
	}
	if a.step%4 == 3 {
		a.sweep.clock(&a.pulse1, *a.reg(regSOUND1CNTL))
	}
	if a.step == 7 {
		a.pulse1.envelope.clock()
		a.pulse2.envelope.clock()
		a.noise.envelope.clock()
	}
}

// takeSamples は、時刻 now までの音のサンプルを返す。返すスライスは、次に進めると上書きされる。
func (a *apu) takeSamples(now int64) []machine.StereoSample {
	a.catchUp(now)
	return a.sampler.take()
}

// silence は、時刻 now までの音のあとに、1 フレームぶんの無音を足す。止まっている時間なので、時刻（at）は進めない。STOP で部品が止まっているあいだも、ウィンドウ版は音のサンプルの数で速さを合わせるため。
func (a *apu) silence(now int64) {
	a.catchUp(now)
	if a.sampler.rate <= 0 {
		return
	}
	for left := int64(cyclesPerFrame); left > 0; {
		cycles := min(left, a.sampler.remaining())
		a.sampler.add(0, 0, cycles, soundBiasInitial)
		left -= cycles
	}
}
