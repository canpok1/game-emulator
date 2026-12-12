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
)

// passRegisters は、テスト ROM が合格を知らせるときの B・C・D・E・H・L（mooneye-test-suite と同じ）。
var passRegisters = [6]byte{3, 5, 8, 13, 21, 34}

// TestCPUTestROMs は自作の CPU のテスト ROM を動かし、合格を知らせたかを確かめる。
//
// テスト ROM は合格（か不合格）を B〜L に入れて LD B,B を実行したあと、同じ場所で回り続ける（レジスタは変わらない）。
// そこで LD B,B を見張らずに、決まったフレーム数だけ動かしてから CPU のレジスタを見る（docs/development/testing.md）。
func TestCPUTestROMs(t *testing.T) {
	t.Parallel()

	roms, err := filepath.Glob(filepath.Join(cpuTestROMDir, "*.gb"))
	if err != nil || len(roms) == 0 {
		t.Fatalf("no CPU test ROM; dir: %v, err: %v", cpuTestROMDir, err)
	}
	for _, path := range roms {
		t.Run(filepath.Base(path), func(t *testing.T) {
			t.Parallel()

			rom, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("failed to read ROM: %v", err)
			}
			m, err := Factory{}.New(rom, machine.Options{})
			if err != nil {
				t.Fatalf("failed to create GB: %v", err)
			}
			for range cpuTestROMFrames {
				m.RunFrame(machine.Input{})
			}
			c := m.(*gb).cpu
			if got := [6]byte{c.b, c.c, c.d, c.e, c.h, c.l}; got != passRegisters {
				t.Errorf("wrong registers, test ROM did not pass ($42 means fail)\nwant:%v\ngot :%v", passRegisters, got)
			}
		})
	}
}
