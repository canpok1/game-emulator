package gba

import "errors"

// ppuState は画面の状態。ラインを描くあいだだけ使うものは入れない。
type ppuState struct {
	Palette hexBytes `json:"palette"`
	VRAM    hexBytes `json:"vram"`
	OAM     hexBytes `json:"oam"`

	DISPCNT   uint16 `json:"dispcnt"`
	DISPSTAT  uint16 `json:"dispstat"`
	GreenSwap uint16 `json:"green_swap"`
	Mosaic    uint16 `json:"mosaic"`
	Line      int    `json:"line"`
	NextAt    int64  `json:"next_at"`

	Backgrounds [bgCount]backgroundState `json:"backgrounds"`
	Affine      [2]affineState           `json:"affine"`
	Windows     windowsState             `json:"windows"`
	Blend       blendState               `json:"blend"`

	// Frame は描いている画面（RGBA）。STOP で止まっているときだけ入れる。止まっているあいだは描き直さずに同じ画面を出し続け、
	// 起きたあとはラインの途中から続きを描くため。ふだんは、次のフレームで全体を描き直すので要らない
	Frame hexBytes `json:"frame,omitempty"`
}

// backgroundState は背景 1 枚。
type backgroundState struct {
	Control uint16 `json:"control"`
	X       uint16 `json:"x"`
	Y       uint16 `json:"y"`
}

// affineState は、背景 1 枚（BG2・BG3）の回転・拡大縮小。
type affineState struct {
	PA   uint16 `json:"pa"`
	PB   uint16 `json:"pb"`
	PC   uint16 `json:"pc"`
	PD   uint16 `json:"pd"`
	RefX uint32 `json:"ref_x"`
	RefY uint32 `json:"ref_y"`
	X    int32  `json:"x"`
	Y    int32  `json:"y"`
}

// windowsState はウィンドウ。
type windowsState struct {
	Horizontal [2]uint16 `json:"horizontal"`
	Vertical   [2]uint16 `json:"vertical"`
	Inside     uint16    `json:"inside"`
	Outside    uint16    `json:"outside"`
}

// blendState は特殊効果。
type blendState struct {
	Control    uint16 `json:"control"`
	Alpha      uint16 `json:"alpha"`
	Brightness uint16 `json:"brightness"`
}

func (b *bus) ppuState() ppuState {
	p := &b.ppu
	s := ppuState{
		Palette: b.palette[:], VRAM: b.vram[:], OAM: b.oam[:],
		DISPCNT: p.dispcnt, DISPSTAT: p.dispstat, GreenSwap: p.greenSwap, Mosaic: p.mosaic, Line: p.line, NextAt: p.nextAt,
		Windows: windowsState{Horizontal: p.windows.horizontal, Vertical: p.windows.vertical, Inside: p.windows.inside, Outside: p.windows.outside},
		Blend:   blendState{Control: p.blend.control, Alpha: p.blend.alpha, Brightness: p.blend.brightness},
	}
	if b.stopped {
		s.Frame = p.frame.Pix
	}
	for i, bg := range p.bg {
		s.Backgrounds[i] = backgroundState{Control: bg.control, X: bg.x, Y: bg.y}
	}
	for i, a := range p.affine {
		s.Affine[i] = affineState{PA: a.pa, PB: a.pb, PC: a.pc, PD: a.pd, RefX: a.refX, RefY: a.refY, X: a.x, Y: a.y}
	}
	return s
}

// validate は、時刻 now の状態として使えるかを確かめる。
func (s *ppuState) validate(now int64) error {
	errs := []error{
		checkStateSize("ppu.palette", len(s.Palette), paletteSize),
		checkStateSize("ppu.vram", len(s.VRAM), vramSize),
		checkStateSize("ppu.oam", len(s.OAM), oamSize),
		checkStateRange("ppu.line", int64(s.Line), 0, linesPerFrame-1),
		checkStateRange("ppu.next_at", s.NextAt, now+1, now+cyclesPerLine), // どのラインでも、次に何かが起きるまで 1 ラインより長くはない
	}
	if len(s.Frame) != 0 {
		errs = append(errs, checkStateSize("ppu.frame", len(s.Frame), 4*screenWidth*screenHeight))
	}
	return errors.Join(errs...)
}

// setPPUState は状態を戻す。止まっているか（stopped）を戻したあとに呼ぶ。
func (b *bus) setPPUState(s ppuState) {
	copy(b.palette[:], s.Palette)
	copy(b.vram[:], s.VRAM)
	copy(b.oam[:], s.OAM)
	p := &b.ppu
	p.dispcnt, p.dispstat, p.greenSwap, p.mosaic, p.line, p.nextAt = s.DISPCNT, s.DISPSTAT, s.GreenSwap, s.Mosaic, s.Line, s.NextAt
	if b.stopped {
		clear(p.frame.Pix) // 画面が無い状態なら、読み込む前の画面を残さない
		copy(p.frame.Pix, s.Frame)
	}
	for i, bg := range s.Backgrounds {
		p.bg[i] = background{control: bg.Control, x: bg.X, y: bg.Y}
	}
	for i, a := range s.Affine {
		p.affine[i] = affineBG{pa: a.PA, pb: a.PB, pc: a.PC, pd: a.PD, refX: a.RefX, refY: a.RefY, x: a.X, y: a.Y}
	}
	w := s.Windows
	p.windows = windows{horizontal: w.Horizontal, vertical: w.Vertical, inside: w.Inside, outside: w.Outside}
	p.blend = blend{control: s.Blend.Control, alpha: s.Blend.Alpha, brightness: s.Blend.Brightness}
}
