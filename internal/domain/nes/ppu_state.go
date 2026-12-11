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
	// IgnoreWrites は電源投入直後で、$2000・$2001・$2005・$2006 への書き込みを無視しているあいだ true（nes-go には無い）。
	IgnoreWrites bool `json:"ignore_writes,omitempty"`
	// IOLatchDecay は I/O ラッチの bit 0〜7 が 0 に消えるまでの残りフレーム数（nes-go には無い）。
	// 無ければ全ビットを入れ直した直後とする。そうして決まる値と同じなら書かない
	IOLatchDecay []int `json:"io_latch_decay,omitempty"`
	// SpriteEvaluation はスプライト評価の途中の状態（nes-go には無い）。
	// 無ければセカンダリ OAM が $FF で埋まり、評価を始める前とする。そうして決まる値と同じなら書かない
	SpriteEvaluation *spriteEvaluationState `json:"sprite_evaluation,omitempty"`
	// SpriteFetch はスプライトのパターンの取得の途中の値（nes-go には無い）。無ければすべて 0 とし、すべて 0 なら書かない
	SpriteFetch *spriteFetchState `json:"sprite_fetch,omitempty"`
	// AddressBus は PPU のアドレスバスとオクタルラッチ（nes-go には無い）。
	// 無ければ、BG とスプライトの取得が前のドットで出したアドレスとする（取得していないドットでは 0）。そうして決まる値と同じなら書かない
	AddressBus *ppuAddressBusState `json:"address_bus,omitempty"`
	// DataAccess は PPUDATA の読み書きと、$2006 から v へ写すまでの途中の状態（nes-go には無い）。無ければ途中のものは無い
	DataAccess *ppuDataAccessState `json:"data_access,omitempty"`
	// MaskDelay は PPUMASK に書いて、表示のビットがまだ効いていない値（nes-go には無い）。無ければ待っているものは無い
	MaskDelay *ppuMaskDelayState `json:"mask_delay,omitempty"`
	// OAMCorruption は待っている OAM の破損（nes-go には無い）。無ければ待っているものは無い
	OAMCorruption *oamCorruptionState `json:"oam_corruption,omitempty"`
	// SpriteZeroHitPending は前のドットでスプライト0ヒットが起き、次のドットでフラグが立つところなら true（nes-go には無い）
	SpriteZeroHitPending bool `json:"sprite_zero_hit_pending,omitempty"`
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
	ResetDelay byte `json:"reset_delay,omitempty"`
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

// oamCorruptionState は待っている OAM の破損で上書きする行（描画を止めたときのセカンダリ OAM のアドレス）。
type oamCorruptionState struct {
	Row byte `json:"row"`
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

// ppuRegistersState は $2000〜$2003 のレジスタ。nes-go の oamdma（最後に $4014 へ書いた値）は使わないので持たない。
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
	PatternL      uint16 `json:"pattern_shift_low"`
	PatternH      uint16 `json:"pattern_shift_high"`
	AttributeL    uint16 `json:"attribute_shift_low"`
	AttributeH    uint16 `json:"attribute_shift_high"`
	NextTile      byte   `json:"next_tile_index"`
	NextAttribute byte   `json:"next_attribute"`
	NextPatternL  byte   `json:"next_pattern_low"`
	NextPatternH  byte   `json:"next_pattern_high"`
}

// ppuSpriteState は OAM と、次のラインに描くスプライト（OAM の番号の小さい順）。
type ppuSpriteState struct {
	OAM   hexBytes          `json:"oam"`
	Lines []lineSpriteState `json:"line_sprites"`
}

// lineSpriteState は次のラインに描くスプライト 1 個。
type lineSpriteState struct {
	X         byte `json:"x"`
	Attribute byte `json:"attribute"`
	PatternL  byte `json:"pattern_low"`
	PatternH  byte `json:"pattern_high"`
	IsZero    bool `json:"sprite_zero"`
}

// attributeShiftsSinceLoad は、属性のラッチを最後に入れてから、取得のドット（dot 1〜256・321〜336）で
// BG のシフトレジスタをシフトした回数（0〜7。状態のファイルの attribute_shift の下位 8 ビットを nes-go と同じ形にするのに使う）。
// dot 257 の 1 回は数えない（数えると dot 327 のあとで 8 回になり、bit 7 のラッチが押し出される）。
func (p *ppu) attributeShiftsSinceLoad() uint16 {
	if !p.renderingLine() || p.dot == 0 {
		return 0
	}
	last := p.dot - 1 // 最後に進めたドット
	if last <= screenWidth || (last >= ppuDotPrefetchFirst && last <= ppuDotPrefetchLast) {
		return last % 8
	}
	return 0
}

func (p *ppu) state() ppuState {
	attributeL, attributeH := p.bg.attributeState(p.attributeShiftsSinceLoad())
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
			PatternL:      p.bg.patternL,
			PatternH:      p.bg.patternH,
			AttributeL:    attributeL,
			AttributeH:    attributeH,
			NextTile:      p.bg.nextTile,
			NextAttribute: p.bg.nextAttribute,
			NextPatternL:  p.bg.nextPatternL,
			NextPatternH:  p.bg.nextPatternH,
		},
		Sprite: ppuSpriteState{
			OAM:   hexBytes(append([]byte(nil), p.oam[:]...)),
			Lines: make([]lineSpriteState, 0, maxLineSprites),
		},
		Dot:          p.dot,
		Scanline:     p.scanline,
		OddFrame:     p.oddFrame,
		ReadBuffer:   p.readBuffer,
		IOLatch:      p.ioLatch,
		Rendered:     p.rendered,
		IgnoreWrites: p.ignoreWrites,

		SpriteZeroHitPending: p.spriteZeroHitPending,
	}
	if p.ioLatchDecay != fullIOLatchDecay() {
		for _, d := range p.ioLatchDecay {
			s.IOLatchDecay = append(s.IOLatchDecay, int(d))
		}
	}
	if p.eval != initialSpriteEvaluation() {
		e := p.eval
		s.SpriteEvaluation = &spriteEvaluationState{
			SecondaryOAM: hexBytes(append([]byte(nil), e.secondary[:]...)),
			Buffer:       e.buffer,
			Address:      e.addr,
			Full:         e.full,
			Step:         e.step,
			NinthFound:   e.ninthFound,
			Wrapped:      e.wrapped,
			ZeroFound:    e.zeroFound,
			ResetDelay:   e.resetDelay,
		}
	}
	if addr, octal := p.restoredAddressBus(); addr != p.addressBus || octal != p.octalLatch {
		s.AddressBus = &ppuAddressBusState{Address: p.addressBus, OctalLatch: p.octalLatch}
	}
	if d := (ppuDataAccessState{Read: p.data.read, Write: p.data.write, Value: p.data.value, VUpdateDelay: p.vUpdateDelay}); d != (ppuDataAccessState{}) {
		s.DataAccess = &d
	}
	if p.maskDelay > 0 {
		s.MaskDelay = &ppuMaskDelayState{Mask: byte(p.maskPending), Dots: p.maskDelay}
	}
	if p.oamCorruption.pending {
		s.OAMCorruption = &oamCorruptionState{Row: p.oamCorruption.row}
	}
	if f := (spriteFetchState{Y: p.sprites.fetchY, Tile: p.sprites.fetchTile, Attribute: p.sprites.fetchAttribute}); f != (spriteFetchState{}) {
		s.SpriteFetch = &f
	}
	// 後ろの空きの枠（すべて 0）は書かない。nes-go のファイルと同じく、描くスプライトの数だけ並ぶ
	n := len(p.sprites.lines)
	for n > 0 && p.sprites.lines[n-1] == (lineSprite{}) && (n > 1 || !p.sprites.zero) {
		n--
	}
	for i, l := range p.sprites.lines[:n] {
		s.Sprite.Lines = append(s.Sprite.Lines, lineSpriteState{X: l.counter, Attribute: l.attribute, PatternL: l.patternL, PatternH: l.patternH, IsZero: i == 0 && p.sprites.zero})
	}
	return s
}

func (s *ppuState) validate() error {
	r := s.InternalRegisters
	errs := []error{
		checkStateRange("ppu.dot", int(s.Dot), ppuDotsPerLine-1),
		checkStateRange("ppu.scanline", int(s.Scanline), ppuPreRenderLine),
		checkStateRange("ppu.internal_registers.v", int(r.V), 0x7FFF),
		checkStateRange("ppu.internal_registers.t", int(r.T), 0x7FFF),
		checkStateRange("ppu.internal_registers.x", int(r.X), 7),
		checkStateRange("ppu.internal_registers.w", int(r.W), 1),
		checkStateRange("ppu.background.next_attribute", int(s.Background.NextAttribute), 3),
		checkStateSize("ppu.sprite.oam", s.Sprite.OAM, oamSprites*4),
	}
	if len(s.IOLatchDecay) != 0 {
		if len(s.IOLatchDecay) != len(ppu{}.ioLatchDecay) {
			errs = append(errs, fmt.Errorf("failed to validate NES state, io latch decay count mismatch; key: ppu.io_latch_decay, want: %v, got: %v", len(ppu{}.ioLatchDecay), len(s.IOLatchDecay)))
		} else {
			for i, d := range s.IOLatchDecay {
				errs = append(errs, checkStateRange(fmt.Sprintf("ppu.io_latch_decay[%v]", i), d, ioLatchDecayFrames))
			}
		}
	}
	if e := s.SpriteEvaluation; e != nil {
		errs = append(errs,
			checkStateSize("ppu.sprite_evaluation.secondary_oam", e.SecondaryOAM, secondaryOAMSize),
			checkStateRange("ppu.sprite_evaluation.secondary_oam_address", int(e.Address), secondaryOAMSize-1),
			checkStateRange("ppu.sprite_evaluation.step", int(e.Step), 3),
			checkStateRange("ppu.sprite_evaluation.reset_delay", int(e.ResetDelay), 2),
		)
	}
	if a := s.AddressBus; a != nil {
		errs = append(errs, checkStateRange("ppu.address_bus.address", int(a.Address), 0x3FFF))
	}
	if d := s.DataAccess; d != nil {
		errs = append(errs,
			checkStateRange("ppu.data_access.read", int(d.Read), 1<<(ppuDataAccessDots+1)-1),
			checkStateRange("ppu.data_access.write", int(d.Write), 1<<(ppuDataAccessDots+1)-1),
			checkStateRange("ppu.data_access.v_update_delay", int(d.VUpdateDelay), ppuVUpdateDots),
		)
	}
	if m := s.MaskDelay; m != nil {
		errs = append(errs, checkStateRange("ppu.mask_delay.dots", int(m.Dots), ppuMaskDelayDots))
	}
	if c := s.OAMCorruption; c != nil {
		errs = append(errs, checkStateRange("ppu.oam_corruption.row", int(c.Row), oamCorruptionRows-1))
	}
	if len(s.Sprite.Lines) > maxLineSprites {
		errs = append(errs, fmt.Errorf("failed to validate NES state, too many line sprites; key: ppu.sprite.line_sprites, max: %v, got: %v", maxLineSprites, len(s.Sprite.Lines)))
	}
	return errors.Join(errs...)
}

// setState は validate を通った状態を戻す。
func (p *ppu) setState(s ppuState) {
	r := s.Registers
	p.ctrl = ppuCtrl(r.Ctrl)
	p.mask = ppuMask(r.Mask)
	p.status = ppuStatus{vblank: r.VBlank, spriteZeroHit: r.SpriteZeroHit, spriteOverflow: r.SpriteOverflow}
	p.oamAddr = r.OAMAddr
	p.scroll = ppuScroll{v: s.InternalRegisters.V, t: s.InternalRegisters.T, x: s.InternalRegisters.X, w: s.InternalRegisters.W}
	b := s.Background
	p.bg = ppuBackground{
		patternL: b.PatternL, patternH: b.PatternH,
		nextTile: b.NextTile, nextAttribute: b.NextAttribute, nextPatternL: b.NextPatternL, nextPatternH: b.NextPatternH,
	}
	p.bg.setAttributeState(b.AttributeL, b.AttributeH)
	copy(p.oam[:], s.Sprite.OAM)
	// nes-go の line_sprites は次のラインに描くスプライト（最大 8 個）。x を X のカウンタとして入れ、残りの枠は空き（透明）にする
	p.sprites = ppuSprites{zero: len(s.Sprite.Lines) > 0 && s.Sprite.Lines[0].IsZero}
	for i, l := range s.Sprite.Lines {
		p.sprites.lines[i] = lineSprite{counter: l.X, attribute: l.Attribute, patternL: l.PatternL, patternH: l.PatternH}
	}
	if f := s.SpriteFetch; f != nil {
		p.sprites.fetchY, p.sprites.fetchTile, p.sprites.fetchAttribute = f.Y, f.Tile, f.Attribute
	}
	p.eval = initialSpriteEvaluation()
	if e := s.SpriteEvaluation; e != nil {
		copy(p.eval.secondary[:], e.SecondaryOAM)
		p.eval.buffer = e.Buffer
		p.eval.addr = e.Address
		p.eval.full = e.Full
		p.eval.step = e.Step
		p.eval.ninthFound = e.NinthFound
		p.eval.wrapped = e.Wrapped
		p.eval.zeroFound = e.ZeroFound
		p.eval.resetDelay = e.ResetDelay
	}
	p.dot = s.Dot
	p.scanline = s.Scanline
	p.oddFrame = s.OddFrame
	p.readBuffer = s.ReadBuffer
	p.ioLatch = s.IOLatch
	p.rendered = s.Rendered
	p.ignoreWrites = s.IgnoreWrites
	p.spriteZeroHitPending = s.SpriteZeroHitPending
	p.data, p.vUpdateDelay = ppuDataAccess{}, 0
	if d := s.DataAccess; d != nil {
		p.data = ppuDataAccess{read: d.Read, write: d.Write, value: d.Value}
		p.vUpdateDelay = d.VUpdateDelay
	}
	p.maskPending, p.maskDelay = 0, 0
	if m := s.MaskDelay; m != nil {
		p.maskPending, p.maskDelay = ppuMask(m.Mask), m.Dots
	}
	p.oamCorruption = oamCorruption{}
	if c := s.OAMCorruption; c != nil {
		p.oamCorruption = oamCorruption{pending: true, row: c.Row}
	}
	if a := s.AddressBus; a != nil {
		p.addressBus, p.octalLatch = a.Address, a.OctalLatch
	} else {
		p.restoreAddressBus()
	}
	p.ioLatchDecay = fullIOLatchDecay()
	for i, d := range s.IOLatchDecay {
		p.ioLatchDecay[i] = uint8(d)
		if d == 0 {
			// 残りが 0 のビットはもう消えている
			p.ioLatch &^= 1 << i
		}
	}
}

// fullIOLatchDecay は I/O ラッチの全ビットを入れ直した直後の、消えるまでのフレーム数。
func fullIOLatchDecay() [8]uint8 {
	var d [8]uint8
	for i := range d {
		d[i] = ioLatchDecayFrames
	}
	return d
}

// initialSpriteEvaluation は、状態のファイルにスプライト評価の状態が無いときの値（セカンダリ OAM が $FF で埋まり、評価を始める前）。
func initialSpriteEvaluation() spriteEvaluation {
	var e spriteEvaluation
	for i := range e.secondary {
		e.secondary[i] = 0xFF
	}
	return e
}
