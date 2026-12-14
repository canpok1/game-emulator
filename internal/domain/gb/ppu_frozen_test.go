package gb

import (
	"image/color"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestFreezeAccess(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		mode      byte
		switching bool
		want      byte
	}{
		{name: "when speed switch starts in HBlank, no access", mode: modeHBlank, switching: true, want: accessNone},
		{name: "when speed switch starts in VBlank, no access", mode: modeVBlank, switching: true, want: accessNone},
		{name: "when speed switch starts in OAM scan, no OAM access", mode: modeOAM, switching: true, want: accessNoOAM},
		{name: "when speed switch starts in drawing, full access", mode: modeDraw, switching: true, want: accessAll},
		{name: "when STOP starts in OAM scan, no access", mode: modeOAM, want: accessNone},
		{name: "when STOP starts in drawing, full access", mode: modeDraw, want: accessAll},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := newPPU(&interrupts{}, modelCGB)
			p.mode = tt.mode
			p.freezeAccess(tt.switching)
			if p.frozenAccess != tt.want {
				t.Errorf("wrong frozen access\nwant:%v\ngot :%v", tt.want, p.frozenAccess)
			}
		})
	}
}

func TestFrozenPixel(t *testing.T) {
	t.Parallel()

	p := newPPU(&interrupts{}, modelCGB)
	setColor(&p.bgPalette, 0, 1, 0x001F)  // 背景の色 1 = 赤
	setColor(&p.objPalette, 0, 1, 0x7C00) // スプライトの色 1 = 青
	obj := objPixel{color: 1}
	red, blue := p.pixel(1, objPixel{}), p.pixel(1, obj)

	tests := []struct {
		name   string
		access byte
		want   color.RGBA
	}{
		{name: "when full access, sprite is drawn", access: accessAll, want: blue},
		{name: "when no OAM access, only background is drawn", access: accessNoOAM, want: red},
		{name: "when no access, pixel is black", access: accessNone, want: blackPixel},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			q := *p
			q.frozenAccess = tt.access
			if got := q.frozenPixel(1, obj); got != tt.want {
				t.Errorf("wrong pixel\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

// TestStopScreen は、STOP のあいだ白黒の GB は画面を止め、GBC は画面を進めて（HBlank で止まったので）黒を描くこと、
// ボタンで抜けると元に戻ることを確かめる。
func TestStopScreen(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		model     model
		wantMoved bool // 止まっているあいだに画面のラインが進んだか
		wantBlack bool // 止まっているあいだに描いたラインが黒いか
	}{
		{name: "when DMG stops, screen stops", model: modelDMG},
		{name: "when CGB stops in HBlank, screen goes on and draws black", model: modelCGB, wantMoved: true, wantBlack: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, tt.model)
			b.ppu.bgp = 0x00 // 白黒の GB でも黒くならないように、背景を白にする
			for b.ppu.line != 10 || b.ppu.mode != modeHBlank {
				b.tick()
			}
			b.stop(false)
			for range dotsPerLine * 4 / dotsPerMCycle {
				b.tick()
			}
			if moved := b.ppu.line != 10; moved != tt.wantMoved {
				t.Errorf("wrong screen progress\nwant moved:%v\ngot :%v (line %v)", tt.wantMoved, moved, b.ppu.line)
			}
			if black := b.ppu.frame.RGBAAt(0, 12) == blackPixel; black != tt.wantBlack {
				t.Errorf("wrong line 12\nwant black:%v\ngot :%v", tt.wantBlack, black)
			}
			b.joypad.setButtons(machine.Buttons(0).With(machine.ButtonA))
			b.write(joypAddr, joypSelectDpad)
			b.tick()
			if b.stopped || b.ppu.frozenAccess != accessAll {
				t.Errorf("wrong state after button\nwant:running, full access\ngot :stopped=%v, access=%v", b.stopped, b.ppu.frozenAccess)
			}
		})
	}
}

// TestSpeedSwitchFrozenAccess は、速さの切り替えのあとの待ちのあいだ画面が使えるものが固まり、待ちが終わると戻ることを確かめる。
func TestSpeedSwitchFrozenAccess(t *testing.T) {
	t.Parallel()

	b := newBus(&fakeCartridge{}, 0, modelCGB)
	for b.ppu.mode != modeOAM {
		b.tick()
	}
	b.write(spdAddr, spdPrepare)
	b.stop(false)
	if b.ppu.frozenAccess != accessNoOAM {
		t.Errorf("wrong frozen access while waiting\nwant:%v\ngot :%v", accessNoOAM, b.ppu.frozenAccess)
	}
	for range speedSwitchMCycles {
		b.tick()
	}
	if b.cgb.switchWait != 0 || b.ppu.frozenAccess != accessAll {
		t.Errorf("wrong state after waiting\nwant:wait 0, full access\ngot :wait %v, access %v", b.cgb.switchWait, b.ppu.frozenAccess)
	}
}
