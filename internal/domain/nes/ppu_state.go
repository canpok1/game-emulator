package nes

import (
	"errors"
	"fmt"
)

// ppuState は PPU の状態。描いている途中の画面は含めない（読み込んだ次のフレームで描き直される）。
type ppuState struct {
	Registers         ppuRegistersState         `json:"registers"`
	InternalRegisters ppuInternalRegistersState `json:"internal_registers"`
	Background        ppuBackgroundState        `json:"background"`
	Sprite            ppuSpriteState            `json:"sprite"`
	Dot               uint16                    `json:"dot"`
	Scanline          uint16                    `json:"scanline"`
	OddFrame          bool                      `json:"odd_frame"`
	ReadBuffer        byte                      `json:"read_buffer"`
	IOLatch           byte                      `json:"io_latch"`
	Rendered          bool                      `json:"frame_returned"`
	// IgnoreWrites は電源投入直後で、$2000・$2001・$2005・$2006 への書き込みを無視しているあいだ true
	IgnoreWrites bool `json:"ignore_writes"`
	// IOLatchDecay は I/O ラッチの bit 0〜7 が 0 に消えるまでの残りフレーム数
	IOLatchDecay []int `json:"io_latch_decay"`
	// SpriteEvaluation はスプライト評価の途中の状態
	SpriteEvaluation spriteEvaluationState `json:"sprite_evaluation"`
	// SpriteFetch はスプライトのパターンの取得の途中の値
	SpriteFetch spriteFetchState `json:"sprite_fetch"`
	// AddressBus は PPU のアドレスバスとオクタルラッチ
	AddressBus ppuAddressBusState `json:"address_bus"`
	// DataAccess は PPUDATA の読み書きと、$2006 から v へ写すまでの途中の状態
	DataAccess ppuDataAccessState `json:"data_access"`
	// MaskDelay は PPUMASK に書いて、表示のビットがまだ効いていない値
	MaskDelay ppuMaskDelayState `json:"mask_delay"`
	// OAMCorruption は待っている OAM の破損
	OAMCorruption oamCorruptionState `json:"oam_corruption"`
	// SpriteZeroHitPending は前のドットでスプライト0ヒットが起き、次のドットでフラグが立つところなら true
	SpriteZeroHitPending bool `json:"sprite_zero_hit_pending"`
}

// spriteEvaluationState はスプライト評価の途中の状態。
type spriteEvaluationState struct {
	SecondaryOAM hexBytes `json:"secondary_oam"`
	Buffer       byte     `json:"buffer"`
	Address      byte     `json:"secondary_oam_address"`
	Full         bool     `json:"secondary_oam_full"`
	Step         byte     `json:"step"`
	NinthFound   bool     `json:"ninth_found"`
	Wrapped      bool     `json:"oamaddr_wrapped"`
	ZeroFound    bool     `json:"sprite_zero_found"`
	// ResetDelay はセカンダリ OAM のアドレスを戻すまでの残りドット数（0〜2）
	ResetDelay byte `json:"reset_delay"`
}

// ppuAddressBusState は PPU のアドレスバスとオクタルラッチ。
type ppuAddressBusState struct {
	Address    uint16 `json:"address"`
	OctalLatch byte   `json:"octal_latch"`
}

// ppuMaskDelayState は PPUMASK に書いた値と、表示のビットが効くまでの残りドット数。
type ppuMaskDelayState struct {
	Mask byte `json:"mask"`
	Dots byte `json:"dots"`
}

// oamCorruptionState は待っている OAM の破損と、上書きする行（描画を止めたときのセカンダリ OAM のアドレス）。
type oamCorruptionState struct {
	Pending bool `json:"pending"`
	Row     byte `json:"row"`
}

// ppuDataAccessState は PPUDATA の読み書きと、$2006 から v へ写すまでの途中の状態。
type ppuDataAccessState struct {
	// Read・Write は途中の読み出し・書き込み。bit n は残り n ドットのもの
	Read  byte `json:"read"`
	Write byte `json:"write"`
	// Value は書く値
	Value byte `json:"value"`
	// VUpdateDelay は $2006 の 2 回目の書き込みから t を v へ写すまでの残りドット数
	VUpdateDelay byte `json:"v_update_delay"`
}

// spriteFetchState はスプライトのパターンの取得で読んだ Y・タイル・属性。
type spriteFetchState struct {
	Y         byte `json:"y"`
	Tile      byte `json:"tile"`
	Attribute byte `json:"attribute"`
}

// ppuRegistersState は $2000〜$2003 のレジスタ。
type ppuRegistersState struct {
	Ctrl           byte `json:"ppuctrl"`
	Mask           byte `json:"ppumask"`
	VBlank         bool `json:"vblank"`
	SpriteZeroHit  bool `json:"sprite_zero_hit"`
	SpriteOverflow bool `json:"sprite_overflow"`
	OAMAddr        byte `json:"oamaddr"`
}

// ppuInternalRegistersState は内部レジスタ v・t・x・w。
type ppuInternalRegistersState struct {
	V uint16 `json:"v"`
	T uint16 `json:"t"`
	X byte   `json:"x"`
	W byte   `json:"w"`
}

// ppuBackgroundState は BG のシフトレジスタと次のタイル。
type ppuBackgroundState struct {
	PatternL       uint16 `json:"pattern_shift_low"`
	PatternH       uint16 `json:"pattern_shift_high"`
	AttributeL     byte   `json:"attribute_shift_low"`
	AttributeH     byte   `json:"attribute_shift_high"`
	AttributeLatch byte   `json:"attribute_latch"`
	NextTile       byte   `json:"next_tile_index"`
	NextAttribute  byte   `json:"next_attribute"`
	NextPatternL   byte   `json:"next_pattern_low"`
	NextPatternH   byte   `json:"next_pattern_high"`
}

// ppuSpriteState は OAM と、描画の回路のスプライト 8 個（セカンダリ OAM の順）。
type ppuSpriteState struct {
	OAM   hexBytes          `json:"oam"`
	Lines []lineSpriteState `json:"line_sprites"`
	// Zero は line_sprites の先頭がスプライト0か
	Zero bool `json:"sprite_zero"`
}

// lineSpriteState は描画の回路のスプライト 1 個。
type lineSpriteState struct {
	Counter   byte `json:"counter"`
	Attribute byte `json:"attribute"`
	PatternL  byte `json:"pattern_low"`
	PatternH  byte `json:"pattern_high"`
}

func (p *ppu) state() ppuState {
	p.catchUp()
	e := p.eval
	s := ppuState{
		Registers: ppuRegistersState{
			Ctrl:           byte(p.ctrl),
			Mask:           byte(p.mask),
			VBlank:         p.status.vblank,
			SpriteZeroHit:  p.status.spriteZeroHit,
			SpriteOverflow: p.status.spriteOverflow,
			OAMAddr:        p.oamAddr,
		},
		InternalRegisters: ppuInternalRegistersState{V: p.scroll.v, T: p.scroll.t, X: p.scroll.x, W: p.scroll.w},
		Background: ppuBackgroundState{
			PatternL:       p.bg.patternL,
			PatternH:       p.bg.patternH,
			AttributeL:     p.bg.attributeL,
			AttributeH:     p.bg.attributeH,
			AttributeLatch: p.bg.attributeLatch,
			NextTile:       p.bg.nextTile,
			NextAttribute:  p.bg.nextAttribute,
			NextPatternL:   p.bg.nextPatternL,
			NextPatternH:   p.bg.nextPatternH,
		},
		Sprite: ppuSpriteState{
			OAM:   hexBytes(append([]byte(nil), p.oam[:]...)),
			Lines: make([]lineSpriteState, 0, maxLineSprites),
			Zero:  p.sprites.zero,
		},
		Dot:          p.dot,
		Scanline:     p.scanline,
		OddFrame:     p.oddFrame,
		ReadBuffer:   p.readBuffer,
		IOLatch:      p.ioLatch,
		Rendered:     p.rendered,
		IgnoreWrites: p.ignoreWrites,
		SpriteEvaluation: spriteEvaluationState{
			SecondaryOAM: hexBytes(append([]byte(nil), e.secondary[:]...)),
			Buffer:       e.buffer,
			Address:      e.addr,
			Full:         e.full,
			Step:         e.step,
			NinthFound:   e.ninthFound,
			Wrapped:      e.wrapped,
			ZeroFound:    e.zeroFound,
			ResetDelay:   e.resetDelay,
		},
		SpriteFetch:          spriteFetchState{Y: p.sprites.fetchY, Tile: p.sprites.fetchTile, Attribute: p.sprites.fetchAttribute},
		AddressBus:           ppuAddressBusState{Address: p.addressBus, OctalLatch: p.octalLatch},
		DataAccess:           ppuDataAccessState{Read: p.data.read, Write: p.data.write, Value: p.data.value, VUpdateDelay: p.vUpdateDelay},
		MaskDelay:            ppuMaskDelayState{Mask: byte(p.maskPending), Dots: p.maskDelay},
		OAMCorruption:        oamCorruptionState{Pending: p.oamCorruption.pending, Row: p.oamCorruption.row},
		SpriteZeroHitPending: p.spriteZeroHitPending,
	}
	for _, d := range p.ioLatchDecay {
		s.IOLatchDecay = append(s.IOLatchDecay, int(d))
	}
	for _, l := range p.sprites.lines {
		s.Sprite.Lines = append(s.Sprite.Lines, lineSpriteState{Counter: l.counter, Attribute: l.attribute, PatternL: l.patternL, PatternH: l.patternH})
	}
	return s
}

func (s *ppuState) validate() error {
	r := s.InternalRegisters
	e := s.SpriteEvaluation
	errs := []error{
		checkStateRange("ppu.dot", int(s.Dot), ppuDotsPerLine-1),
		checkStateRange("ppu.scanline", int(s.Scanline), ppuPreRenderLine),
		checkStateRange("ppu.internal_registers.v", int(r.V), 0x7FFF),
		checkStateRange("ppu.internal_registers.t", int(r.T), 0x7FFF),
		checkStateRange("ppu.internal_registers.x", int(r.X), 7),
		checkStateRange("ppu.internal_registers.w", int(r.W), 1),
		checkStateRange("ppu.background.attribute_latch", int(s.Background.AttributeLatch), 3),
		checkStateRange("ppu.background.next_attribute", int(s.Background.NextAttribute), 3),
		checkStateSize("ppu.sprite.oam", s.Sprite.OAM, oamSprites*4),
		checkStateSize("ppu.sprite_evaluation.secondary_oam", e.SecondaryOAM, secondaryOAMSize),
		checkStateRange("ppu.sprite_evaluation.secondary_oam_address", int(e.Address), secondaryOAMSize-1),
		checkStateRange("ppu.sprite_evaluation.step", int(e.Step), 3),
		checkStateRange("ppu.sprite_evaluation.reset_delay", int(e.ResetDelay), 2),
		checkStateRange("ppu.address_bus.address", int(s.AddressBus.Address), 0x3FFF),
		checkStateRange("ppu.data_access.read", int(s.DataAccess.Read), 1<<(ppuDataAccessDots+1)-1),
		checkStateRange("ppu.data_access.write", int(s.DataAccess.Write), 1<<(ppuDataAccessDots+1)-1),
		checkStateRange("ppu.data_access.v_update_delay", int(s.DataAccess.VUpdateDelay), ppuVUpdateDots),
		checkStateRange("ppu.mask_delay.dots", int(s.MaskDelay.Dots), ppuMaskDelayDots),
		checkStateRange("ppu.oam_corruption.row", int(s.OAMCorruption.Row), oamCorruptionRows-1),
	}
	if len(s.IOLatchDecay) != len(ppu{}.ioLatchDecay) {
		errs = append(errs, fmt.Errorf("failed to validate NES state, io latch decay count mismatch; key: ppu.io_latch_decay, want: %v, got: %v", len(ppu{}.ioLatchDecay), len(s.IOLatchDecay)))
	} else {
		for i, d := range s.IOLatchDecay {
			errs = append(errs, checkStateRange(fmt.Sprintf("ppu.io_latch_decay[%v]", i), d, ioLatchDecayFrames))
		}
	}
	if len(s.Sprite.Lines) != maxLineSprites {
		errs = append(errs, fmt.Errorf("failed to validate NES state, line sprite count mismatch; key: ppu.sprite.line_sprites, want: %v, got: %v", maxLineSprites, len(s.Sprite.Lines)))
	}
	return errors.Join(errs...)
}

// setState は validate を通った状態を戻す。
func (p *ppu) setState(s ppuState) {
	p.deferredDots, p.deferLimit = 0, 0
	r := s.Registers
	p.ctrl = ppuCtrl(r.Ctrl)
	p.mask = ppuMask(r.Mask)
	p.status = ppuStatus{vblank: r.VBlank, spriteZeroHit: r.SpriteZeroHit, spriteOverflow: r.SpriteOverflow}
	p.oamAddr = r.OAMAddr
	p.scroll = ppuScroll{v: s.InternalRegisters.V, t: s.InternalRegisters.T, x: s.InternalRegisters.X, w: s.InternalRegisters.W}
	b := s.Background
	p.bg = ppuBackground{
		patternL: b.PatternL, patternH: b.PatternH,
		attributeL: b.AttributeL, attributeH: b.AttributeH, attributeLatch: b.AttributeLatch,
		nextTile: b.NextTile, nextAttribute: b.NextAttribute, nextPatternL: b.NextPatternL, nextPatternH: b.NextPatternH,
	}
	copy(p.oam[:], s.Sprite.OAM)
	f := s.SpriteFetch
	p.sprites = ppuSprites{zero: s.Sprite.Zero, fetchY: f.Y, fetchTile: f.Tile, fetchAttribute: f.Attribute}
	for i, l := range s.Sprite.Lines {
		p.sprites.lines[i] = lineSprite{counter: l.Counter, attribute: l.Attribute, patternL: l.PatternL, patternH: l.PatternH}
	}
	e := s.SpriteEvaluation
	p.eval = spriteEvaluation{
		buffer: e.Buffer, addr: e.Address, full: e.Full, step: e.Step,
		ninthFound: e.NinthFound, wrapped: e.Wrapped, zeroFound: e.ZeroFound, resetDelay: e.ResetDelay,
	}
	copy(p.eval.secondary[:], e.SecondaryOAM)
	p.dot = s.Dot
	p.scanline = s.Scanline
	p.oddFrame = s.OddFrame
	p.readBuffer = s.ReadBuffer
	p.ioLatch = s.IOLatch
	p.rendered = s.Rendered
	p.ignoreWrites = s.IgnoreWrites
	p.spriteZeroHitPending = s.SpriteZeroHitPending
	d := s.DataAccess
	p.data = ppuDataAccess{read: d.Read, write: d.Write, value: d.Value}
	p.vUpdateDelay = d.VUpdateDelay
	p.maskPending, p.maskDelay = ppuMask(s.MaskDelay.Mask), s.MaskDelay.Dots
	p.oamCorruption = oamCorruption{pending: s.OAMCorruption.Pending, row: s.OAMCorruption.Row}
	p.addressBus, p.octalLatch = s.AddressBus.Address, s.AddressBus.OctalLatch
	for i, d := range s.IOLatchDecay {
		p.ioLatchDecay[i] = uint8(d)
		if d == 0 {
			// 残りが 0 のビットはもう消えている（減衰は 0 のビットを数えないので、ここで消さないと残り続ける）
			p.ioLatch &^= 1 << i
		}
	}
}

// fullIOLatchDecay は I/O ラッチの全ビットを入れ直した直後の、消えるまでのフレーム数（電源投入時の値）。
func fullIOLatchDecay() [8]uint8 {
	var d [8]uint8
	for i := range d {
		d[i] = ioLatchDecayFrames
	}
	return d
}

// initialSpriteEvaluation は電源投入時のスプライト評価の状態（セカンダリ OAM が $FF で埋まり、評価を始める前）。
func initialSpriteEvaluation() spriteEvaluation {
	var e spriteEvaluation
	for i := range e.secondary {
		e.secondary[i] = 0xFF
	}
	return e
}
