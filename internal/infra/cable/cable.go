// Package cable は、2 つのエミュレータを通信ケーブルでつなぐ代わりに、同じ PC の中の TCP でつなぐ（emulator.CableNetwork の実装）。
package cable

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
)

const (
	// retryInterval は、相手につなげず、待ち受けることもできなかったときに、やり直すまでの長さ。
	retryInterval = 50 * time.Millisecond
	// helloTimeout は、つながってから hello を受け取るまで待つ長さ。
	helloTimeout = 5 * time.Second
	// receiveWait は、Receive が相手のメッセージを待つ長さ。ウィンドウ版の 1 ティック（約 16.7 ミリ秒）の中で呼ばれるので、
	// 画面と操作が重くならず、2 台のティックの時機がずれていても待っているあいだに重なる長さにする。
	receiveWait = 10 * time.Millisecond
	// idleReceiveWait は、前の Receive で届かなかったあと（相手がメニューを開いて止めているなど）に待つ長さ。
	// 届けば、次からまた receiveWait 待つ。
	idleReceiveWait = time.Millisecond
	// maxMessageSize は 1 つのメッセージの長さ（バイト）の上限。長さは 1 バイトで送る。
	maxMessageSize = 255
	// inboxSize は、受け取ってまだ使っていないメッセージをためておく数。2 台は 1 つずつ送り合うので、ほとんどたまらない。
	inboxSize = 64
)

// errMessageSize は長すぎるメッセージを送ろうとしたときのエラー。
var errMessageSize = errors.New("message is too long")

// Network は Addr（localhost:8770 など）で相手とつなぐ。2 つのエミュレータが同じ Addr を使う。
type Network struct {
	Addr string
}

var _ emulator.CableNetwork = Network{}

// Connect は相手とつながるまで待つ。相手が先に待ち受けていればそこへつなぎ、いなければ自分が待ち受ける
// （どちらが先に差しても、同じ操作でつながるように）。
func (n Network) Connect(ctx context.Context, hello string) (emulator.CableConn, error) {
	for {
		c, err := (&net.Dialer{}).DialContext(ctx, "tcp", n.Addr)
		second := err == nil
		if err != nil {
			c, err = n.accept(ctx)
		}
		if err == nil {
			return newConn(ctx, c, hello, second)
		}
		// 相手が同時に待ち受け始めて、アドレスが使われているときもここに来る。少し待って、つなぐところからやり直す
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("failed to connect cable; addr: %v: %w", n.Addr, ctx.Err())
		case <-time.After(retryInterval):
		}
	}
}

// accept は待ち受けて、最初につないできた相手を返す。
func (n Network) accept(ctx context.Context) (net.Conn, error) {
	ln, err := (&net.ListenConfig{}).Listen(ctx, "tcp", n.Addr)
	if err != nil {
		return nil, fmt.Errorf("failed to listen for cable; addr: %v: %w", n.Addr, err)
	}
	defer func() { _ = ln.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	c, err := ln.Accept()
	if err != nil {
		return nil, fmt.Errorf("failed to accept cable; addr: %v: %w", n.Addr, err)
	}
	return c, nil
}

// conn は相手とつながったケーブル。メッセージは「長さ 1 バイト＋中身」で送る。
type conn struct {
	c      net.Conn
	second bool        // 待ち受けていた相手へつないだ側か
	inbox  chan []byte // 受け取ったメッセージ。読めなくなったら閉じる
	idle   bool        // 前の Receive で届かなかった

	mu  sync.Mutex
	err error // やり取りができなくなった理由
}

// newConn は hello を送り合って確かめ、c からの読み取りを始める。失敗したら c を閉じる。
func newConn(ctx context.Context, c net.Conn, hello string, second bool) (emulator.CableConn, error) {
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	r := bufio.NewReader(c)
	err := exchangeHello(c, r, hello)
	if !stop() && err == nil { // stop が false なら、待つのをやめて c をもう閉じている
		err = fmt.Errorf("failed to connect cable: %w", ctx.Err())
	}
	if err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("failed to exchange cable hello; peer: %v: %w", c.RemoteAddr(), err)
	}
	cn := &conn{c: c, second: second, inbox: make(chan []byte, inboxSize)}
	go cn.read(r)
	return cn, nil
}

func exchangeHello(c net.Conn, r *bufio.Reader, hello string) error {
	if err := c.SetDeadline(time.Now().Add(helloTimeout)); err != nil {
		return fmt.Errorf("failed to set cable deadline: %w", err)
	}
	if err := writeMessage(c, []byte(hello)); err != nil {
		return err
	}
	got, err := readMessage(r)
	if err != nil {
		return err
	}
	if string(got) != hello {
		return fmt.Errorf("failed to connect cable; want: %q, got: %q: %w", hello, got, emulator.ErrCableMismatch)
	}
	if err := c.SetDeadline(time.Time{}); err != nil {
		return fmt.Errorf("failed to clear cable deadline: %w", err)
	}
	return nil
}

func writeMessage(w io.Writer, msg []byte) error {
	if len(msg) > maxMessageSize {
		return fmt.Errorf("failed to send cable message; size: %v, max: %v: %w", len(msg), maxMessageSize, errMessageSize)
	}
	if _, err := w.Write(append([]byte{byte(len(msg))}, msg...)); err != nil {
		return fmt.Errorf("failed to send cable message: %w", err)
	}
	return nil
}

func readMessage(r io.Reader) ([]byte, error) {
	var size uint8
	if err := binary.Read(r, binary.BigEndian, &size); err != nil {
		return nil, fmt.Errorf("failed to receive cable message: %w", err)
	}
	msg := make([]byte, size)
	if _, err := io.ReadFull(r, msg); err != nil {
		return nil, fmt.Errorf("failed to receive cable message: %w", err)
	}
	return msg, nil
}

// read は読めなくなるまで、相手からのメッセージを inbox に入れる。
func (c *conn) read(r *bufio.Reader) {
	defer close(c.inbox)
	for {
		msg, err := readMessage(r)
		if err != nil {
			c.fail(err)
			return
		}
		c.inbox <- msg
	}
}

// fail は、やり取りができなくなった最初の理由を覚える。
func (c *conn) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err == nil {
		c.err = err
	}
}

// Err は、やり取りができなくなっていれば、その理由を返す。
func (c *conn) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.err
}

// Send はメッセージを相手に送る。
func (c *conn) Send(msg []byte) error {
	if err := writeMessage(c.c, msg); err != nil {
		c.fail(err)
		return err
	}
	return nil
}

// Receive は相手からの次のメッセージを受け取る。届いていなければ少し待つ。相手が抜いたあとも、届いていたぶんは先に返す。
func (c *conn) Receive() ([]byte, bool, error) {
	select {
	case msg, ok := <-c.inbox:
		return c.received(msg, ok)
	default:
	}
	wait := receiveWait
	if c.idle {
		wait = idleReceiveWait
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case msg, ok := <-c.inbox:
		return c.received(msg, ok)
	case <-timer.C:
		c.idle = true
		return nil, false, nil
	}
}

func (c *conn) received(msg []byte, ok bool) ([]byte, bool, error) {
	if !ok {
		return nil, false, c.Err()
	}
	c.idle = false
	return msg, true, nil
}

// Second は、待ち受けていた相手へつないだ側か（2 台のうちあとから差したほう）を返す。
func (c *conn) Second() bool {
	return c.second
}

// Close はつながりを切る。
func (c *conn) Close() error {
	c.fail(net.ErrClosed)
	if err := c.c.Close(); err != nil {
		return fmt.Errorf("failed to close cable: %w", err)
	}
	return nil
}
