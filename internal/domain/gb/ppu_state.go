package gb

import (
	"errors"
	"fmt"
)

// ppuState は画面の状態（docs/development/state-format.md の「GB」の ppu）。描いている途中の画面は入れない。
type ppuState struct {
	VRAM     hexBytes `json:"vram"`
	VRAMBank byte     `json:"vram_bank"` // GBC の VBK（白黒の GB では 0）
	OAM      hexBytes `json:"oam"`
	// BGPalette・OBJPalette は GBC の背景・スプライトのカラーパレット（白黒の GB では使わない）
	BGPalette  colorPaletteState `json:"bg_palette"`
	OBJPalette colorPaletteState `json:"obj_palette"`

	LCDC byte `json:"lcdc"`
	STAT byte `json:"stat"`
	SCY  byte `json:"scy"`
	SCX  byte `json:"scx"`
	LYC  byte `json:"lyc"`
	BGP  byte `json:"bgp"`
	OBP0 byte `json:"obp0"`
	OBP1 byte `json:"obp1"`
	WY   byte `json:"wy"`
	WX   byte `json:"wx"`

	Line     int  `json:"line"`
	Dot      int  `json:"dot"`
	LY       byte `json:"ly"`
	Mode     byte `json:"mode"`
	STATLine bool `json:"stat_line"`
	LYCEqual bool `json:"lyc_equal"`

	WindowY      bool `json:"window_y"`
	WindowLine   int  `json:"window_line"`
	WindowActive bool `json:"window_active"`

	X       int          `json:"x"`
	Discard int          `json:"discard"`
	Stall   int          `json:"stall"`
	BGFIFO  hexBytes     `json:"bg_fifo"`
	BGHead  int          `json:"bg_head"`
	BGLen   int          `json:"bg_len"`
	Fetcher fetcherState `json:"fetcher"`

	Objs          []lineObjState  `json:"objs"`
	ObjFIFO       []objPixelState `json:"obj_fifo"`
	ObjTile       int             `json:"obj_tile"`
	ObjTileWindow bool            `json:"obj_tile_window"`
	ObjTileUsed   bool            `json:"obj_tile_used"`
	DMAActive     bool            `json:"dma_active"`
	OAMBlocked    bool            `json:"oam_blocked"`
	FrozenAccess  byte            `json:"frozen_access"` // GBC で CPU が止まっているあいだ画面が VRAM・OAM を使えるか（0 = 使える、1 = OAM だけ使えない、2 = どれも使えない）

	HideFrame bool `json:"hide_frame"`
	FirstLine bool `json:"first_line"`
}

// colorPaletteState は GBC のカラーパレット。
type colorPaletteState struct {
	RAM   hexBytes `json:"ram"`   // パレットのメモリ（64 バイト）
	Index byte     `json:"index"` // 番地のレジスタ（BGPI か OBPI）
}

func (c *colorPalette) state() colorPaletteState {
	return colorPaletteState{RAM: hexBytes(c.ram[:]), Index: c.index}
}

func (c *colorPalette) setState(s colorPaletteState) {
	copy(c.ram[:], s.RAM)
	for i := 0; i < cramSize; i += colorBytes {
		c.setColor(i)
	}
	c.index = s.Index &^ cramIndexUnused
}

// fetcherState は背景とウィンドウのタイルの取得。
type fetcherState struct {
	Step   int  `json:"step"`
	Dots   int  `json:"dots"`
	TileX  int  `json:"tile_x"`
	Window bool `json:"window"`
	Tile   byte `json:"tile"`
	Attr   byte `json:"attr"` // 背景マップの属性（GBC だけ）
	Row    int  `json:"row"`
	Low    byte `json:"low"`
	High   byte `json:"high"`
}

// lineObjState はいまのラインのスプライト。
type lineObjState struct {
	X       byte `json:"x"`
	Y       byte `json:"y"`
	Tile    byte `json:"tile"`
	Attr    byte `json:"attr"`
	Fetched bool `json:"fetched"`
}

// objPixelState はスプライト用の FIFO の 1 画素。
type objPixelState struct {
	Color    byte `json:"color"`
	Palette  byte `json:"palette"`
	Priority bool `json:"priority"`
	Order    byte `json:"order"` // スプライトの OAM の中の順（いまのラインで選んだ中での順、0〜9）
}

// 状態の値の範囲。
const (
	// maxWindowLine はウィンドウのライン番号の最大（タイルマップの高さ 32 タイル × 8 − 1）。
	maxWindowLine = tileMapWidth*tileWidth - 1
	// maxTileX はフェッチャのタイルの位置の最大（タイルマップの幅で切り捨てるので、ラインの中で数え上げても 255 で足りる）。
	maxTileX = 255
	// maxColor は色番号の最大。
	maxColor = 3
)

func (p *ppu) state() ppuState {
	s := ppuState{
		VRAM: hexBytes(p.vram[:vramSize(p.model)]), VRAMBank: p.vbk, OAM: hexBytes(p.oam[:]),
		BGPalette: p.bgPalette.state(), OBJPalette: p.objPalette.state(),
		LCDC: p.lcdc, STAT: p.stat, SCY: p.scy, SCX: p.scx, LYC: p.lyc, BGP: p.bgp, OBP0: p.obp0, OBP1: p.obp1, WY: p.wy, WX: p.wx,
		Line: p.line, Dot: p.dot, LY: p.ly, Mode: p.mode, STATLine: p.statLine, LYCEqual: p.lycEqual,
		WindowY: p.windowY, WindowLine: p.windowLine, WindowActive: p.windowActive,
		X: p.x, Discard: p.discard, Stall: p.stall, BGFIFO: hexBytes(p.bg[:]), BGHead: p.bgHead, BGLen: p.bgLen,
		Fetcher: fetcherState{
			Step: p.fetch.step, Dots: p.fetch.dots, TileX: p.fetch.tileX, Window: p.fetch.window,
			Tile: p.fetch.tile, Attr: p.fetch.attr, Row: p.fetch.row, Low: p.fetch.lo, High: p.fetch.hi,
		},
		Objs:          make([]lineObjState, len(p.objs)),
		ObjFIFO:       make([]objPixelState, len(p.objFIFO)),
		ObjTile:       p.objTile,
		ObjTileWindow: p.objTileWindow,
		ObjTileUsed:   p.objTileUsed,
		DMAActive:     p.dmaActive,
		OAMBlocked:    p.oamBlocked,
		FrozenAccess:  p.frozenAccess,
		HideFrame:     p.hideFrame,
		FirstLine:     p.firstLine,
	}
	for i, o := range p.objs {
		s.Objs[i] = lineObjState{X: o.x, Y: o.y, Tile: o.tile, Attr: o.attr, Fetched: o.fetched}
	}
	for i, px := range p.objFIFO {
		s.ObjFIFO[i] = objPixelState{Color: px.color, Palette: px.palette, Priority: px.priority, Order: px.order}
	}
	return s
}

// vramBankMax は m の VBK の最大値。白黒の GB には VBK が無いので 0。
func vramBankMax(m model) int {
	if m == modelCGB {
		return vbkMask
	}
	return 0
}

// vramSize は m の VRAM の大きさ。
func vramSize(m model) int {
	if m == modelCGB {
		return vramSizeCGB
	}
	return vramSizeDMG
}

func (s *ppuState) validate(m model) error {
	errs := []error{
		checkStateSize("ppu.vram", len(s.VRAM), vramSize(m)),
		checkStateRange("ppu.vram_bank", int(s.VRAMBank), vramBankMax(m)),
		checkStateSize("ppu.oam", len(s.OAM), unusableStart-oamStart),
		checkStateSize("ppu.bg_palette.ram", len(s.BGPalette.RAM), cramSize),
		checkStateSize("ppu.obj_palette.ram", len(s.OBJPalette.RAM), cramSize),
		checkStateRange("ppu.line", s.Line, linesPerFrame-1),
		checkStateRange("ppu.dot", s.Dot, dotsPerLine-1),
		checkStateRange("ppu.mode", int(s.Mode), modeDraw),
		checkStateRange("ppu.window_line", s.WindowLine, maxWindowLine),
		checkStateRange("ppu.x", s.X, screenWidth),
		checkStateRange("ppu.discard", s.Discard, tileWidth-1),
		checkStateRange("ppu.stall", s.Stall, dotsPerLine),
		checkStateSize("ppu.bg_fifo", len(s.BGFIFO), bgFIFOSize),
		checkStateRange("ppu.bg_head", s.BGHead, bgFIFOSize-1),
		checkStateRange("ppu.bg_len", s.BGLen, bgFIFOSize),
		checkStateRange("ppu.fetcher.step", s.Fetcher.Step, fetchPush),
		checkStateRange("ppu.fetcher.dots", s.Fetcher.Dots, fetchStepDots-1),
		checkStateRange("ppu.fetcher.tile_x", s.Fetcher.TileX, maxTileX),
		checkStateRange("ppu.fetcher.row", s.Fetcher.Row, tileWidth-1),
		checkStateRange("ppu.objs", len(s.Objs), objsPerLine),
		checkStateSize("ppu.obj_fifo", len(s.ObjFIFO), tileWidth),
	}
	// 白黒の GB には背景マップの属性が無いので、属性から入るビットは 0
	var attrBits byte
	if m == modelCGB {
		attrBits = bgPixelPalette | bgPixelPriority
		errs = append(errs, checkStateRange("ppu.frozen_access", int(s.FrozenAccess), accessNone))
	} else {
		errs = append(errs,
			checkStateRange("ppu.fetcher.attr", int(s.Fetcher.Attr), 0),
			checkStateRange("ppu.frozen_access", int(s.FrozenAccess), 0))
	}
	for i, c := range s.BGFIFO {
		errs = append(errs, checkStateRange(fmt.Sprintf("ppu.bg_fifo[%v]", i), int(c&^attrBits), maxColor))
	}
	for i, px := range s.ObjFIFO {
		errs = append(errs,
			checkStateRange(fmt.Sprintf("ppu.obj_fifo[%v].color", i), int(px.Color), maxColor),
			checkStateRange(fmt.Sprintf("ppu.obj_fifo[%v].order", i), int(px.Order), objsPerLine-1))
		if m == modelCGB {
			// GBC ではカラーパレットの番号
			errs = append(errs, checkStateRange(fmt.Sprintf("ppu.obj_fifo[%v].palette", i), int(px.Palette), objAttrCGBPalette))
		}
	}
	return errors.Join(errs...)
}

func (p *ppu) setState(s ppuState) {
	copy(p.vram[:], s.VRAM)
	p.vbk = s.VRAMBank
	copy(p.oam[:], s.OAM)
	p.bgPalette.setState(s.BGPalette)
	p.objPalette.setState(s.OBJPalette)
	p.lcdc, p.stat, p.scy, p.scx, p.lyc, p.bgp, p.obp0, p.obp1, p.wy, p.wx = s.LCDC, s.STAT&statSelect, s.SCY, s.SCX, s.LYC, s.BGP, s.OBP0, s.OBP1, s.WY, s.WX
	p.line, p.dot, p.ly, p.mode, p.statLine, p.lycEqual = s.Line, s.Dot, s.LY, s.Mode, s.STATLine, s.LYCEqual
	p.windowY, p.windowLine, p.windowActive = s.WindowY, s.WindowLine, s.WindowActive
	p.x, p.discard, p.stall = s.X, s.Discard, s.Stall
	copy(p.bg[:], s.BGFIFO)
	p.bgHead, p.bgLen = s.BGHead, s.BGLen
	f := s.Fetcher
	p.fetch = fetcher{step: f.Step, dots: f.Dots, tileX: f.TileX, window: f.Window, tile: f.Tile, attr: f.Attr, row: f.Row, lo: f.Low, hi: f.High}
	p.objs = p.objs[:0]
	for _, o := range s.Objs {
		p.objs = append(p.objs, lineObj{x: o.X, y: o.Y, tile: o.Tile, attr: o.Attr, fetched: o.Fetched})
	}
	for i, px := range s.ObjFIFO {
		p.objFIFO[i] = objPixel{color: px.Color, palette: px.Palette, priority: px.Priority, order: px.Order}
	}
	p.objTile, p.objTileWindow, p.objTileUsed = s.ObjTile, s.ObjTileWindow, s.ObjTileUsed
	p.dmaActive, p.oamBlocked, p.frozenAccess = s.DMAActive, s.OAMBlocked, s.FrozenAccess
	p.hideFrame, p.firstLine = s.HideFrame, s.FirstLine
	p.frameReady = false
	// LCD を切っているあいだと、入れた最初のフレームは画面を描かないので、読み込む前の画面が残らないように消す
	if p.lcdc&lcdcEnable == 0 || p.hideFrame {
		p.clearFrame()
	}
}
