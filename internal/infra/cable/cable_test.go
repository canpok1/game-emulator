package cable

import (
	"context"
	"errors"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

// freeAddr は、いま使われていない自分の PC の中のアドレスを返す。
func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("failed to listen: %v", err)
	}
	defer func() { _ = ln.Close() }()
	return ln.Addr().String()
}

type result struct {
	conn emulator.CableConn
	err  error
}

// connectBoth は 2 つを同時につなぐ。
func connectBoth(t *testing.T, helloA, helloB string) (a, b result) {
	t.Helper()
	n := Network{Addr: freeAddr(t)}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	ch := make(chan result, 1)
	go func() {
		c, err := n.Connect(ctx, helloB)
		ch <- result{c, err}
	}()
	c, err := n.Connect(ctx, helloA)
	a, b = result{c, err}, <-ch
	t.Cleanup(func() {
		for _, r := range []result{a, b} {
			if r.conn != nil {
				_ = r.conn.Close()
			}
		}
	})
	return a, b
}

// receive は届くまで受け取り直す。
func receive(c emulator.CableConn) ([]byte, error) {
	for {
		if msg, ok, err := c.Receive(); ok || err != nil {
			return msg, err
		}
	}
}

func TestConnect(t *testing.T) {
	t.Parallel()

	a, b := connectBoth(t, "hello", "hello")
	if a.err != nil || b.err != nil {
		t.Fatalf("failed to connect: %v, %v", a.err, b.err)
	}
	if a.conn.Second() == b.conn.Second() {
		t.Errorf("wrong second\nwant:only one is true\ngot :%v, %v", a.conn.Second(), b.conn.Second())
	}
	// 届いた順に、両方向でやり取りできる
	for _, dir := range [][2]emulator.CableConn{{a.conn, b.conn}, {b.conn, a.conn}} {
		want := [][]byte{{1, 2, 3}, {}, {4}}
		for _, msg := range want {
			if err := dir[0].Send(msg); err != nil {
				t.Fatalf("failed to send: %v", err)
			}
		}
		for _, w := range want {
			got, err := receive(dir[1])
			if err != nil || !slices.Equal(got, w) {
				t.Errorf("wrong message\nwant:%v\ngot :%v, %v", w, got, err)
			}
		}
	}
	if _, ok, err := a.conn.Receive(); ok || err != nil {
		t.Errorf("wrong result without message\nwant:false, no error\ngot :%v, %v", ok, err)
	}
	if err := a.conn.Send(make([]byte, maxMessageSize+1)); !errors.Is(err, errMessageSize) {
		t.Errorf("wrong error of too long message\nwant:%v\ngot :%v", errMessageSize, err)
	}
}

func TestConnectMismatch(t *testing.T) {
	t.Parallel()

	a, b := connectBoth(t, "v1", "v2")
	for _, r := range []result{a, b} {
		if !errors.Is(r.err, emulator.ErrCableMismatch) {
			t.Errorf("wrong error\nwant:%v\ngot :%v", emulator.ErrCableMismatch, r.err)
		}
	}
}

func TestConnectCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := (Network{Addr: freeAddr(t)}).Connect(ctx, "hello"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("wrong error\nwant:%v\ngot :%v", context.DeadlineExceeded, err)
	}
}

func TestClose(t *testing.T) {
	t.Parallel()

	a, b := connectBoth(t, "hello", "hello")
	if a.err != nil || b.err != nil {
		t.Fatalf("failed to connect: %v, %v", a.err, b.err)
	}
	if err := a.conn.Send([]byte{1}); err != nil {
		t.Fatalf("failed to send: %v", err)
	}
	if err := a.conn.Close(); err != nil {
		t.Fatalf("failed to close: %v", err)
	}
	// 抜く前に届いていたものは受け取れ、そのあとはエラーになる
	if got, err := receive(b.conn); err != nil || !slices.Equal(got, []byte{1}) {
		t.Errorf("wrong message before closing\nwant:[1]\ngot :%v, %v", got, err)
	}
	if _, err := receive(b.conn); err == nil {
		t.Error("wrong error after peer closed\nwant:error\ngot :nil")
	}
	if b.conn.Err() == nil || a.conn.Err() == nil {
		t.Errorf("wrong Err after closing\nwant:errors\ngot :%v, %v", a.conn.Err(), b.conn.Err())
	}
}
