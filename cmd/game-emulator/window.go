package main

import (
	"fmt"

	"github.com/canpok1/game-emulator/internal/infra/desktop"
)

// runWindow はウィンドウを開く。
func runWindow() error {
	if err := desktop.Run("game-emulator", helloMessage); err != nil {
		return fmt.Errorf("failed to run window: %w", err)
	}
	return nil
}
