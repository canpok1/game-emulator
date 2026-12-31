package emulator

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// CableNetwork は、通信ケーブルで別のエミュレータとつなぐ（ポート）。
type CableNetwork interface {
	// Connect は相手とつながるまで待ち、つながったケーブルを返す。相手とは hello を送り合い、違えば ErrCableMismatch を返す。
	// ctx を終わらせると、待つのをやめてエラーを返す。ゲームループとは別の goroutine で呼ぶ。
	Connect(ctx context.Context, hello string) (CableConn, error)
}

// CableConn は相手とつながった通信ケーブル。
type CableConn interface {
	machine.Link
	// Close は通信ケーブルを抜く。相手の Send・Receive はエラーになる。
	Close() error
	// Err は、相手とのやり取りができなくなっていれば、その理由を返す。
	Err() error
}

// ErrCableMismatch は、つなごうとした相手がつなげないもの（別の種類のハードや、版の違うエミュレータ）だったときのエラー。
var ErrCableMismatch = errors.New("cable peer is not compatible")

// errCableUnsupported は、開いている ROM のハードが通信ケーブルに対応していないときのエラー。
var errCableUnsupported = errors.New("link cable is not supported")

// errCableBroken は、相手から届いたものがおかしい（形が違う・時刻が食い違う）ので、ハードがケーブルを抜いたときのエラー。
var errCableBroken = errors.New("machine unplugged link cable, message from peer is broken")

// errStateLinked は、通信ケーブルでつながっているあいだにステートを保存・読み込もうとしたときのエラー。
// 片方だけ前の状態に戻ると、2 台の時刻も中身も食い違うため（つながっているあいだはフレームの途中で止まることもあり、保存もできない）。
var errStateLinked = errors.New("state is not available while link cable is connected, unplug it first")

// cableVersion は通信ケーブルのやり取りの版。2 台の時刻のそろえ方や、ハードのメッセージの形を変えたら上げる（違う版とはつながない）。
const cableVersion = 1

// cableHello は、つなぐときに相手と同じかを確かめる文。
func cableHello(system machine.System) string {
	return fmt.Sprintf("game-emulator link cable v%d %v", cableVersion, system)
}

// 通信の相手を待っているとみなす長さ。
const (
	// cableWaitingAfter を過ぎたら、待っていることを画面に出す。
	cableWaitingAfter = time.Second
	// cableStuckAfter を過ぎたら、AI がボタンを押し終えるのやスクリプトの終わりを待つのをやめさせる（Remote.waitFrames・WaitScript）。
	// 1 つの AI が 2 台を順に操作しているときに、止めたままのもう 1 台を待ち続けないため。
	cableStuckAfter = 5 * time.Second
)

// CableStatus は通信ケーブルの様子。
type CableStatus int

// 通信ケーブルの様子。
const (
	// CableUnplugged は差していない。
	CableUnplugged CableStatus = iota
	// CableWaiting は差したが、相手がまだ差していない。
	CableWaiting
	// CableConnected は相手とつながっている。
	CableConnected
)

// label はメニューに出す文言。
func (s CableStatus) label() string {
	switch s {
	case CableWaiting:
		return "相手が差すのを待っています"
	case CableConnected:
		return "つながっています"
	default:
		return ""
	}
}

// cable は差している通信ケーブル。
type cable struct {
	cancel context.CancelFunc // つながるのを待つのをやめる
	result chan cableResult   // つながったか失敗したら 1 つ入る
	conn   CableConn          // つながった相手。nil ならまだつながっていない
	// stalledAt は、相手を待ってフレームを終えられなくなった時刻。ゼロなら待っていない
	stalledAt time.Time
}

// cableResult は相手とつなごうとした結果。
type cableResult struct {
	conn CableConn
	err  error
}

// canPlugCable は、開いている ROM のハードに通信ケーブルを差せるかを返す。
func (a *App) canPlugCable() bool {
	if a.session == nil || a.opts.Cables == nil {
		return false
	}
	_, ok := a.session.Machine().(machine.Linker)
	return ok
}

// PlugCable は通信ケーブルを差し、相手が差すのを待ち始める。つながるのは UpdateCable が見る。もう差していれば何もしない。
func (a *App) PlugCable() error {
	if !a.canPlugCable() {
		return fmt.Errorf("failed to plug link cable: %w", errCableUnsupported)
	}
	if a.cable != nil {
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	c := &cable{cancel: cancel, result: make(chan cableResult, 1)}
	a.cable = c
	hello := cableHello(a.session.Machine().Info().System)
	go func() {
		conn, err := a.opts.Cables.Connect(ctx, hello)
		c.result <- cableResult{conn: conn, err: err}
	}()
	return nil
}

// unplugCable は通信ケーブルを抜く。差していなければ何もしない。
func (a *App) unplugCable() {
	c := a.cable
	if c == nil {
		return
	}
	a.cable = nil
	c.cancel()
	if c.conn == nil {
		// 待つのをやめるのと同時につながっていたら、使わずに抜く
		go func() {
			if r := <-c.result; r.conn != nil {
				_ = r.conn.Close()
			}
		}()
		return
	}
	a.session.Machine().(machine.Linker).SetLink(nil)
	if err := c.conn.Close(); err != nil {
		a.addErr(fmt.Errorf("failed to unplug link cable: %w", err))
	}
	a.tell("通信ケーブルを抜きました")
}

// UpdateCable は、相手とつながったか、相手がいなくなったかを見て、ハードにケーブルを差す・抜く。インフラ層が毎ティック呼ぶ。
func (a *App) UpdateCable() {
	c := a.cable
	if c == nil {
		return
	}
	if !a.Running() {
		// メニューで止めていた長さを、戻ってから相手を待った長さに数えない
		c.stalledAt = time.Time{}
	}
	if c.conn != nil {
		err := c.conn.Err()
		if err == nil && !a.session.Machine().(machine.Linker).Linked() {
			err = errCableBroken
		}
		if err != nil {
			a.unplugCable()
			a.tell("相手の通信ケーブルが抜けました")
			a.addErr(fmt.Errorf("failed to keep link cable: %w", err))
		}
		return
	}
	select {
	case r := <-c.result:
		if r.err != nil {
			a.cable = nil
			c.cancel()
			if errors.Is(r.err, ErrCableMismatch) {
				a.tell("通信ケーブルをつなげません: 相手のハードかエミュレータの版が違います")
			} else {
				a.tell("通信ケーブルをつなげません")
			}
			a.addErr(fmt.Errorf("failed to connect link cable: %w", r.err))
			return
		}
		c.conn = r.conn
		a.session.Machine().(machine.Linker).SetLink(r.conn)
		a.tell("通信ケーブルがつながりました")
	default:
	}
}

// Cable は通信ケーブルの様子を返す。
func (a *App) Cable() CableStatus {
	switch {
	case a.cable == nil:
		return CableUnplugged
	case a.cable.conn == nil:
		return CableWaiting
	default:
		return CableConnected
	}
}

// noteCableStep は、Step が通信の相手を待ってフレームの途中で返ったか（waiting）を覚える。
func (a *App) noteCableStep(waiting bool) {
	if a.cable == nil {
		return
	}
	switch {
	case !waiting:
		a.cable.stalledAt = time.Time{}
	case a.cable.stalledAt.IsZero():
		a.cable.stalledAt = a.remote.now()
	}
}

// cableStalledFor は、通信の相手を待ってゲームが進んでいない長さを返す。メニューで自分が止めているあいだは数えない。
func (a *App) cableStalledFor() time.Duration {
	if a.cable == nil || a.cable.stalledAt.IsZero() || !a.Running() {
		return 0
	}
	return a.remote.now().Sub(a.cable.stalledAt)
}

// CableStalled は、通信の相手（メニューを開いて止めているなど）を待ってゲームが止まっていることを、画面に出すかを返す。
func (a *App) CableStalled() bool {
	return a.cableStalledFor() >= cableWaitingAfter
}

// cableStuck は、通信の相手を長く待っているかを返す。
func (a *App) cableStuck() bool {
	return a.cableStalledFor() >= cableStuckAfter
}

// plugCableAction は「通信ケーブルを差す」の動作。相手も差すまでゲームを進められるように、メニューを閉じる。
func (a *App) plugCableAction() {
	if err := a.PlugCable(); err != nil {
		a.message = "通信ケーブルを差せません"
		a.addErr(err)
		return
	}
	a.menu.close()
	a.tell("通信ケーブルを差しました。相手が差すのを待っています")
}

// unplugCableAction は「通信ケーブルを抜く」の動作。
func (a *App) unplugCableAction() {
	a.unplugCable()
	a.menu.close()
}
