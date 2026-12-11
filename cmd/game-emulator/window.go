package main

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/canpok1/game-emulator/internal/domain/machine"
	"github.com/canpok1/game-emulator/internal/infra/desktop"
)

// errWindowArgs はウィンドウで動かすときの引数が正しくないときのエラー。
var errWindowArgs = errors.New("invalid window args")

// windowScale はウィンドウの大きさを、ハードの画面の何倍にするか。
const windowScale = 2

// runWindow はウィンドウを開いて ROM を動かし、ウィンドウが閉じられるまで戻らない。
func runWindow(romPath string) error {
	// ROM を開けないときは、ウィンドウを開く前に失敗する
	session, err := openSession(romPath, machine.Options{})
	if err != nil {
		return err
	}
	opts := desktop.Options{Title: "game-emulator - " + filepath.Base(romPath), Scale: windowScale}
	if err := desktop.Run(session, opts); err != nil {
		return fmt.Errorf("failed to run window; rom: %v: %w", romPath, err)
	}
	return nil
}
