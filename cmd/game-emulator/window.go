package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
	"github.com/canpok1/game-emulator/internal/infra/cable"
	"github.com/canpok1/game-emulator/internal/infra/desktop"
	"github.com/canpok1/game-emulator/internal/infra/dialog"
	"github.com/canpok1/game-emulator/internal/infra/ffmpeg"
	"github.com/canpok1/game-emulator/internal/infra/lua"
	"github.com/canpok1/game-emulator/internal/infra/storage"
)

// defaultCableAddr は通信ケーブルでつなぐときに使うアドレスの既定。
const defaultCableAddr = "localhost:8770"

// errWindowArgs はウィンドウで動かすときの引数が正しくないときのエラー。
var errWindowArgs = errors.New("invalid window args")

// windowOptions はウィンドウで動かすときのフラグ。
type windowOptions struct {
	disableSound bool
	mcpAddr      string // 空でなければ、このアドレスで MCP のサーバーを立てる
	plugCable    bool   // 起動したらすぐ通信ケーブルを差す
	cableAddr    string // 通信ケーブルでつなぐときに使うアドレス
	// settings は設定の値を、この起動のあいだだけ上書きするもの（-window-scale・-always-record など）
	settings settingsOverride
}

// runWindow はウィンドウを開き、ウィンドウが閉じられるか、メニューで終了するまで戻らない。
// path が空なら ROM を選ぶ画面から始め、ROM のファイルならそれを、フォルダならフォルダで起動する。
// path を開けないときは、ウィンドウを開く前に失敗する。
func runWindow(st emulator.Storage, path string, wo windowOptions, logger *slog.Logger) error {
	mo := machine.Options{SampleRate: desktop.SampleRate, Now: desktop.SystemClock{}.Now}
	if wo.disableSound {
		mo.SampleRate = 0
	}
	ao := emulator.AppOptions{Machine: mo, Controls: desktop.Controls, DefaultBindings: desktop.DefaultBindings(), InputNames: desktop.InputNames(), Keys: desktop.MenuShortcutKeys(), Clock: desktop.SystemClock{}, Video: ffmpeg.Encoder{},
		Cables: cable.Network{Addr: wo.cableAddr}, ROMChooser: dialog.ROMChooser{}, Folders: desktop.FileManager{}, Display: wo.settings.display, InfoPanelAlways: wo.mcpAddr != "", AlwaysRecord: wo.settings.always, LoadScriptProgram: lua.LoadProgram}
	// 設定のフォルダやホームが分からなくても遊べるように、ログに出して続ける
	if configPath, err := storage.ConfigPath(); err != nil {
		logger.Warn("failed to get config path, recent roms and rom folder are not remembered", slog.Any("error", err))
	} else {
		ao.ConfigPath = configPath
	}
	if dir, err := storage.AlwaysRecordDir(); err != nil {
		logger.Warn("failed to get cache dir, always recording is not available", slog.Any("error", err))
	} else {
		ao.AlwaysRecordDir = dir
	}
	ao.HomeDir = homeDir(logger)

	app := emulator.NewApp(newCatalog(), st, ao)
	if path != "" {
		abs, err := filepath.Abs(path)
		if err != nil {
			return fmt.Errorf("failed to get absolute path; path: %v: %w", path, err)
		}
		if err := app.OpenPath(abs); err != nil {
			return fmt.Errorf("failed to start window, path cannot be opened; path: %v: %w", path, err)
		}
	}
	if wo.plugCable {
		if err := app.PlugCable(); err != nil {
			return fmt.Errorf("failed to start window, link cable needs a ROM of a console that supports it; path: %v: %w", path, err)
		}
	}
	if err := app.TakeError(); err != nil {
		logger.Warn("failed to prepare window", slog.Any("error", err))
	}
	if wo.mcpAddr != "" {
		stop, err := startMCP(wo.mcpAddr, app.Remote(), logger)
		if err != nil {
			return fmt.Errorf("failed to start window: %w", err)
		}
		defer stop()
	}

	// MCP のサーバーを立てるときは、AI の様子（操作しているか・押している入力・考えていること）を画面の下の情報パネルに出す
	opts := desktop.Options{Title: "game-emulator", DisableSound: wo.disableSound, AIPanel: wo.mcpAddr != "", Quit: quitSignal(logger)}
	if err := desktop.Run(app, opts); err != nil {
		return fmt.Errorf("failed to run window: %w", err)
	}
	return nil
}

// quitSignal は、終了のシグナル（Ctrl+C の SIGINT・kill の SIGTERM）を受けたら close されるチャネルを返す。
// 自分では終わらせない。desktop.Options.Quit に渡し、ウィンドウを閉じたときと同じように .sav を書き、録画を保存してから終わる。
// 1 度受けたら stop でシグナルの扱いを Go の既定（受けたらすぐプロセスを終える）に戻すので、保存が終わらないときは、
// もう 1 度送ればすぐに終わる。
func quitSignal(logger *slog.Logger) <-chan struct{} {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	go func() {
		<-ctx.Done()
		stop()
		logger.Info("quit signal received, exiting after saving battery and recording")
	}()
	return ctx.Done()
}

// homeDir は「ROM を選ぶ...」で最初に開くフォルダ（ほかに手がかりが無いとき）を返す。ホームが分からなければ今いるフォルダにする。
func homeDir(logger *slog.Logger) string {
	home, err := os.UserHomeDir()
	if err == nil {
		return home
	}
	logger.Warn("failed to get home dir, current dir is used", slog.Any("error", err))
	wd, err := filepath.Abs(".")
	if err == nil {
		return wd
	}
	logger.Warn("failed to get current dir", slog.Any("error", err))
	return string(filepath.Separator)
}
