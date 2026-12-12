package gb

import "errors"

// apuState は音の状態（docs/development/state-format.md の「GB」の apu）。音を間引く途中経過（サンプラー）は入れない。
type apuState struct {
	Power  bool       `json:"power"`
	CH1    pulseState `json:"ch1"`
	Sweep  sweepState `json:"sweep"`
	CH2    pulseState `json:"ch2"`
	CH3    waveState  `json:"ch3"`
	CH4    noiseState `json:"ch4"`
	NR50   byte       `json:"nr50"`
	NR51   byte       `json:"nr51"`
	DIVAPU byte       `json:"div_apu"`
}

// lengthState は長さのタイマー。
type lengthState struct {
	Remain  int  `json:"remain"`
	Enabled bool `json:"enabled"`
}

// envelopeState はエンベロープ。
type envelopeState struct {
	Register byte `json:"register"`
	Volume   byte `json:"volume"`
	Up       bool `json:"up"`
	Pace     byte `json:"pace"`
	Timer    byte `json:"timer"`
}

// pulseState は矩形波のチャンネル。
type pulseState struct {
	Active   bool          `json:"active"`
	Duty     byte          `json:"duty"`
	Length   lengthState   `json:"length"`
	Envelope envelopeState `json:"envelope"`
	Period   uint16        `json:"period"`
	Timer    uint16        `json:"timer"`
	Step     byte          `json:"step"`
	Clocking bool          `json:"clocking"`
	Silent   bool          `json:"silent"`
}

// sweepState は CH1 のスイープ。
type sweepState struct {
	Register byte   `json:"register"`
	Shadow   uint16 `json:"shadow"`
	Enabled  bool   `json:"enabled"`
	Timer    byte   `json:"timer"`
	Negated  bool   `json:"negated"`
}

// waveState は波形のチャンネル。
type waveState struct {
	Active  bool        `json:"active"`
	DACOn   bool        `json:"dac_on"`
	Length  lengthState `json:"length"`
	Level   byte        `json:"level"`
	Period  uint16      `json:"period"`
	Timer   uint16      `json:"timer"`
	Index   byte        `json:"index"`
	Sample  byte        `json:"sample"`
	RAM     hexBytes    `json:"ram"`
	ReadNow bool        `json:"read_now"`
}

// noiseState はノイズのチャンネル。
type noiseState struct {
	Active   bool          `json:"active"`
	Length   lengthState   `json:"length"`
	Envelope envelopeState `json:"envelope"`
	Poly     byte          `json:"poly"`
	Timer    uint32        `json:"timer"`
	LFSR     uint16        `json:"lfsr"`
	Out      byte          `json:"out"`
}

// 状態の値の範囲。
const (
	maxVolume = 15
	// maxEnvelopeTimer はエンベロープのタイマーの最大（間隔 0 を 8 として数え、トリガーで 1 多くなることがある）。
	maxEnvelopeTimer = apuPeriodZero + 1
	// maxPeriodTimer は周期のカウンタの最大（周期の値 0 のとき 2048）。
	maxPeriodTimer = apuPeriodMax + 1
	// maxNoiseTimer はノイズの LFSR を進める間隔の最大（分周 7、シフト 15）。
	maxNoiseTimer = 28 << 15
	maxLFSR       = 0x7FFF
)

func lengthStateOf(l apuLength) lengthState { return lengthState{Remain: l.remain, Enabled: l.enabled} }

func envelopeStateOf(e apuEnvelope) envelopeState {
	return envelopeState{Register: e.reg, Volume: e.volume, Up: e.up, Pace: e.pace, Timer: e.timer}
}

func pulseStateOf(p apuPulse) pulseState {
	return pulseState{
		Active: p.active, Duty: p.duty, Length: lengthStateOf(p.length), Envelope: envelopeStateOf(p.envelope),
		Period: p.period, Timer: p.timer, Step: p.step, Clocking: p.clocking, Silent: p.silent,
	}
}

func (a *apu) state() apuState {
	return apuState{
		Power: a.power,
		CH1:   pulseStateOf(a.ch1),
		Sweep: sweepState{Register: a.sweep.reg, Shadow: a.sweep.shadow, Enabled: a.sweep.enabled, Timer: a.sweep.timer, Negated: a.sweep.negated},
		CH2:   pulseStateOf(a.ch2),
		CH3: waveState{
			Active: a.ch3.active, DACOn: a.ch3.dacOn, Length: lengthStateOf(a.ch3.length), Level: a.ch3.level,
			Period: a.ch3.period, Timer: a.ch3.timer, Index: a.ch3.index, Sample: a.ch3.sample, RAM: hexBytes(a.ch3.ram[:]), ReadNow: a.ch3.readNow,
		},
		CH4: noiseState{
			Active: a.ch4.active, Length: lengthStateOf(a.ch4.length), Envelope: envelopeStateOf(a.ch4.envelope),
			Poly: a.ch4.poly, Timer: a.ch4.timer, LFSR: a.ch4.lfsr, Out: a.ch4.out,
		},
		NR50:   a.nr50,
		NR51:   a.nr51,
		DIVAPU: a.divAPU,
	}
}

func (s *lengthState) validate(key string, maxRemain int) error {
	return checkStateRange(key+".remain", s.Remain, maxRemain)
}

func (s *envelopeState) validate(key string) error {
	return errors.Join(
		checkStateRange(key+".volume", int(s.Volume), maxVolume),
		checkStateRange(key+".pace", int(s.Pace), envPaceMask),
		checkStateRange(key+".timer", int(s.Timer), maxEnvelopeTimer),
	)
}

func (s *pulseState) validate(key string) error {
	return errors.Join(
		checkStateRange(key+".duty", int(s.Duty), len(apuDuty)-1),
		s.Length.validate(key+".length", 64),
		s.Envelope.validate(key+".envelope"),
		checkStateRange(key+".period", int(s.Period), apuPeriodMax),
		checkStateRange(key+".timer", int(s.Timer), maxPeriodTimer),
		checkStateRange(key+".step", int(s.Step), len(apuDuty[0])-1),
	)
}

func (s *apuState) validate() error {
	return errors.Join(
		s.CH1.validate("apu.ch1"),
		checkStateRange("apu.sweep.shadow", int(s.Sweep.Shadow), apuPeriodMax),
		checkStateRange("apu.sweep.timer", int(s.Sweep.Timer), apuPeriodZero),
		s.CH2.validate("apu.ch2"),
		s.CH3.Length.validate("apu.ch3.length", 256),
		checkStateRange("apu.ch3.level", int(s.CH3.Level), waveLevelMask),
		checkStateRange("apu.ch3.period", int(s.CH3.Period), apuPeriodMax),
		checkStateRange("apu.ch3.timer", int(s.CH3.Timer), maxPeriodTimer),
		checkStateRange("apu.ch3.index", int(s.CH3.Index), waveRAMSize*2-1),
		checkStateRange("apu.ch3.sample", int(s.CH3.Sample), maxVolume),
		checkStateSize("apu.ch3.ram", len(s.CH3.RAM), waveRAMSize),
		s.CH4.Length.validate("apu.ch4.length", 64),
		s.CH4.Envelope.validate("apu.ch4.envelope"),
		checkStateRange("apu.ch4.timer", int(s.CH4.Timer), maxNoiseTimer),
		checkStateRange("apu.ch4.lfsr", int(s.CH4.LFSR), maxLFSR),
		checkStateRange("apu.ch4.out", int(s.CH4.Out), 1),
	)
}

func (l *apuLength) setState(s lengthState) { l.remain, l.enabled = s.Remain, s.Enabled }

func (e *apuEnvelope) setState(s envelopeState) {
	e.reg, e.volume, e.up, e.pace, e.timer = s.Register, s.Volume, s.Up, s.Pace, s.Timer
}

func (p *apuPulse) setState(s pulseState) {
	p.active, p.duty = s.Active, s.Duty
	p.length.setState(s.Length)
	p.envelope.setState(s.Envelope)
	p.period, p.timer, p.step, p.clocking, p.silent = s.Period, s.Timer, s.Step, s.Clocking, s.Silent
}

func (a *apu) setState(s apuState) {
	a.power = s.Power
	a.ch1.setState(s.CH1)
	a.sweep = apuSweep{reg: s.Sweep.Register, shadow: s.Sweep.Shadow, enabled: s.Sweep.Enabled, timer: s.Sweep.Timer, negated: s.Sweep.Negated}
	a.ch2.setState(s.CH2)
	w := s.CH3
	a.ch3.active, a.ch3.dacOn, a.ch3.level, a.ch3.period, a.ch3.timer = w.Active, w.DACOn, w.Level, w.Period, w.Timer
	a.ch3.length.setState(w.Length)
	a.ch3.index, a.ch3.sample, a.ch3.readNow = w.Index, w.Sample, w.ReadNow
	copy(a.ch3.ram[:], w.RAM)
	n := s.CH4
	a.ch4.active, a.ch4.poly, a.ch4.timer, a.ch4.lfsr, a.ch4.out = n.Active, n.Poly, n.Timer, n.LFSR, n.Out
	a.ch4.length.setState(n.Length)
	a.ch4.envelope.setState(n.Envelope)
	a.nr50, a.nr51, a.divAPU = s.NR50, s.NR51, s.DIVAPU
}
