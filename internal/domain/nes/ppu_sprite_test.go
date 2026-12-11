package nes

import (
	"fmt"
	"reflect"
	"testing"
)

// spriteOAM は OAM の 1 スプライト（Y・タイル・属性・X）。
type spriteOAM [4]byte

func newOAM(sprites ...spriteOAM) *[256]byte {
	var oam [256]byte
	// 使わないスプライトは画面の外（Y = $FF）に置く
	for i := range oam {
		oam[i] = 0xFF
	}
	for n, s := range sprites {
		copy(oam[n*4:], s[:])
	}
	return &oam
}

// evaluateLine は描画を有効にした PPU で、可視ライン scanline の dot 1〜257 を進める（dot 65 の OAMADDR は oamAddr）。
// dot 1〜256 でスプライト評価をし、dot 257 で次のラインのスプライトのパターンを読む。
// PPU のアドレス空間の $0000〜$1FFF は、アドレスの下位バイトを値に持つ（パターンのアドレスを値で確かめられる）。
func evaluateLine(t *testing.T, oam *[256]byte, oamAddr byte, scanline uint16, height int, table byte) *ppu {
	t.Helper()

	p, b := newTestPPU(t)
	for addr := range 0x2000 {
		b.vram[addr] = byte(addr)
	}
	p.oam = *oam
	p.mask = 0x18
	p.ctrl = ppuCtrl(table << 3)
	if height == 16 {
		p.ctrl |= 0x20
	}
	p.scanline, p.dot = scanline, 1
	p.run(ppuDotSpriteEvaluationFirst - 1)
	p.oamAddr = oamAddr
	p.run(ppuDotSpriteEvaluationLast - ppuDotSpriteEvaluationFirst + 2)
	return p
}

func TestPPUSpritesEvaluate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		oam          *[256]byte
		scanline     uint16
		height       int
		table        byte
		want         []lineSprite
		wantOverflow bool
	}{
		{
			name:     "when sprite covers next line, fetch its row from pattern table S",
			oam:      newOAM(spriteOAM{10, 0x12, 0x03, 40}),
			scanline: 13, height: 8, table: 1,
			// 行 3: 下位 $1123・上位 $112B
			want: []lineSprite{{x: 40, attribute: 0x03, patternL: 0x23, patternH: 0x2B, isZero: true}},
		},
		{
			name:     "when next line is above sprite, skip it",
			oam:      newOAM(spriteOAM{10, 0x12, 0, 40}),
			scanline: 9, height: 8,
			want: []lineSprite{},
		},
		{
			name:     "when next line is below 8x8 sprite, skip it",
			oam:      newOAM(spriteOAM{10, 0x12, 0, 40}),
			scanline: 18, height: 8,
			want: []lineSprite{},
		},
		{
			name:     "when sprite is flipped vertically, fetch row from bottom",
			oam:      newOAM(spriteOAM{10, 0x12, 0x80, 40}),
			scanline: 11, height: 8,
			// 行 1 → 6
			want: []lineSprite{{x: 40, attribute: 0x80, patternL: 0x26, patternH: 0x2E, isZero: true}},
		},
		{
			name:     "when sprite is flipped horizontally, reverse pattern bits",
			oam:      newOAM(spriteOAM{10, 0x12, 0x40, 40}),
			scanline: 10, height: 8,
			// $20 → $04、$28 → $14
			want: []lineSprite{{x: 40, attribute: 0x40, patternL: 0x04, patternH: 0x14, isZero: true}},
		},
		{
			name:     "when 8x16 sprite covers next line with upper half, use bit 0 of tile as pattern table",
			oam:      newOAM(spriteOAM{10, 0x13, 0, 40}),
			scanline: 15, height: 16, table: 0,
			// テーブル 1・タイル $12・行 5: $1125
			want: []lineSprite{{x: 40, patternL: 0x25, patternH: 0x2D, isZero: true}},
		},
		{
			name:     "when 8x16 sprite covers next line with lower half, use next tile",
			oam:      newOAM(spriteOAM{10, 0x12, 0, 40}),
			scanline: 22, height: 16, table: 1,
			// テーブル 0・タイル $13・行 4: $0134
			want: []lineSprite{{x: 40, patternL: 0x34, patternH: 0x3C, isZero: true}},
		},
		{
			name:     "when 8x16 sprite is flipped vertically, swap halves",
			oam:      newOAM(spriteOAM{10, 0x12, 0x80, 40}),
			scanline: 10, height: 16,
			// 行 0 → 15: タイル $13・行 7
			want: []lineSprite{{x: 40, attribute: 0x80, patternL: 0x37, patternH: 0x3F, isZero: true}},
		},
		{
			name:     "when next line is last row of 8x16 sprite, fetch it",
			oam:      newOAM(spriteOAM{10, 0x12, 0, 40}),
			scanline: 25, height: 16,
			// テーブル 0・タイル $13・行 7
			want: []lineSprite{{x: 40, patternL: 0x37, patternH: 0x3F, isZero: true}},
		},
		{
			name:     "when next line is below 8x16 sprite, skip it",
			oam:      newOAM(spriteOAM{10, 0x12, 0, 40}),
			scanline: 26, height: 16,
			want: []lineSprite{},
		},
		{
			name:     "when 8x16 sprite has even tile, ignore pattern table S",
			oam:      newOAM(spriteOAM{10, 0x12, 0, 40}),
			scanline: 10, height: 16, table: 1,
			// テーブル 0・タイル $12・行 0
			want: []lineSprite{{x: 40, patternL: 0x20, patternH: 0x28, isZero: true}},
		},
		{
			name:     "when sprite is flipped both ways, fetch row from bottom and reverse bits",
			oam:      newOAM(spriteOAM{10, 0x12, 0xC0, 40}),
			scanline: 10, height: 8,
			// 行 0 → 7: $27 → $E4、$2F → $F4
			want: []lineSprite{{x: 40, attribute: 0xC0, patternL: 0xE4, patternH: 0xF4, isZero: true}},
		},
		{
			name:     "when 8x16 sprite is flipped horizontally, reverse bits",
			oam:      newOAM(spriteOAM{10, 0x13, 0x40, 40}),
			scanline: 18, height: 16,
			// テーブル 1・タイル $13・行 0: $1130 → $0C、$1138 → $1C
			want: []lineSprite{{x: 40, attribute: 0x40, patternL: 0x0C, patternH: 0x1C, isZero: true}},
		},
		{
			name: "when exactly 8 sprites cover next line, do not set overflow",
			oam: newOAM(
				spriteOAM{5, 1, 0, 1}, spriteOAM{5, 1, 0, 2}, spriteOAM{5, 1, 0, 3}, spriteOAM{5, 1, 0, 4},
				spriteOAM{5, 1, 0, 5}, spriteOAM{5, 1, 0, 6}, spriteOAM{5, 1, 0, 7}, spriteOAM{5, 1, 0, 8},
			),
			scanline: 5, height: 8,
			want: []lineSprite{
				{x: 1, patternL: 0x10, patternH: 0x18, isZero: true}, {x: 2, patternL: 0x10, patternH: 0x18},
				{x: 3, patternL: 0x10, patternH: 0x18}, {x: 4, patternL: 0x10, patternH: 0x18},
				{x: 5, patternL: 0x10, patternH: 0x18}, {x: 6, patternL: 0x10, patternH: 0x18},
				{x: 7, patternL: 0x10, patternH: 0x18}, {x: 8, patternL: 0x10, patternH: 0x18},
			},
		},
		{
			name: "when 9 sprites cover next line, keep first 8 in OAM order and set overflow",
			oam: newOAM(
				spriteOAM{0xF0, 0, 0, 0}, // 0 番は掛からない
				spriteOAM{5, 1, 0, 1}, spriteOAM{5, 1, 0, 2}, spriteOAM{5, 1, 0, 3}, spriteOAM{5, 1, 0, 4},
				spriteOAM{5, 1, 0, 5}, spriteOAM{5, 1, 0, 6}, spriteOAM{5, 1, 0, 7}, spriteOAM{5, 1, 0, 8},
				spriteOAM{5, 1, 0, 9},
			),
			scanline: 5, height: 8,
			want: []lineSprite{
				{x: 1, patternL: 0x10, patternH: 0x18}, {x: 2, patternL: 0x10, patternH: 0x18},
				{x: 3, patternL: 0x10, patternH: 0x18}, {x: 4, patternL: 0x10, patternH: 0x18},
				{x: 5, patternL: 0x10, patternH: 0x18}, {x: 6, patternL: 0x10, patternH: 0x18},
				{x: 7, patternL: 0x10, patternH: 0x18}, {x: 8, patternL: 0x10, patternH: 0x18},
			},
			wantOverflow: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := evaluateLine(t, tt.oam, 0, tt.scanline, tt.height, tt.table)
			checkEqual(t, "overflow", tt.wantOverflow, p.status.spriteOverflow)
			if got := p.sprites.lines[:p.sprites.count]; !reflect.DeepEqual(tt.want, got) {
				t.Errorf("wrong sprites\nwant:%#v\ngot :%#v", tt.want, got)
			}
		})
	}
}

func TestPPUSpritesPixel(t *testing.T) {
	t.Parallel()

	type spritePixel struct {
		palette, value byte
		behind, isZero bool
	}

	// 0 番: X 10、左 4 ドットが値 1、パレット 1。1 番: X 12、全ドットが値 2、パレット 2、BG の後ろ
	sprites := ppuSprites{count: 2}
	sprites.lines[0] = lineSprite{x: 10, attribute: 0x01, patternL: 0xF0, isZero: true}
	sprites.lines[1] = lineSprite{x: 12, attribute: 0x22, patternH: 0xFF}

	tests := []struct {
		name string
		x    int
		want spritePixel
	}{
		{name: "when no sprite covers x, return transparent", x: 9, want: spritePixel{}},
		{name: "when only sprite 0 covers x, return sprite 0", x: 10, want: spritePixel{palette: 1, value: 1, isZero: true}},
		{name: "when both cover x and sprite 0 is opaque, return sprite 0", x: 13, want: spritePixel{palette: 1, value: 1, isZero: true}},
		{name: "when both cover x and sprite 0 is transparent, return sprite 1", x: 14, want: spritePixel{palette: 2, value: 2, behind: true}},
		{name: "when x is right edge of sprite 1, return sprite 1", x: 19, want: spritePixel{palette: 2, value: 2, behind: true}},
		{name: "when x is right of all sprites, return transparent", x: 20, want: spritePixel{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got spritePixel
			got.palette, got.value, got.behind, got.isZero = sprites.pixel(tt.x)
			checkEqual(t, "pixel", tt.want, got)
		})
	}
}

// setupSpriteScene は BG を setupBackground で用意し、スプライト用のタイル 2（全ドットが値 3）と
// スプライトパレットを書く。
func setupSpriteScene(b *fakePPUBus) {
	setupBackground(b)
	for row := range 8 {
		b.vram[0x0020+row] = 0xFF
		b.vram[0x0028+row] = 0xFF
	}
	b.vram[0x3F13] = 0x05 // スプライトパレット 0・値 3
	b.vram[0x3F17] = 0x1A // スプライトパレット 1・値 3
}

func TestPPURenderSprites(t *testing.T) {
	t.Parallel()

	type point struct {
		x, y int
		want byte // パレットに書いた値
	}

	tests := []struct {
		name         string
		mask         byte
		ctrl         byte
		sprites      []spriteOAM
		blankBG      bool // BG を透明（タイル 0）にする
		points       []point
		wantZeroHit  bool
		wantOverflow bool
	}{
		{
			name:    "when sprite is in front, draw it over BG from line Y + 1",
			mask:    0x1E,
			sprites: []spriteOAM{{20, 2, 0x01, 30}},
			points:  []point{{30, 20, 0x2A}, {30, 21, 0x1A}, {37, 28, 0x1A}, {38, 21, 0x2A}, {30, 29, 0x2A}},
			// 0 番が不透明な BG と重なる
			wantZeroHit: true,
		},
		{
			name:        "when sprite is behind BG, draw BG over it",
			mask:        0x1E,
			sprites:     []spriteOAM{{20, 2, 0x20, 30}},
			points:      []point{{30, 21, 0x2A}},
			wantZeroHit: true,
		},
		{
			name:        "when lower sprite is behind BG, hide higher sprite in front too",
			mask:        0x1E,
			sprites:     []spriteOAM{{20, 2, 0x20, 30}, {20, 2, 0x01, 30}},
			points:      []point{{30, 21, 0x2A}},
			wantZeroHit: true,
		},
		{
			name:    "when sprite is behind transparent BG, draw sprite",
			mask:    0x1E,
			sprites: []spriteOAM{{20, 2, 0x20, 30}},
			blankBG: true,
			points:  []point{{30, 21, 0x05}},
		},
		{
			name:        "when left edge of sprites is hidden, draw BG in left 8 dots",
			mask:        0x1A,
			sprites:     []spriteOAM{{20, 2, 0x00, 4}},
			points:      []point{{4, 21, 0x2A}, {7, 21, 0x2A}, {8, 21, 0x05}, {11, 21, 0x05}},
			wantZeroHit: true,
		},
		{
			name:        "when left edge of sprites is shown, draw sprite in left 8 dots",
			mask:        0x1E,
			sprites:     []spriteOAM{{20, 2, 0x00, 4}},
			points:      []point{{4, 21, 0x05}, {7, 21, 0x05}},
			wantZeroHit: true,
		},
		{
			name:    "when sprite pattern table S is 1, fetch 8x8 sprite from $1000",
			mask:    0x1E,
			ctrl:    0x08,
			sprites: []spriteOAM{{0xF0, 2, 0, 0}, {20, 2, 0x00, 30}},
			// $1000 の側には何も書いていないので透明
			points: []point{{30, 21, 0x2A}},
		},
		{
			name:    "when sprites are 8x16, draw 16 lines with tile and next tile",
			mask:    0x1E,
			ctrl:    0x20,
			sprites: []spriteOAM{{0xF0, 2, 0, 0}, {20, 2, 0x00, 30}},
			// タイル 2 は全ドットが値 3、タイル 3 は空なので下半分は透明
			points: []point{{30, 21, 0x05}, {30, 28, 0x05}, {30, 29, 0x2A}, {30, 36, 0x2A}},
		},
		{
			name:    "when BG is disabled, do not set sprite 0 hit",
			mask:    0x14,
			sprites: []spriteOAM{{20, 2, 0x00, 30}},
			points:  []point{{30, 21, 0x05}, {38, 21, 0x0F}},
		},
		{
			name:    "when sprite 0 is transparent over BG, do not set sprite 0 hit",
			mask:    0x1E,
			sprites: []spriteOAM{{20, 0, 0x00, 30}},
			points:  []point{{30, 21, 0x2A}},
		},
		{
			name:    "when sprites are disabled, draw only BG",
			mask:    0x0A,
			sprites: []spriteOAM{{20, 2, 0x00, 30}},
			points:  []point{{30, 21, 0x2A}},
		},
		{
			name:    "when sprite 0 overlaps BG only at x 255, do not set sprite 0 hit",
			mask:    0x1E,
			sprites: []spriteOAM{{20, 2, 0x00, 255}},
			points:  []point{{255, 21, 0x05}},
		},
		{
			name:    "when sprite other than 0 overlaps BG, do not set sprite 0 hit",
			mask:    0x1E,
			sprites: []spriteOAM{{0xF0, 2, 0x00, 0}, {20, 2, 0x00, 30}},
			points:  []point{{30, 21, 0x05}},
		},
		{
			name: "when 9 sprites are on the same line, draw first 8 and set overflow",
			mask: 0x1E,
			sprites: []spriteOAM{
				{0xF0, 2, 0, 0},
				{20, 2, 0, 16}, {20, 2, 0, 24}, {20, 2, 0, 32}, {20, 2, 0, 40},
				{20, 2, 0, 48}, {20, 2, 0, 56}, {20, 2, 0, 64}, {20, 2, 0, 72}, {20, 2, 0, 80},
			},
			points:       []point{{72, 21, 0x05}, {80, 21, 0x2A}},
			wantOverflow: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, b := newTestPPU(t)
			setupSpriteScene(b)
			if tt.blankBG {
				for i := range 0x3C0 {
					b.vram[0x2000+i] = 0x00
				}
			}
			p.oam = *newOAM(tt.sprites...)
			p.mask = ppuMask(tt.mask)
			p.ctrl = ppuCtrl(tt.ctrl)
			p.scanline = ppuPreRenderLine
			runUntil(t, p, ppuPostRenderLine, 0)

			for _, pt := range tt.points {
				checkEqual(t, fmt.Sprintf("color at (%d, %d)", pt.x, pt.y), colorOf(pt.want), p.frame.RGBAAt(pt.x, pt.y))
			}
			checkEqual(t, "sprite 0 hit", tt.wantZeroHit, p.status.spriteZeroHit)
			checkEqual(t, "sprite overflow", tt.wantOverflow, p.status.spriteOverflow)
		})
	}
}

func TestPPUSpritesOnPreRenderLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		y         byte
		wantLine1 byte // ライン 1 の X 30 のパレットに書いた値（ライン 0 はいつも BG）
	}{
		{name: "when sprite Y is 0, draw it from line 1 and not on line 0", y: 0, wantLine1: 0x05},
		{name: "when sprite Y is $FF, draw it on neither line 0 nor line 1", y: 0xFF, wantLine1: 0x2A},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p, b := newTestPPU(t)
			setupSpriteScene(b)
			p.oam = *newOAM(spriteOAM{tt.y, 2, 0x00, 30})
			p.mask = 0x1E
			// 前のフレームのライン 239 で評価したスプライトが残っていても、プリレンダーラインで消える
			p.sprites.count = 1
			p.sprites.lines[0] = lineSprite{x: 30, patternL: 0xFF, patternH: 0xFF}
			p.scanline = ppuPreRenderLine
			runUntil(t, p, 2, 0)

			checkEqual(t, "color at (30, 0)", colorOf(0x2A), p.frame.RGBAAt(30, 0))
			checkEqual(t, "color at (30, 1)", colorOf(tt.wantLine1), p.frame.RGBAAt(30, 1))
		})
	}
}

func TestSpriteEvaluationOAMAddr(t *testing.T) {
	t.Parallel()

	// 8 個のスプライトを次のラインに掛ける（スキャンライン 5）
	eight := []spriteOAM{
		{5, 1, 0, 1}, {5, 1, 0, 2}, {5, 1, 0, 3}, {5, 1, 0, 4},
		{5, 1, 0, 5}, {5, 1, 0, 6}, {5, 1, 0, 7}, {5, 1, 0, 8},
	}

	tests := []struct {
		name         string
		oam          *[256]byte
		oamAddr      byte // dot 65 の OAMADDR
		wantX        []byte
		wantTile     byte // 最初のスプライトのタイル
		wantZero     bool // 最初のスプライトがスプライト0として扱われるか
		wantOverflow bool
	}{
		{
			name:    "when OAMADDR starts at sprite 2, treat sprite 2 as sprite zero",
			oam:     newOAM(spriteOAM{0xF0, 0, 0, 0}, spriteOAM{0xF0, 0, 0, 0}, spriteOAM{5, 7, 0, 30}),
			oamAddr: 0x08,
			wantX:   []byte{30}, wantTile: 7, wantZero: true,
		},
		{
			name:    "when first sprite is not in range, do not treat found sprite as sprite zero",
			oam:     newOAM(spriteOAM{0xF0, 0, 0, 0}, spriteOAM{5, 7, 0, 30}),
			oamAddr: 0x00,
			wantX:   []byte{30}, wantTile: 7, wantZero: false,
		},
		{
			// $01〜$04 を 1 個のスプライトとして写す（Y・タイル・属性・X）
			name:    "when OAMADDR is misaligned and Y is in range, copy 4 bytes from there",
			oam:     oamBytes(0x01, 5, 0xE3, 0x00, 0x28),
			oamAddr: 0x01,
			wantX:   []byte{0x28}, wantTile: 0xE3, wantZero: true,
		},
		{
			// $01 の Y が掛からないので +4 して下位 2 ビットを 0 にし、$04 から読む
			name:    "when OAMADDR is misaligned and Y is out of range, realign to next sprite",
			oam:     oamBytes(0x01, 0x80, 0xFF, 0xFF, 5, 9, 0, 0x40),
			oamAddr: 0x01,
			wantX:   []byte{0x40}, wantTile: 9,
		},
		{
			// $01〜$04 の X（$80）は掛からないので +1 して下位 2 ビットを 0 にし、$04 を次の Y として読む（$80 で掛からない）。
			// $08（$30）も掛からず、$0C から 1 個見つかる。下位 2 ビットを 0 にしないと $05 から見つけてしまう
			name:    "when X is out of range with misaligned OAMADDR, realign to the sprite containing X",
			oam:     oamBytes(0x01, 5, 0xE3, 0x00, 0x80, 5, 7, 0, 0x30, 0xFF, 0xFF, 0xFF, 5, 9, 0, 0x40),
			oamAddr: 0x01,
			wantX:   []byte{0x80, 0x40}, wantTile: 0xE3, wantZero: true,
		},
		{
			// OAMADDR が $FD から始まると、Y・タイル・属性を写して $00 に進んだところで一周し、X を写さずに止まる（描かれない）
			name:    "when OAMADDR wraps around in the middle of a sprite, stop copying and drop it",
			oam:     oamBytes(0xFD, 5, 3, 0),
			oamAddr: 0xFD,
			wantX:   []byte{}, wantTile: 3,
		},
		{
			// 8 個のあと Y（$FF）が掛からないとき、下位 2 ビットが 3 なら +1 だけ進む。
			// OAMADDR を $03 から始めて、8 個（$03〜$22）のあと $23 から +1 で $24 を Y として読み、掛かる（+5 なら $28 で掛からない）
			name:         "when sprite after 8 is out of range at low bits 3, advance OAMADDR by 1",
			oam:          oamBytes(0x03, append(repeatBytes(8, 5, 1, 0, 1), 0xFF, 5)...),
			oamAddr:      0x03,
			wantX:        []byte{1, 1, 1, 1, 1, 1, 1, 1},
			wantTile:     1,
			wantZero:     true,
			wantOverflow: true,
		},
		{
			// 9 個目を見つけたあとは、10 個目の Y が掛かっても数えない（オーバーフローは立ったまま、1 回だけ）
			name:         "when 9th sprite is found, keep overflow and ignore later sprites",
			oam:          newOAM(append(eight, spriteOAM{5, 1, 0, 9}, spriteOAM{5, 1, 0, 10})...),
			wantX:        []byte{1, 2, 3, 4, 5, 6, 7, 8},
			wantTile:     1,
			wantZero:     true,
			wantOverflow: true,
		},
		{
			// 8 個のあと、9 個目の Y（$FF）が掛からないと +5 して $25（10 個目のタイル）を Y として読む
			name:         "when sprite after 8 is out of range, read next sprite's tile as Y and set overflow",
			oam:          newOAM(append(eight, spriteOAM{0xFF, 0xFF, 0xFF, 0xFF}, spriteOAM{0xFF, 5, 0xFF, 0xFF})...),
			wantX:        []byte{1, 2, 3, 4, 5, 6, 7, 8},
			wantTile:     1,
			wantZero:     true,
			wantOverflow: true,
		},
		{
			// 10 個目の Y は掛かるが、+5 で読み飛ばすので見つからない
			name:     "when 10th sprite is in range only by its Y, miss it by the overflow bug",
			oam:      newOAM(append(eight, spriteOAM{0xFF, 0xFF, 0xFF, 0xFF}, spriteOAM{5, 0xFF, 0xFF, 0xFF})...),
			wantX:    []byte{1, 2, 3, 4, 5, 6, 7, 8},
			wantTile: 1,
			wantZero: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := evaluateLine(t, tt.oam, tt.oamAddr, 5, 8, 0)
			checkEqual(t, "overflow", tt.wantOverflow, p.status.spriteOverflow)
			s := p.sprites
			got := make([]byte, 0, s.count)
			for _, l := range s.lines[:s.count] {
				got = append(got, l.x)
			}
			if !reflect.DeepEqual(tt.wantX, got) {
				t.Fatalf("wrong sprites X\nwant:%v\ngot :%v", tt.wantX, got)
			}
			checkEqual(t, "tile", tt.wantTile, p.eval.secondary[1])
			if s.count > 0 {
				checkEqual(t, "sprite zero", tt.wantZero, s.lines[0].isZero)
			}

		})
	}
}

// oamBytes は addr から data を書いた OAM（ほかは $FF）。
func oamBytes(addr byte, data ...byte) *[256]byte {
	oam := newOAM()
	copy(oam[addr:], data)
	return oam
}

// repeatBytes は data を n 回くり返したバイト列。
func repeatBytes(n int, data ...byte) []byte {
	out := make([]byte, 0, n*len(data))
	for range n {
		out = append(out, data...)
	}
	return out
}

func TestSpriteEvaluationClearAfterFullLine(t *testing.T) {
	t.Parallel()

	// 前のラインで 8 個見つかって満杯のままでも、dot 1〜64 で 32 バイトすべてを $FF に埋め直す
	e := spriteEvaluation{full: true}
	for i := range e.secondary {
		e.secondary[i] = 0x12
	}
	for dot := uint16(1); dot <= ppuDotSecondaryOAMClearLast; dot++ {
		e.clearSecondary(dot)
	}
	checkEqual(t, "secondary OAM", initialSpriteEvaluation().secondary, e.secondary)
}
