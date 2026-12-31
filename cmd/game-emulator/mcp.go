package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/infra/mcp"
)

// errLocalAddr は -mcp-listen-addr・-link-cable-addr に、自分の PC の中からしかつながらないアドレス（localhost・127.0.0.1・::1）以外が指定されたときのエラー。
var errLocalAddr = errors.New("address must be localhost")

// checkLocalAddr は addr が「ホスト:ポート」で、ホストが自分の PC の中からしかつながらないものかを確かめる。
func checkLocalAddr(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("failed to parse address; addr: %v: %w: %w", addr, errWindowArgs, err)
	}
	if host != "localhost" {
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			return fmt.Errorf("failed to check address; addr: %v: %w: %w", addr, errWindowArgs, errLocalAddr)
		}
	}
	return nil
}

// startMCP は addr で MCP のサーバーを立て、AI が r を通してウィンドウを操作できるようにする。止める関数を返す。
// ポートを使えないときは、ウィンドウを開く前に失敗する。
func startMCP(addr string, r *emulator.Remote, logger *slog.Logger) (stop func(), err error) {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("failed to listen for mcp; addr: %v: %w", addr, err)
	}
	r.Enable()
	srv := &http.Server{Handler: mcp.Handler(mcp.NewServer(r, version)), ReadHeaderTimeout: 10 * time.Second}
	logger.Info("mcp server started", slog.String("url", "http://"+ln.Addr().String()+"/"))
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Warn("mcp server stopped", slog.Any("error", err))
		}
	}()
	return func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			logger.Warn("failed to stop mcp server", slog.Any("error", err))
		}
	}, nil
}
