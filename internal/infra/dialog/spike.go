package dialog

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	hd "github.com/hajimehoshi/dialog"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

func spike() bool { return os.Getenv("GE_SPIKE") != "" }

func chooseSpike(_ context.Context, dir string, exts []string) (path string, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("spike: %v: %w", r, emulator.ErrChooserUnavailable)
		}
	}()
	var e []string
	for _, x := range exts {
		e = append(e, strings.TrimPrefix(x, "."))
	}
	path, err = hd.File().Title("ROM を選ぶ").SetStartDir(dir).Filter("ROM", e...).Load()
	if errors.Is(err, hd.ErrCancelled) {
		return "", emulator.ErrChooseCanceled
	}
	return path, err
}
