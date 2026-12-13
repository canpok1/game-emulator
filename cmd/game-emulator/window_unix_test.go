//go:build unix

package main

import (
	"log/slog"
	"syscall"
	"testing"
	"time"
)

// 自分のプロセスにシグナルを送るので、ほかのテストと並べて動かさない。サブテストも順に動かし、前のケースの stop の
// あとで次のケースが改めてシグナルを受けるようにする。Windows はシグナルを送れないので確かめない。
func TestQuitSignal(t *testing.T) { //nolint:paralleltest // プロセス全体のシグナルを扱う
	tests := []struct {
		name string
		sig  syscall.Signal
	}{
		{name: "when SIGTERM is received, close channel", sig: syscall.SIGTERM},
		{name: "when SIGINT is received, close channel", sig: syscall.SIGINT},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			quit := quitSignal(slog.New(slog.DiscardHandler))
			select {
			case <-quit:
				t.Fatalf("wrong quit state before signal\nwant:%v\ngot :%v", "open", "closed")
			default:
			}
			if err := syscall.Kill(syscall.Getpid(), tt.sig); err != nil {
				t.Fatalf("failed to send signal: %v", err)
			}
			select {
			case <-quit:
			case <-time.After(5 * time.Second):
				t.Fatalf("wrong quit state after signal\nwant:%v\ngot :%v", "closed", "open (5s)")
			}
		})
	}
}
