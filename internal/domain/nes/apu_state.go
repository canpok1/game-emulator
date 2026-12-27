package nes

import (
	"errors"
	"fmt"
)

// apuState は APU の状態。音を間引く途中経過（apuSampler）は含めない（読み込んだあとも鳴らしている続きのまま使う）。
type apuState struct {
	FrameCounter   apuFrameCounterState    `json:"frame_counter"`
	LengthCounters []apuLengthCounterState `json:"length_counters"` // 矩形波 1・矩形波 2・三角波・ノイズの順
	Pulse1         apuPulseState           `json:"pulse1"`
	Pulse2         apuPulseState           `json:"pulse2"`
	Triangle       apuTriangleState        `json:"triangle"`
	Noise          apuNoiseState           `json:"noise"`
	DMC            apuDMCState             `json:"dmc"`
	Cycles         uint64                  `json:"cpu_cycles"`
	IRQActive      bool                    `json:"irq_line"`
}

type apuFrameCounterState struct {
	FiveStep   bool `json:"five_step"`
	IRQInhibit bool `json:"irq_inhibit"`
	IRQFlag    bool `json:"irq_flag"`
	Cycle      int  `json:"cycle"`
	WriteDelay int  `json:"write_delay"`
	WriteValue byte `json:"write_value"`
	// IRQClearPending は $4015 を読み、次の get サイクルの頭でフレーム割り込みフラグを下ろすのを待っているか
	IRQClearPending bool `json:"irq_clear_pending"`
}

type apuLengthCounterState struct {
	Enabled bool `json:"enabled"`
	Halt    bool `json:"halt"`
	Value   byte `json:"value"`
}

type apuEnvelopeState struct {
	Start    bool `json:"start"`
	Loop     bool `json:"loop"`
	Constant bool `json:"constant"`
	Volume   byte `json:"volume"`
	Divider  byte `json:"divider"`
	Decay    byte `json:"decay"`
}

// apuPulseState は矩形波の状態。長さカウンタは length_counters に入る。
type apuPulseState struct {
	Duty         byte             `json:"duty"`
	Step         byte             `json:"step"`
	TimerPeriod  uint16           `json:"timer_period"`
	TimerValue   uint16           `json:"timer_value"`
	Envelope     apuEnvelopeState `json:"envelope"`
	SweepEnabled bool             `json:"sweep_enabled"`
	SweepPeriod  byte             `json:"sweep_period"`
	SweepNegate  bool             `json:"sweep_negate"`
	SweepShift   byte             `json:"sweep_shift"`
	SweepDivider byte             `json:"sweep_divider"`
	SweepReload  bool             `json:"sweep_reload"`
}

type apuTriangleState struct {
	Step         byte   `json:"step"`
	TimerPeriod  uint16 `json:"timer_period"`
	TimerValue   uint16 `json:"timer_value"`
	Control      bool   `json:"control"`
	LinearReload byte   `json:"linear_reload"`
	LinearValue  byte   `json:"linear_value"`
	ReloadFlag   bool   `json:"reload_flag"`
}

type apuNoiseState struct {
	Mode        bool             `json:"mode"`
	TimerPeriod uint16           `json:"timer_period"`
	TimerValue  uint16           `json:"timer_value"`
	Shift       uint16           `json:"shift"`
	Envelope    apuEnvelopeState `json:"envelope"`
}

type apuDMCState struct {
	IRQEnabled     bool   `json:"irq_enabled"`
	Loop           bool   `json:"loop"`
	IRQFlag        bool   `json:"irq_flag"`
	TimerPeriod    uint16 `json:"timer_period"`
	TimerValue     uint16 `json:"timer_value"`
	SampleAddress  uint16 `json:"sample_address"`
	SampleLength   uint16 `json:"sample_length"`
	CurrentAddress uint16 `json:"current_address"`
	BytesRemaining uint16 `json:"bytes_remaining"`
	SampleBuffer   byte   `json:"sample_buffer"`
	BufferFilled   bool   `json:"buffer_filled"`
	Shift          byte   `json:"shift"`
	BitsRemaining  byte   `json:"bits_remaining"`
	Silence        bool   `json:"silence"`
	OutputLevel    byte   `json:"output_level"`
	LoadDelay      byte   `json:"load_delay"` // $4015 で始めてからロード DMA を頼むまでに残っている APU サイクルの区切り（0〜2）
	// DisableDelay は $4015 で無効にしてから残りバイトを 0 にするまでに残っている CPU サイクル（0〜5）
	DisableDelay       byte `json:"disable_delay"`
	ImplicitAbortArmed bool `json:"implicit_abort_armed"` // 1 サイクルだけの DMA が起きうる時機に有効にしたか
	OneCycleDMA        bool `json:"one_cycle_dma"`        // 1 サイクルだけの DMA を頼んでいるか
}

func (a *apu) state() apuState {
	a.catchUp()
	f := a.frameCounter
	s := apuState{
		FrameCounter: apuFrameCounterState{
			FiveStep: f.fiveStep, IRQInhibit: f.irqInhibit, IRQFlag: f.irqFlag,
			Cycle: f.cycle, WriteDelay: f.writeDelay, WriteValue: f.writeValue,
			IRQClearPending: f.irqClearPending,
		},
		LengthCounters: make([]apuLengthCounterState, 0, len(a.lengthCounters)),
		Pulse1:         a.pulse1.state(),
		Pulse2:         a.pulse2.state(),
		Triangle: apuTriangleState{
			Step: a.triangle.step, TimerPeriod: a.triangle.timerPeriod, TimerValue: a.triangle.timerValue,
			Control: a.triangle.control, LinearReload: a.triangle.linearReload, LinearValue: a.triangle.linearValue,
			ReloadFlag: a.triangle.reloadFlag,
		},
		Noise: apuNoiseState{
			Mode: a.noise.mode, TimerPeriod: a.noise.timerPeriod, TimerValue: a.noise.timerValue,
			Shift: a.noise.shift, Envelope: a.noise.envelope.state(),
		},
		DMC: apuDMCState{
			IRQEnabled: a.dmc.irqEnabled, Loop: a.dmc.loop, IRQFlag: a.dmc.irqFlag,
			TimerPeriod: a.dmc.timerPeriod, TimerValue: a.dmc.timerValue,
			SampleAddress: a.dmc.sampleAddress, SampleLength: a.dmc.sampleLength,
			CurrentAddress: a.dmc.currentAddress, BytesRemaining: a.dmc.bytesRemaining,
			SampleBuffer: a.dmc.sampleBuffer, BufferFilled: a.dmc.bufferFilled,
			Shift: a.dmc.shift, BitsRemaining: a.dmc.bitsRemaining, Silence: a.dmc.silence, OutputLevel: a.dmc.outputLevel,
			DisableDelay: a.dmc.disableDelay, ImplicitAbortArmed: a.dmc.implicitAbortArmed, OneCycleDMA: a.dmc.oneCycleDMA,
			LoadDelay: a.dmc.loadDelay,
		},
		Cycles:    a.cycles,
		IRQActive: a.irqActive,
	}
	for _, l := range a.lengthCounters {
		s.LengthCounters = append(s.LengthCounters, apuLengthCounterState{Enabled: l.enabled, Halt: l.halt, Value: l.counter})
	}
	return s
}

func (p *apuPulse) state() apuPulseState {
	return apuPulseState{
		Duty: p.duty, Step: p.step, TimerPeriod: p.timerPeriod, TimerValue: p.timerValue,
		Envelope:     p.envelope.state(),
		SweepEnabled: p.sweepEnabled, SweepPeriod: p.sweepPeriod, SweepNegate: p.sweepNegate,
		SweepShift: p.sweepShift, SweepDivider: p.sweepDivider, SweepReload: p.sweepReload,
	}
}

func (e *apuEnvelope) state() apuEnvelopeState {
	return apuEnvelopeState{Start: e.start, Loop: e.loop, Constant: e.constant, Volume: e.volume, Divider: e.divider, Decay: e.decay}
}

// validate は値が範囲に入っているかを確かめる（表を引くところで範囲外にならない値）。
func (s *apuState) validate() error {
	errs := []error{
		checkStateRange("apu.frame_counter.cycle", s.FrameCounter.Cycle, frameFiveStepEndCycle),
		checkStateRange("apu.frame_counter.write_delay", s.FrameCounter.WriteDelay, 4),
		s.Pulse1.validate("apu.pulse1"),
		s.Pulse2.validate("apu.pulse2"),
		checkStateRange("apu.triangle.step", int(s.Triangle.Step), 31),
		checkStateRange("apu.triangle.timer_period", int(s.Triangle.TimerPeriod), 0x07FF),
		checkStateRange("apu.triangle.linear_reload", int(s.Triangle.LinearReload), 0x7F),
		checkStateRange("apu.triangle.linear_value", int(s.Triangle.LinearValue), 0x7F),
		checkStateRange("apu.noise.shift", int(s.Noise.Shift), 0x7FFF),
		s.Noise.Envelope.validate("apu.noise.envelope"),
		checkStateRange("apu.dmc.output_level", int(s.DMC.OutputLevel), 0x7F),
		checkStateRange("apu.dmc.bits_remaining", int(s.DMC.BitsRemaining), 8),
		checkStateRange("apu.dmc.load_delay", int(s.DMC.LoadDelay), dmcLoadDelay),
		checkStateRange("apu.dmc.disable_delay", int(s.DMC.DisableDelay), dmcDisableDelayGet+dmcDisableDelayOnTimerReload),
	}
	if len(s.LengthCounters) != apuLengthChannels {
		errs = append(errs, fmt.Errorf("failed to validate NES state, length counter count mismatch; key: apu.length_counters, want: %v, got: %v", apuLengthChannels, len(s.LengthCounters)))
	}
	return errors.Join(errs...)
}

func (s *apuPulseState) validate(key string) error {
	return errors.Join(
		checkStateRange(key+".duty", int(s.Duty), 3),
		checkStateRange(key+".step", int(s.Step), 7),
		checkStateRange(key+".timer_period", int(s.TimerPeriod), 0x07FF),
		checkStateRange(key+".sweep_period", int(s.SweepPeriod), 7),
		checkStateRange(key+".sweep_shift", int(s.SweepShift), 7),
		checkStateRange(key+".sweep_divider", int(s.SweepDivider), 7),
		s.Envelope.validate(key+".envelope"),
	)
}

func (s *apuEnvelopeState) validate(key string) error {
	return errors.Join(
		checkStateRange(key+".volume", int(s.Volume), 15),
		checkStateRange(key+".divider", int(s.Divider), 15),
		checkStateRange(key+".decay", int(s.Decay), 15),
	)
}

// setState は validate を通った状態を戻す。IRQ の線の状態は CPU の状態にも入っているので、CPU へは伝え直さない。
func (a *apu) setState(s apuState) {
	a.catchUp()
	a.mixStale = true
	f := s.FrameCounter
	*a.frameCounter = apuFrameCounter{
		fiveStep: f.FiveStep, irqInhibit: f.IRQInhibit, irqFlag: f.IRQFlag,
		cycle: f.Cycle, writeDelay: f.WriteDelay, writeValue: f.WriteValue,
		irqClearPending: f.IRQClearPending,
	}
	for i, l := range s.LengthCounters {
		*a.lengthCounters[i] = apuLengthCounter{enabled: l.Enabled, halt: l.Halt, counter: l.Value}
	}
	a.pulse1.setState(s.Pulse1)
	a.pulse2.setState(s.Pulse2)
	t := s.Triangle
	a.triangle.step, a.triangle.timerPeriod, a.triangle.timerValue = t.Step, t.TimerPeriod, t.TimerValue
	a.triangle.control, a.triangle.linearReload, a.triangle.linearValue, a.triangle.reloadFlag = t.Control, t.LinearReload, t.LinearValue, t.ReloadFlag
	n := s.Noise
	a.noise.mode, a.noise.timerPeriod, a.noise.timerValue, a.noise.shift = n.Mode, n.TimerPeriod, n.TimerValue, n.Shift
	a.noise.envelope.setState(n.Envelope)
	d := s.DMC
	*a.dmc = apuDMC{
		irqEnabled: d.IRQEnabled, loop: d.Loop, irqFlag: d.IRQFlag,
		timerPeriod: d.TimerPeriod, timerValue: d.TimerValue,
		sampleAddress: d.SampleAddress, sampleLength: d.SampleLength,
		currentAddress: d.CurrentAddress, bytesRemaining: d.BytesRemaining,
		sampleBuffer: d.SampleBuffer, bufferFilled: d.BufferFilled,
		shift: d.Shift, bitsRemaining: d.BitsRemaining, silence: d.Silence, outputLevel: d.OutputLevel,
		loadDelay: d.LoadDelay, disableDelay: d.DisableDelay,
		implicitAbortArmed: d.ImplicitAbortArmed, oneCycleDMA: d.OneCycleDMA,
	}
	a.cycles = s.Cycles
	a.irqActive = s.IRQActive
	a.deferLimit = a.cyclesToNextEvent()
}

func (p *apuPulse) setState(s apuPulseState) {
	p.duty, p.step, p.timerPeriod, p.timerValue = s.Duty, s.Step, s.TimerPeriod, s.TimerValue
	p.envelope.setState(s.Envelope)
	p.sweepEnabled, p.sweepPeriod, p.sweepNegate = s.SweepEnabled, s.SweepPeriod, s.SweepNegate
	p.sweepShift, p.sweepDivider, p.sweepReload = s.SweepShift, s.SweepDivider, s.SweepReload
}

func (e *apuEnvelope) setState(s apuEnvelopeState) {
	*e = apuEnvelope{start: s.Start, loop: s.Loop, constant: s.Constant, volume: s.Volume, divider: s.Divider, decay: s.Decay}
}
