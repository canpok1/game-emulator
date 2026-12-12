package gb

import (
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
	// mooneyeFrames は mooneye-test-suite を動かすフレーム数。画面（PPU）がまだ無いので、テストの始めに画面を切る処理が
	// LY を待って時間切れになるまでに 50 フレームほどかかる。それに余裕を見た数。
	mooneyeFrames = 120
)

// passRegisters は、テスト ROM が合格を知らせるときの B・C・D・E・H・L（mooneye-test-suite と同じ）。
var passRegisters = [6]byte{3, 5, 8, 13, 21, 34}

// mooneyePassing は、合格することを確かめる mooneye-test-suite の ROM（mooneyeDir からのパス）。
// 画面（PPU）・音（APU）・シリアル・MBC を使うものは、その部品を作るときに足す
// （OAM DMA の始まりと始め直しの acceptance/oam_dma_start・oam_dma_restart も LY を使うので、PPU を作るときに足す）。
var mooneyePassing = []string{
	"acceptance/bits/mem_oam.gb",
	"acceptance/bits/reg_f.gb",
	"acceptance/bits/unused_hwio-GS.gb",
	"acceptance/boot_div-dmgABCmgb.gb",
	"acceptance/boot_regs-dmgABC.gb",
	"acceptance/div_timing.gb",
	"acceptance/ei_sequence.gb",
	"acceptance/ei_timing.gb",
	"acceptance/halt_ime1_timing.gb",
	"acceptance/if_ie_registers.gb",
	"acceptance/instr/daa.gb",
	"acceptance/interrupts/ie_push.gb",
	"acceptance/intr_timing.gb",
	"acceptance/oam_dma/basic.gb",
	"acceptance/oam_dma/reg_read.gb",
	"acceptance/pop_timing.gb",
	"acceptance/rapid_di_ei.gb",
	"acceptance/reti_intr_timing.gb",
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

// runTestROM はテスト ROM path を frames フレーム動かし、合格を知らせたかを確かめる。
//
// テスト ROM は合格（か不合格）を B〜L に入れて LD B,B を実行したあと、同じ場所で回り続ける（レジスタは変わらない）。
// そこで LD B,B を見張らずに、決まったフレーム数だけ動かしてから CPU のレジスタを見る（docs/development/testing.md）。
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
	for range frames {
		m.RunFrame(machine.Input{})
	}
	c := m.(*gb).cpu
	if got := [6]byte{c.b, c.c, c.d, c.e, c.h, c.l}; got != passRegisters {
		t.Errorf("wrong registers, test ROM did not pass ($42 means fail)\nwant:%v\ngot :%v", passRegisters, got)
	}
}
