package dialog

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/ncruces/zenity"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

// ROMChooser は OS 標準のファイルを選ぶ画面で ROM を選ばせる（emulator.ROMChooser の実装）。
type ROMChooser struct{}

// ChooseROM は dir を開いた状態で選ぶ画面を出し、選んだファイルのパスを返す。
func (ROMChooser) ChooseROM(ctx context.Context, dir string, exts []string) (string, error) {
	if spike() {
		return chooseSpike(ctx, dir, exts)
	}
	if !zenity.IsAvailable() {
		return "", fmt.Errorf("failed to choose rom, install zenity: %w", emulator.ErrChooserUnavailable)
	}
	path, err := zenity.SelectFile(
		zenity.Context(ctx),
		zenity.Title("ROM を選ぶ"),
		zenity.Filename(dir+string(filepath.Separator)), // 区切りで終えると、ファイル名ではなく最初に開くフォルダになる
		zenity.FileFilter{Name: "ROM", Patterns: filterPatterns(exts), CaseFold: true},
	)
	if errors.Is(err, zenity.ErrCanceled) {
		return "", fmt.Errorf("failed to choose rom: %w", emulator.ErrChooseCanceled)
	}
	if err != nil {
		return "", fmt.Errorf("failed to choose rom; dir: %v: %w", dir, err)
	}
	return path, nil
}

// filterPatterns は拡張子（.nes など）を、選べるファイル名の形（*.nes など）にする。
func filterPatterns(exts []string) []string {
	patterns := make([]string, 0, len(exts))
	for _, ext := range exts {
		patterns = append(patterns, "*"+ext)
	}
	return patterns
}
