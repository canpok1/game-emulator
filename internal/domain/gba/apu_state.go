package gba

import (
	"errors"
	"fmt"
)

// apuState は音の状態。サンプルを作っている途中経過（sampler）は入れない。
type apuState struct {
	At        int64    `json:"at"`
	Registers []uint16 `json:"registers"`
	NextStep  int64    `json:"next_step"`
	Step      uint8    `json:"step"`

	Channel1 pulseState   `json:"channel1"`
	Sweep    sweepState   `json:"sweep"`
	Channel2 pulseState   `json:"channel2"`
	Channel3 waveState    `json:"channel3"`
	Channel4 noiseState   `json:"channel4"`
	FIFO     [2]fifoState `json:"fifo"`
}

// lengthState は音の長さ。
type lengthState struct {
	Left uint16 `json:"left"`
	Used bool   `json:"used"`
}

// envelopeState はエンベロープ。
type envelopeState struct {
	Volume   int64 `json:"volume"`
	Up       bool  `json:"up"`
	Interval uint8 `json:"interval"`
	Left     uint8 `json:"left"`
}

// pulseState は矩形波のチャンネル。
type pulseState struct {
	On        bool          `json:"on"`
	Frequency uint16        `json:"frequency"`
	Length    lengthState   `json:"length"`
	Envelope  envelopeState `json:"envelope"`
	Position  uint8         `json:"position"`
	Left      int64         `json:"left"`
}

// sweepState はチャンネル 1 のスイープ。
type sweepState struct {
	Frequency uint16 `json:"frequency"`
	On        bool   `json:"on"`
	Left      uint8  `json:"left"`
}

// waveState は波形のチャンネル。
type waveState struct {
	On        bool        `json:"on"`
	Frequency uint16      `json:"frequency"`
	Length    lengthState `json:"length"`
	Position  int         `json:"position"`
	Left      int64       `json:"left"`
	RAM       []hexBytes  `json:"ram"`
}

// noiseState は雑音のチャンネル。
type noiseState struct {
	On       bool          `json:"on"`
	Length   lengthState   `json:"length"`
	Envelope envelopeState `json:"envelope"`
	LFSR     uint16        `json:"lfsr"`
	High     bool          `json:"high"`
	Left     int64         `json:"left"`
}

// fifoState は DMA の音のチャンネル。
type fifoState struct {
	Data   []int8 `json:"data"`
	First  int    `json:"first"`
	Count  int    `json:"count"`
	Sample int8   `json:"sample"`
}

func (l soundLength) state() lengthState { return lengthState{Left: l.left, Used: l.used} }

func (s lengthState) length() soundLength { return soundLength{left: s.Left, used: s.Used} }

func (e envelope) state() envelopeState {
	return envelopeState{Volume: e.volume, Up: e.up, Interval: e.interval, Left: e.left}
}

func (s envelopeState) envelope() envelope {
	return envelope{volume: s.Volume, up: s.Up, interval: s.Interval, left: s.Left}
}

func (c *pulseChannel) state() pulseState {
	return pulseState{
		On: c.on, Frequency: c.frequency, Length: c.length.state(), Envelope: c.envelope.state(), Position: c.position, Left: c.left,
	}
}

func (s *pulseState) channel() pulseChannel {
	return pulseChannel{
		on: s.On, frequency: s.Frequency, length: s.Length.length(), envelope: s.Envelope.envelope(), position: s.Position, left: s.Left,
	}
}

func (a *apu) state() apuState {
	w, n := &a.wave, &a.noise
	s := apuState{
		At: a.at, Registers: a.regs[:], NextStep: a.nextStep, Step: a.step,
		Channel1: a.pulse1.state(), Channel2: a.pulse2.state(),
		Sweep: sweepState{Frequency: a.sweep.frequency, On: a.sweep.on, Left: a.sweep.left},
		Channel3: waveState{
			On: w.on, Frequency: w.frequency, Length: w.length.state(), Position: w.position, Left: w.left,
			RAM: []hexBytes{w.ram[0][:], w.ram[1][:]},
		},
		Channel4: noiseState{On: n.on, Length: n.length.state(), Envelope: n.envelope.state(), LFSR: n.lfsr, High: n.high, Left: n.left},
	}
	for i := range a.fifo {
		f := &a.fifo[i]
		s.FIFO[i] = fifoState{Data: f.data[:], First: f.first, Count: f.count, Sample: f.sample}
	}
	return s
}

// validateSoundLeft は、チャンネルが次に進むまでのサイクル数を確かめる。鳴っているのに 0 だと、いつまでも進まない。
func validateSoundLeft(key string, on bool, left int64) error {
	if !on {
		return nil
	}
	return checkStateRange(key, left, 1, stateTimeMax)
}

func (s *pulseState) validate(key string) error {
	return errors.Join(
		checkStateRange(key+".frequency", int64(s.Frequency), 0, soundFrequency),
		checkStateRange(key+".envelope.volume", s.Envelope.Volume, 0, volumeMax),
		checkStateRange(key+".position", int64(s.Position), 0, 7),
		validateSoundLeft(key+".left", s.On, s.Left),
	)
}

// validate は、時刻 now の状態として使えるかを確かめる。
func (s *apuState) validate(now int64) error {
	errs := []error{
		checkStateRange("apu.at", s.At, max(now-cyclesPerFrame, 0), now), // RunFrame の終わりに now まで進めている。電源を入れた直後だけ少し遅れている
		checkStateSize("apu.registers", len(s.Registers), len(apuReadable)),
		checkStateRange("apu.next_step", s.NextStep, s.At+1, s.At+sequencerCycles),
		checkStateRange("apu.step", int64(s.Step), 0, 7),
		s.Channel1.validate("apu.channel1"),
		s.Channel2.validate("apu.channel2"),
		checkStateRange("apu.sweep.frequency", int64(s.Sweep.Frequency), 0, soundFrequency),
		checkStateRange("apu.channel3.frequency", int64(s.Channel3.Frequency), 0, soundFrequency),
		checkStateRange("apu.channel3.position", int64(s.Channel3.Position), 0, 2*waveBankDigits-1),
		validateSoundLeft("apu.channel3.left", s.Channel3.On, s.Channel3.Left),
		checkStateSize("apu.channel3.ram", len(s.Channel3.RAM), 2),
		checkStateRange("apu.channel4.envelope.volume", s.Channel4.Envelope.Volume, 0, volumeMax),
		validateSoundLeft("apu.channel4.left", s.Channel4.On, s.Channel4.Left),
	}
	for i, bank := range s.Channel3.RAM {
		errs = append(errs, checkStateSize(fmt.Sprintf("apu.channel3.ram[%d]", i), len(bank), waveBankSize))
	}
	for i, f := range s.FIFO {
		key := fmt.Sprintf("apu.fifo[%d]", i)
		errs = append(errs,
			checkStateSize(key+".data", len(f.Data), fifoSize),
			checkStateRange(key+".first", int64(f.First), 0, fifoSize-1),
			checkStateRange(key+".count", int64(f.Count), 0, fifoSize))
	}
	return errors.Join(errs...)
}

func (a *apu) setState(s apuState) {
	a.at, a.nextStep, a.step = s.At, s.NextStep, s.Step
	copy(a.regs[:], s.Registers)
	a.pulse1, a.pulse2 = s.Channel1.channel(), s.Channel2.channel()
	a.sweep = sweep{frequency: s.Sweep.Frequency, on: s.Sweep.On, left: s.Sweep.Left}
	w, n := &s.Channel3, &s.Channel4
	a.wave = waveChannel{on: w.On, frequency: w.Frequency, length: w.Length.length(), position: w.Position, left: w.Left}
	for i, bank := range w.RAM {
		copy(a.wave.ram[i][:], bank)
	}
	a.noise = noiseChannel{on: n.On, length: n.Length.length(), envelope: n.Envelope.envelope(), lfsr: n.LFSR, high: n.High, left: n.Left}
	for i, f := range s.FIFO {
		a.fifo[i] = soundFIFO{first: f.First, count: f.Count, sample: f.Sample}
		copy(a.fifo[i].data[:], f.Data)
	}
}
