//go:build unix

package main

import (
	"log/slog"
	"syscall"
	"testing"
	"time"
)

// 自分のプロセスにシグナルを送るので、ほかのテストと並べて動かさない。Windows はシグナルを送れないので確かめない。
func TestQuitOnSignal(t *testing.T) { //nolint:paralleltest // プロセス全体のシグナルを扱う
	tests := []struct {
		name string
		sig  syscall.Signal
	}{
		{name: "when SIGTERM is received, close channel", sig: syscall.SIGTERM},
		{name: "when SIGINT is received, close channel", sig: syscall.SIGINT},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			quit := quitOnSignal(slog.New(slog.DiscardHandler))
			select {
			case <-quit:
				t.Fatal("quit is closed before signal")
			default:
			}
			if err := syscall.Kill(syscall.Getpid(), tt.sig); err != nil {
				t.Fatalf("failed to send signal: %v", err)
			}
			select {
			case <-quit:
			case <-time.After(5 * time.Second):
				t.Fatal("quit is not closed after signal")
			}
		})
	}
}
