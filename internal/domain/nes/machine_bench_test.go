package nes

import (
	"os"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// BenchmarkRunFrame は 1 フレームぶんの計算の時間を測る。速くする変更の前後で比べるのに使う
// （go test -run '^$' -bench RunFrame ./internal/domain/nes/）。
func BenchmarkRunFrame(b *testing.B) {
	benches := []struct {
		name       string
		rom        string
		sampleRate int
	}{
		{name: "menu screen with audio", rom: "../../../test/roms/accuracycoin/AccuracyCoin.nes", sampleRate: 48000},
		{name: "menu screen without audio", rom: "../../../test/roms/accuracycoin/AccuracyCoin.nes"},
	}
	for _, bb := range benches {
		b.Run(bb.name, func(b *testing.B) {
			rom, err := os.ReadFile(bb.rom)
			if err != nil {
				b.Fatalf("failed to read ROM; path: %v: %v", bb.rom, err)
			}
			m, err := Factory{}.New(rom, machine.Options{SampleRate: bb.sampleRate})
			if err != nil {
				b.Fatalf("failed to create NES; path: %v: %v", bb.rom, err)
			}
			for range 120 {
				// メニューが出るまで進める
				m.RunFrame(machine.Input{})
			}
			b.ResetTimer()
			for range b.N {
				m.RunFrame(machine.Input{})
			}
		})
	}
}
