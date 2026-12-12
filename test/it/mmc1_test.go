package it_test

import (
	"fmt"
	"os"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
	"github.com/canpok1/game-emulator/internal/domain/nes"
)

const (
	mmc1ROMPath = "../roms/mmc1-test/mmc1.nes"

	// MMC1 のテスト ROM は VBlank を 2 回待ってから全項目を確かめ、3 フレームほどで終える。余裕を見て 10 回 RunFrame する
	mmc1Frames = 10

	mmc1ResultAddr = 0x0010 // 項目ごとの結果の先頭（$00 = 合格）
	mmc1DoneAddr   = 0x0020 // 全項目を終えたら mmc1DoneMark
	mmc1DoneMark   = 0xA5
)

// mmc1Tests はテスト ROM の項目（$0010 からの順。test/roms/mmc1-test/fixed.s の先頭のコメントと NUM_TESTS に合わせる）。
var mmc1Tests = []string{
	"power-on banks",
	"prg mode 3",
	"prg mode 2",
	"prg mode 0",
	"surom outer 256KB",
	"surom outer 256KB in prg mode 2",
	"consecutive-cycle write",
	"reset bit",
	"prg-ram enable",
	"mirroring",
	"chr 4KB mode",
}

// TestMMC1 は自作の MMC1 のテスト ROM（SUROM と同じ PRG-ROM 512KB・CHR-RAM 8KB）を動かし、項目ごとの結果が合格か確かめる。
func TestMMC1(t *testing.T) {
	t.Parallel()

	rom, err := os.ReadFile(mmc1ROMPath)
	if err != nil {
		t.Fatalf("failed to read ROM; path: %v: %v", mmc1ROMPath, err)
	}
	m, err := nes.Factory{}.New(rom, machine.Options{})
	if err != nil {
		t.Fatalf("failed to create NES; path: %v: %v", mmc1ROMPath, err)
	}
	for range mmc1Frames {
		m.RunFrame(machine.Input{})
	}
	mem, ok := m.(machine.MemoryReader)
	if !ok {
		t.Fatalf("failed to read memory, NES does not implement machine.MemoryReader")
	}
	// 全項目を終えたことを先に確かめる（途中で止まると、残りの項目が未実行の $EE のまま）
	if got := mem.ReadMemory(mmc1DoneAddr); got != mmc1DoneMark {
		t.Fatalf("wrong done mark, test ROM did not finish\nwant:%#02x\ngot :%#02x", mmc1DoneMark, got)
	}

	for i, name := range mmc1Tests {
		t.Run(fmt.Sprintf("when %v is tested, pass", name), func(t *testing.T) {
			t.Parallel()

			// $00 が合格。不合格なら、項目の中で何番目の確認で落ちたか（fixed.s の各項目の expect の順）
			if got := mem.ReadMemory(uint32(mmc1ResultAddr + i)); got != 0x00 {
				t.Errorf("wrong result, value is the failed check number\nwant:%#02x\ngot :%#02x", 0x00, got)
			}
		})
	}
}
