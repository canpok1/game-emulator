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

	newColorPPU := func() *ppu {
		p := newPPU(&interrupts{}, modelCGB)
		setColor(&p.bgPalette, 0, 1, 0x001F)  // 背景の色 1 = 赤
		setColor(&p.objPalette, 0, 1, 0x7C00) // スプライトの色 1 = 青
		return p
	}
	obj := objPixel{color: 1}
	red, blue := newColorPPU().pixel(1, objPixel{}), newColorPPU().pixel(1, obj)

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

			q := newColorPPU()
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
		mode      byte // STOP を実行するときのモード
		wantMoved bool // 止まっているあいだに画面のラインが進んだか
		wantBlack bool // 止まっているあいだに描いたラインが黒いか
	}{
		{name: "when DMG stops, screen stops", model: modelDMG, mode: modeHBlank},
		{name: "when CGB stops in HBlank, screen goes on and draws black", model: modelCGB, mode: modeHBlank, wantMoved: true, wantBlack: true},
		{name: "when CGB stops in OAM scan, screen goes on and draws black", model: modelCGB, mode: modeOAM, wantMoved: true, wantBlack: true},
		{name: "when CGB stops in drawing, screen goes on as usual", model: modelCGB, mode: modeDraw, wantMoved: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, tt.model)
			b.ppu.bgp = 0x00 // 白黒の GB でも黒くならないように、背景を白にする
			for b.ppu.line != 10 || b.ppu.mode != tt.mode {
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

// TestSpeedSwitchFrozenAccess は、速さの切り替えのあとの待ちのあいだ画面が使えるものが止まり始めたときのモードで固まり、
// 待ちが終わるか割り込みが待つようになると戻ることを確かめる。
func TestSpeedSwitchFrozenAccess(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		mode       byte // 切り替えるときのモード
		interrupt  bool // 待ちの途中で割り込みを要求する（偽なら待ちが終わるまで進める）
		wantFrozen byte
	}{
		{name: "when switch starts in HBlank, nothing is usable until wait ends", mode: modeHBlank, wantFrozen: accessNone},
		{name: "when switch starts in OAM scan, OAM is not usable until wait ends", mode: modeOAM, wantFrozen: accessNoOAM},
		{name: "when switch starts in drawing, everything is usable", mode: modeDraw, wantFrozen: accessAll},
		{name: "when interrupt ends wait, everything becomes usable", mode: modeHBlank, interrupt: true, wantFrozen: accessNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, modelCGB)
			for b.ppu.mode != tt.mode {
				b.tick()
			}
			b.write(spdAddr, spdPrepare)
			b.stop(false)
			if b.ppu.frozenAccess != tt.wantFrozen {
				t.Errorf("wrong frozen access while waiting\nwant:%v\ngot :%v", tt.wantFrozen, b.ppu.frozenAccess)
			}
			waits := speedSwitchMCycles
			if tt.interrupt {
				b.tick()
				b.intr.enable, b.intr.flag = intVBlank, intVBlank
				waits = 1
			}
			for range waits {
				b.tick()
			}
			if b.cgb.switchWait != 0 || b.ppu.frozenAccess != accessAll {
				t.Errorf("wrong state after waiting\nwant:wait 0, full access\ngot :wait %v, access %v", b.cgb.switchWait, b.ppu.frozenAccess)
			}
		})
	}
}

// TestStopRunFrame は、STOP のあいだ、白黒の GB の RunFrame は 1 フレームぶんの時間で返し、
// GBC の RunFrame は画面を描き終えたところ（VBlank）で返すことを確かめる。
func TestStopRunFrame(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		model    model
		wantLine int // RunFrame が返ったときの画面のライン
	}{
		{name: "when DMG stops, RunFrame returns after one frame of time with screen stopped", model: modelDMG, wantLine: 10},
		{name: "when CGB stops, RunFrame returns at VBlank", model: modelCGB, wantLine: screenHeight},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newGB(&fakeCartridge{}, 0, tt.model, 0)
			for g.bus.ppu.line != 10 {
				g.bus.tick()
			}
			g.bus.stop(false)
			g.cpu.stopped = true
			g.RunFrame(machine.Input{})
			if g.bus.ppu.line != tt.wantLine {
				t.Errorf("wrong line after RunFrame\nwant:%v\ngot :%v", tt.wantLine, g.bus.ppu.line)
			}
		})
	}
}
