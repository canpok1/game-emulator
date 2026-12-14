package gb

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

const (
	// cpuTestROMDir は自作の CPU のテスト ROM（1 命令 1 ファイル）のフォルダ。
	cpuTestROMDir = "../../../test/roms/gb-cpu-test"
	// cpuTestROMFrames は自作の CPU のテスト ROM を動かすフレーム数。どれも 1 フレームかからずに終わるので、余裕を見た数。
	cpuTestROMFrames = 5
	// mooneyeDir は mooneye-test-suite のフォルダ。
	mooneyeDir = "../../../test/roms/mooneye-test-suite"
	// mooneyeFrames は mooneye-test-suite を動かすフレーム数。いちばん長いもの（emulator-only/mbc1/bits_ramg）で 350 フレームほどかかる。
	// それに余裕を見た数。
	mooneyeFrames = 420
)

// passRegisters は、テスト ROM が合格を知らせるときの B・C・D・E・H・L（mooneye-test-suite と同じ）。
var passRegisters = [6]byte{3, 5, 8, 13, 21, 34}

// mooneyePassing は、合格することを確かめる mooneye-test-suite の ROM（mooneyeDir からのパス）。
// 通らずに残っているものは testing.md の「GB のテスト用 ROM」に書く。
var mooneyePassing = []string{
	"acceptance/add_sp_e_timing.gb",
	"acceptance/bits/mem_oam.gb",
	"acceptance/bits/reg_f.gb",
	"acceptance/bits/unused_hwio-GS.gb",
	"acceptance/boot_div-dmgABCmgb.gb",
	"acceptance/boot_regs-dmgABC.gb",
	"acceptance/call_cc_timing.gb",
	"acceptance/call_cc_timing2.gb",
	"acceptance/call_timing.gb",
	"acceptance/call_timing2.gb",
	"acceptance/div_timing.gb",
	"acceptance/ei_sequence.gb",
	"acceptance/ei_timing.gb",
	"acceptance/halt_ime0_ei.gb",
	"acceptance/halt_ime0_nointr_timing.gb",
	"acceptance/halt_ime1_timing.gb",
	"acceptance/if_ie_registers.gb",
	"acceptance/instr/daa.gb",
	"acceptance/interrupts/ie_push.gb",
	"acceptance/intr_timing.gb",
	"acceptance/jp_cc_timing.gb",
	"acceptance/jp_timing.gb",
	"acceptance/ld_hl_sp_e_timing.gb",
	"acceptance/oam_dma/basic.gb",
	"acceptance/oam_dma/reg_read.gb",
	"acceptance/oam_dma/sources-GS.gb",
	"acceptance/oam_dma_restart.gb",
	"acceptance/oam_dma_start.gb",
	"acceptance/oam_dma_timing.gb",
	"acceptance/pop_timing.gb",
	"acceptance/ppu/hblank_ly_scx_timing-GS.gb",
	"acceptance/ppu/intr_1_2_timing-GS.gb",
	"acceptance/ppu/intr_2_0_timing.gb",
	"acceptance/ppu/intr_2_mode0_timing.gb",
	"acceptance/ppu/intr_2_mode3_timing.gb",
	"acceptance/ppu/intr_2_oam_ok_timing.gb",
	"acceptance/ppu/stat_irq_blocking.gb",
	"acceptance/ppu/stat_lyc_onoff.gb",
	"acceptance/ppu/vblank_stat_intr-GS.gb",
	"acceptance/push_timing.gb",
	"acceptance/rapid_di_ei.gb",
	"acceptance/ret_cc_timing.gb",
	"acceptance/ret_timing.gb",
	"acceptance/reti_intr_timing.gb",
	"acceptance/reti_timing.gb",
	"acceptance/rst_timing.gb",
	"acceptance/serial/boot_sclk_align-dmgABCmgb.gb",
	"acceptance/timer/div_write.gb",
	"acceptance/timer/rapid_toggle.gb",
	"acceptance/timer/tim00.gb",
	"acceptance/timer/tim00_div_trigger.gb",
	"acceptance/timer/tim01.gb",
	"acceptance/timer/tim01_div_trigger.gb",
	"acceptance/timer/tim10.gb",
	"acceptance/timer/tim10_div_trigger.gb",
	"acceptance/timer/tim11.gb",
	"acceptance/timer/tim11_div_trigger.gb",
	"acceptance/timer/tima_reload.gb",
	"acceptance/timer/tima_write_reloading.gb",
	"acceptance/timer/tma_write_reloading.gb",
	"emulator-only/mbc1/bits_bank1.gb",
	"emulator-only/mbc1/bits_bank2.gb",
	"emulator-only/mbc1/bits_mode.gb",
	"emulator-only/mbc1/bits_ramg.gb",
	"emulator-only/mbc1/ram_256kb.gb",
	"emulator-only/mbc1/ram_64kb.gb",
	"emulator-only/mbc1/rom_16Mb.gb",
	"emulator-only/mbc1/rom_1Mb.gb",
	"emulator-only/mbc1/rom_2Mb.gb",
	"emulator-only/mbc1/rom_4Mb.gb",
	"emulator-only/mbc1/rom_512kb.gb",
	"emulator-only/mbc1/rom_8Mb.gb",
	"emulator-only/mbc5/rom_16Mb.gb",
	"emulator-only/mbc5/rom_1Mb.gb",
	"emulator-only/mbc5/rom_2Mb.gb",
	"emulator-only/mbc5/rom_32Mb.gb",
	"emulator-only/mbc5/rom_4Mb.gb",
	"emulator-only/mbc5/rom_512kb.gb",
	"emulator-only/mbc5/rom_64Mb.gb",
	"emulator-only/mbc5/rom_8Mb.gb",
}

// TestCPUTestROMs は自作の CPU のテスト ROM を動かし、合格を知らせたかを確かめる。
func TestCPUTestROMs(t *testing.T) {
	t.Parallel()

	roms, err := filepath.Glob(filepath.Join(cpuTestROMDir, "*.gb"))
	if err != nil || len(roms) == 0 {
		t.Fatalf("no CPU test ROM; dir: %v, err: %v", cpuTestROMDir, err)
	}
	for _, path := range roms {
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()
			runTestROM(t, path, cpuTestROMFrames)
		})
	}
}

const (
	// sameSuiteDir は SameSuite のフォルダ。
	sameSuiteDir = "../../../test/roms/samesuite"
	// sameSuiteFrames は SameSuite を動かすフレーム数。どれも数フレームで終わる。余裕を見た数。
	sameSuiteFrames = 60
)

// sameSuitePassing は、合格することを確かめる SameSuite の ROM（sameSuiteDir からのパス）。
var sameSuitePassing = []string{
	"dma/gbc_dma_cont.gb",
	"dma/gdma_addr_mask.gb",
	"dma/hdma_lcd_off.gb",
	"dma/hdma_mode0.gb",
	"ppu/blocking_bgpi_increase.gb",
}

// TestSameSuiteROMs は SameSuite のうち、いま作ってある部品で動くものを動かし、合格を知らせたかを確かめる。
// 同梱した ROM はどれもヘッダの GBC のフラグが $80 なので、GBC（CGB モード）で動く。
func TestSameSuiteROMs(t *testing.T) {
	t.Parallel()

	for _, name := range sameSuitePassing {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runTestROM(t, filepath.Join(sameSuiteDir, name), sameSuiteFrames)
		})
	}
}

// TestMooneyeROMs は mooneye-test-suite のうち、いま作ってある部品で動くものを動かし、合格を知らせたかを確かめる。
func TestMooneyeROMs(t *testing.T) {
	t.Parallel()

	for _, name := range mooneyePassing {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runTestROM(t, filepath.Join(mooneyeDir, name), mooneyeFrames)
		})
	}
}

// runTestROM はテスト ROM path を最大 frames フレーム動かし、合格を知らせたかを確かめる。
//
// テスト ROM は合格（か不合格）を B〜L に入れて LD B,B を実行したあと、同じ場所で回り続ける（レジスタは変わらない）。
// そこで LD B,B を見張らずに、1 フレームごとに CPU のレジスタを見て、合格の値になるか frames フレームで止める（docs/development/testing.md）。
func runTestROM(t *testing.T, path string, frames int) {
	t.Helper()

	rom, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read ROM: %v", err)
	}
	m, err := Factory{}.New(rom, machine.Options{})
	if err != nil {
		t.Fatalf("failed to create GB: %v", err)
	}
	c := m.(*gb).cpu
	registers := func() [6]byte { return [6]byte{c.b, c.c, c.d, c.e, c.h, c.l} }
	// 合格の値は偶然にはそろわないので、そろった時点で止める（多くの ROM は 50 フレームほどで終わる）
	for i := 0; i < frames && registers() != passRegisters; i++ {
		m.RunFrame(machine.Input{})
	}
	if got := registers(); got != passRegisters {
		t.Errorf("wrong registers, test ROM did not pass ($42 means fail)\nwant:%v\ngot :%v", passRegisters, got)
	}
}

const (
	// acid2Dir は dmg-acid2 のフォルダ。
	acid2Dir = "../../../test/roms/dmg-acid2"
	// acid2Frames は dmg-acid2 を動かすフレーム数。描き終えて LD B,B を実行するまで数フレーム。余裕を見た数。
	acid2Frames = 30
)

// TestDMGAcid2 は dmg-acid2 を動かし、画面が参照画像と 1 ドットずつ同じかを確かめる（docs/development/testing.md）。
func TestDMGAcid2(t *testing.T) {
	t.Parallel()

	runAcid2(t, filepath.Join(acid2Dir, "dmg-acid2.gb"), filepath.Join(acid2Dir, "reference-dmg.png"))
}

// cgbAcid2Dir は cgb-acid2 のフォルダ。
const cgbAcid2Dir = "../../../test/roms/cgb-acid2"

// TestCGBAcid2 は cgb-acid2 を GBC（CGB モード）で動かし、画面が参照画像と 1 ドットずつ同じかを確かめる（docs/development/testing.md）。
func TestCGBAcid2(t *testing.T) {
	t.Parallel()

	runAcid2(t, filepath.Join(cgbAcid2Dir, "cgb-acid2.gbc"), filepath.Join(cgbAcid2Dir, "reference.png"))
}

// runAcid2 は dmg-acid2・cgb-acid2 の ROM path を acid2Frames フレーム動かし、画面を参照画像 reference と比べる。
func runAcid2(t *testing.T, path, reference string) {
	t.Helper()

	rom, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("failed to read ROM: %v", err)
	}
	m, err := Factory{}.New(rom, machine.Options{})
	if err != nil {
		t.Fatalf("failed to create GB: %v", err)
	}
	var out machine.Output
	for range acid2Frames {
		out = m.RunFrame(machine.Input{})
	}
	compareScreen(t, out.Frame, reference)
}

const (
	// rtc3testDir は rtc3test のフォルダ。
	rtc3testDir = "../../../test/roms/rtc3test"
	// rtc3testFrames は rtc3test の項目を選んでから結果がそろうまでのフレーム数。いちばん長い「Sub-second writes」で約 2500 フレーム。
	rtc3testFrames = 4000
	// rtc3testMenuFrames は、rtc3test のメニューが出てボタンを読むようになるまでのフレーム数。
	rtc3testMenuFrames = 120
	// rtc3testPressFrames はボタンを 1 回押すフレーム数と、次に押すまで離しておくフレーム数。
	rtc3testPressFrames = 10
)

// TestRTC3Test は rtc3test のメニューで項目を選んで動かし、結果の画面が期待する画面（すべて PASS か期待どおりの ms）と
// 1 ドットずつ同じかを確かめる（docs/development/testing.md）。
func TestRTC3Test(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		downs int    // メニューで下を押す回数
		want  string // 期待する画面（rtc3testDir/expected/ の下）
	}{
		{name: "when basic tests are run, all pass", downs: 0, want: "basic.png"},
		{name: "when range tests are run, all pass", downs: 1, want: "range.png"},
		{name: "when sub-second writes are run, all times are as expected", downs: 2, want: "sub-second.png"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rom, err := os.ReadFile(filepath.Join(rtc3testDir, "rtc3test.gb"))
			if err != nil {
				t.Fatalf("failed to read ROM: %v", err)
			}
			m, err := Factory{}.New(rom, machine.Options{})
			if err != nil {
				t.Fatalf("failed to create GB: %v", err)
			}
			run := func(frames int, b machine.Buttons) {
				for range frames {
					m.RunFrame(machine.Input{Pads: [4]machine.Buttons{b}})
				}
			}
			run(rtc3testMenuFrames, 0)
			for range tt.downs {
				run(rtc3testPressFrames, buttons(machine.ButtonDown))
				run(rtc3testPressFrames, 0)
			}
			run(rtc3testPressFrames, buttons(machine.ButtonA))
			run(rtc3testFrames, 0)
			compareScreen(t, m.RunFrame(machine.Input{}).Frame, filepath.Join(rtc3testDir, "expected", tt.want))
		})
	}
}

// compareScreen は画面 got が画像ファイル path と 1 ドットずつ同じかを確かめる。違えば最初の 5 ドットと、違うドットの数を報告する。
func compareScreen(t *testing.T, got *image.RGBA, path string) {
	t.Helper()

	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("failed to open reference image: %v", err)
	}
	defer f.Close()
	want, err := png.Decode(f)
	if err != nil {
		t.Fatalf("failed to decode reference image: %v", err)
	}
	diff := 0
	for y := range screenHeight {
		for x := range screenWidth {
			r, g, b, _ := want.At(x, y).RGBA()
			p := got.RGBAAt(x, y)
			if uint32(p.R)<<8|uint32(p.R) != r || uint32(p.G)<<8|uint32(p.G) != g || uint32(p.B)<<8|uint32(p.B) != b {
				if diff < 5 {
					t.Errorf("wrong pixel; x: %d, y: %d\nwant:%02x\ngot :%02x", x, y, r>>8, p.R)
				}
				diff++
			}
		}
	}
	if diff > 0 {
		t.Errorf("wrong screen, %d pixels differ from reference image", diff)
	}
}
