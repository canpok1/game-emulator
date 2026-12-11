package main

import (
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
	"github.com/canpok1/game-emulator/internal/infra/desktop"
	"github.com/canpok1/game-emulator/internal/infra/storage"
)

// errWindowArgs はウィンドウで動かすときの引数が正しくないときのエラー。
var errWindowArgs = errors.New("invalid window args")

// windowScale はウィンドウの大きさを、ハードの画面の何倍にするか。
const windowScale = 2

// windowOptions はウィンドウで動かすときのフラグ。
type windowOptions struct {
	disableSound bool
}

// runWindow はウィンドウを開いて ROM を動かし、ウィンドウが閉じられるまで戻らない。
// 開いた ROM は設定（config.json）の最近使った ROM に足す。設定を読み書きできなくても遊べるように、そのときはログに出して続ける。
func runWindow(romPath string, wo windowOptions, logger *slog.Logger) error {
	st := storage.OS{}
	mo := machine.Options{SampleRate: desktop.SampleRate}
	if wo.disableSound {
		mo.SampleRate = 0
	}
	// ROM を開けないときは、ウィンドウを開く前に失敗する
	session, err := openSession(st, romPath, mo)
	if err != nil {
		return err
	}
	rememberROM(st, romPath, logger)

	opts := desktop.Options{Title: "game-emulator - " + filepath.Base(romPath), Scale: windowScale, DisableSound: wo.disableSound}
	if err := desktop.Run(session, opts); err != nil {
		return fmt.Errorf("failed to run window; rom: %v: %w", romPath, err)
	}
	return nil
}

// rememberROM は romPath を設定の最近使った ROM の先頭に足して保存する。失敗してもログに出すだけにする。
func rememberROM(st storage.OS, romPath string, logger *slog.Logger) {
	abs, err := filepath.Abs(romPath)
	if err != nil {
		logger.Warn("failed to get absolute ROM path, recent ROMs are not updated", slog.String("path", romPath), slog.Any("error", err))
		return
	}
	path, err := storage.ConfigPath()
	if err != nil {
		logger.Warn("failed to get config path, recent ROMs are not updated", slog.Any("error", err))
		return
	}
	c, err := emulator.LoadConfig(st, path)
	if err != nil {
		// 壊れた設定は上書きしない（手で直せば、ほかの設定も残る）
		logger.Warn("failed to load config, recent ROMs are not updated", slog.String("path", path), slog.Any("error", err))
		return
	}
	c.AddRecentROM(abs)
	if err := emulator.SaveConfig(st, path, c); err != nil {
		logger.Warn("failed to save config, recent ROMs are not updated", slog.String("path", path), slog.Any("error", err))
	}
}
