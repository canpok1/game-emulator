package dialog

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/hajimehoshi/dialog"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

// ROMChooser は OS 標準のファイルを選ぶ画面で ROM を選ばせる（emulator.ROMChooser の実装）。
type ROMChooser struct{}

// ChooseROM は dir を開いた状態で選ぶ画面を出し、選んだファイルのパスを返す。
func (ROMChooser) ChooseROM(dir string, exts []string) (path string, err error) {
	// ライブラリは、Linux で GTK 3 が無いときや画面につながらないときに panic する
	switch os.Getenv("GE_SPIKE") {
	case "z":
		return zen(dir)
	case "f":
		defer refocus()
	}
	defer func() {
		if r := recover(); r != nil {
			path, err = "", fmt.Errorf("failed to choose rom; reason: %v: %w", r, emulator.ErrChooserUnavailable)
		}
	}()
	path, err = dialog.File().Title("ROM を選ぶ").SetStartDir(dir).Filter("ROM", filterExtensions(exts)...).Load()
	if errors.Is(err, dialog.ErrCancelled) {
		return "", fmt.Errorf("failed to choose rom: %w", emulator.ErrChooseCanceled)
	}
	if err != nil {
		return "", fmt.Errorf("failed to choose rom; dir: %v: %w", dir, err)
	}
	return path, nil
}

// filterExtensions は拡張子（.nes など）を、ライブラリに渡す形（点なし）にする。
// Linux の画面は大文字と小文字を区別するので、両方を入れる。
func filterExtensions(exts []string) []string {
	names := make([]string, 0, len(exts)*2)
	for _, ext := range exts {
		name := strings.TrimPrefix(ext, ".")
		names = append(names, strings.ToLower(name), strings.ToUpper(name))
	}
	return names
}
