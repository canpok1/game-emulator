package gb

import (
	"encoding/binary"
	"slices"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// 通信ケーブルでつないだ 2 台のシリアル転送。仕様: docs/spec/gb/memory-map.md の「シリアル転送」
//
// 2 台は、ケーブルを差した瞬間を 0 とする時刻（ドット）をそろえて進む。どちらも次の時刻（同期点）に着いたら、相手に linkMessage を 1 つ送り、
// 相手のものを受け取ってから先へ進む。相手のものが届いていなければ、RunFrame は途中で返る（machine.Output.Waiting）。
//   - linkInterval ごとの区切り
//   - どちらかの転送が終わる時刻。ここで 2 台の SB を入れ替える
//
// 転送は始めてから linkInterval より長くかかる（startLinkTransfer がそうする）ので、始めたことを次の同期点で知らせれば、相手が終わる時刻を
// 通り過ぎていることはない。2 台とも同じ同期点を同じ順に通るので、処理の速さや通信の遅れによらず、結果は毎回同じになる。
//
// ケーブルを差した瞬間に 2 台の画面の描き始めがそろうと、VBlank ごとに通信するゲームが、いつも同時に話しかけ合ってつながらないことがある。
// そこで、片方（machine.Link の Second）を半フレームずらす（setLink）。実機では、2 台の電源を入れた時刻が違うのでそろわない。
//
// 同期点は CPU の命令の合間に見るので、割り込みは最大で 1 命令ぶん（GBC の VRAM への DMA の途中では、それが終わるまで）遅れる。

// linkInterval は 2 台の時刻をそろえる間隔（ドット）。遅いクロックの転送のいちばん短い長さ（GBC の CPU の倍速モードで、7 ビットぶんの 1792 ドットと、
// 最初のビットまでの端数）を越えないようにして、遅いクロックの転送の長さを変えないようにする。
const linkInterval = 1792

// linkState は差している通信ケーブルの様子。
type linkState struct {
	port machine.Link
	// base は、いまのフレームの初めの時刻（ドット）。bus.linkNow を見る
	base int64
	// boundary は次の linkInterval ごとの区切りの時刻
	boundary int64
	// ends は、2 台が知らせ合った、転送が終わる時刻（これから来るもの）
	ends []int64
	// end は自分が内部クロックでしている転送が終わる時刻。0 ならしていない。相手にはまだ知らせていないことがある（endSent）
	end     int64
	endSent bool
	// bit は自分がしている転送の 1 ビットの長さ（ドット）、last は最後のビットを送る時刻。end と違い、引き延ばす前の実機の長さで数える
	bit  int64
	last int64
	// since は、最後に SC に書いた時刻。外部クロックで待っているなら、待ち始めた時刻
	since int64
	// sent は、いまの同期点で送ったもの。nil ならまだ送っていない。送ってから相手のものが届くまで CPU は進まないので、シリアルの状態は送ったときのまま
	sent *linkMessage
}

// linkMessage は同期点で相手に知らせるもの。
type linkMessage struct {
	at    int64 // 同期点の時刻。2 台で同じになるはずなので、違えばつなぎ方がおかしい
	mode  linkMode
	sb    byte
	done  bool  // この同期点で、自分が内部クロックでしていた転送が終わる
	end   int64 // 新しく始めた転送が終わる時刻。0 なら無い
	bit   int64 // 自分が内部クロックでしている転送の、1 ビットの長さ（linkState.bit）
	last  int64 // その転送の最後のビットを送る時刻（linkState.last）
	since int64 // 外部クロックで待ち始めた時刻
	count byte  // 外部クロックで、もう送ったビット数
}

// linkMode はシリアル転送で何をしているか。
type linkMode byte

const (
	linkIdle     linkMode = iota // 転送していない
	linkExternal                 // 相手のクロックを待っている
	linkInternal                 // 自分でクロックを出している
)

// linkMessageSize は linkMessage をバイト列にしたときの長さ。
const linkMessageSize = 44

// encode は m を相手に送るバイト列にする。
func (m *linkMessage) encode() []byte {
	b := make([]byte, 0, linkMessageSize)
	b = binary.BigEndian.AppendUint64(b, uint64(m.at))
	done := byte(0)
	if m.done {
		done = 1
	}
	b = append(b, byte(m.mode), m.sb, done, m.count)
	b = binary.BigEndian.AppendUint64(b, uint64(m.end))
	b = binary.BigEndian.AppendUint64(b, uint64(m.bit))
	b = binary.BigEndian.AppendUint64(b, uint64(m.last))
	return binary.BigEndian.AppendUint64(b, uint64(m.since))
}

// decodeLinkMessage は相手から届いたバイト列を読む。形が違えば ok は false。
func decodeLinkMessage(b []byte) (m linkMessage, ok bool) {
	if len(b) != linkMessageSize {
		return linkMessage{}, false
	}
	m = linkMessage{
		at:    int64(binary.BigEndian.Uint64(b)),
		mode:  linkMode(b[8]),
		sb:    b[9],
		done:  b[10] != 0,
		count: b[11],
		end:   int64(binary.BigEndian.Uint64(b[12:])),
		bit:   int64(binary.BigEndian.Uint64(b[20:])),
		last:  int64(binary.BigEndian.Uint64(b[28:])),
		since: int64(binary.BigEndian.Uint64(b[36:])),
	}
	return m, m.count < serialBits && (!m.done || m.bit > 0)
}

// setLink は通信ケーブルを差す。nil なら抜く。転送の途中で差したら、その転送を初めからやり直す。
// 途中で抜いたら、内部クロックの転送は相手がいないものとして続ける（受け取るビットは 1）。
func (b *bus) setLink(port machine.Link) {
	b.catchUp()
	b.changed()
	b.serial.count = 0
	b.serial.linked = port != nil
	if port == nil {
		b.link = nil
		return
	}
	b.link = &linkState{port: port, base: -int64(b.frameDots), boundary: linkInterval}
	if port.Second() {
		// 時刻 0 までの半フレームは、相手とそろえずに進む
		b.link.base -= dotsPerFrame / 2
	}
	b.startLinkTransfer()
}

// linkNow はいまの時刻（通信ケーブルを差してからのドット数）を返す。
func (b *bus) linkNow() int64 {
	return b.link.base + int64(b.frameDots+b.deferred*b.dotsPerCycle())
}

// next は次の同期点の時刻を返す。
func (l *linkState) next() int64 {
	at := l.boundary
	for _, end := range l.ends {
		at = min(at, end)
	}
	return at
}

// cyclesToLinkSync は、次の同期点に着くまでの M サイクル数を返す。
func (b *bus) cyclesToLinkSync() int {
	per := int64(b.dotsPerCycle())
	return int(max(0, (b.link.next()-b.linkNow()+per-1)/per))
}

// startLinkTransfer は、SC が書かれたときに、内部クロックの転送なら終わる時刻を決める。そうでなければ、していた転送をやめる。
//
// 時刻 0 より前（半フレームずらしたとき）に始めた転送も、相手に知らせられるように、最初の同期点より後に終わらせる。
//
// 終わるのは、内部クロックが 8 回低くなったとき（serial.clock と同じ）。ただし linkInterval より早くは終わらせない。GBC の速いクロックは 1 バイトが
// 64〜128 ドットなので実機より遅くなるが、1 バイトごとに 2 台の時刻をそろえるより軽く、ゲームは終わったことを割り込みか SC で知るので困らない。
func (b *bus) startLinkTransfer() {
	l, s := b.link, &b.serial
	now := b.linkNow()
	l.end, l.endSent, l.since = 0, false, now
	if s.sc&(scTransfer|scInternal) != scTransfer|scInternal {
		return
	}
	half := 1 << (s.clockBit() + 1) // 内部クロックが入れ替わる間隔（M サイクル）
	cycles := cyclesToFall(b.timer.counter, s.clockBit()) + (serialBits-1)*2*half
	if !s.clockHigh {
		cycles += half
	}
	l.bit = int64(2 * half * b.dotsPerCycle())
	l.last = now + int64(cycles*b.dotsPerCycle())
	l.end = max(l.last, now+linkInterval+1, linkInterval+1)
}

// linkMode はシリアル転送で何をしているかを返す。
func (s *serial) linkMode() linkMode {
	switch {
	case s.sc&scTransfer == 0:
		return linkIdle
	case s.sc&scInternal == 0:
		return linkExternal
	default:
		return linkInternal
	}
}

// syncLink は、着いている同期点があれば相手とやり取りする。相手のものがまだ届いていなければ false を返す（CPU を進めてはいけない）。
// やり取りに失敗したら、ケーブルを抜いて true を返す。
func (b *bus) syncLink() bool {
	for b.link != nil && b.linkNow() >= b.link.next() {
		l := b.link
		if l.sent == nil {
			at := l.next()
			m := &linkMessage{at: at, mode: b.serial.linkMode(), sb: b.serial.sb, done: l.end == at, bit: l.bit, last: l.last, since: l.since, count: byte(b.serial.count)}
			if !l.endSent {
				m.end = l.end
			}
			if err := l.port.Send(m.encode()); err != nil {
				b.setLink(nil)
				return true
			}
			l.sent, l.endSent = m, true
		}
		data, ok, err := l.port.Receive()
		if err != nil {
			b.setLink(nil)
			return true
		}
		if !ok {
			return false
		}
		peer, ok := decodeLinkMessage(data)
		if !ok || peer.at != l.sent.at {
			b.setLink(nil)
			return true
		}
		b.exchange(*l.sent, peer)
	}
	return true
}

// exchange は 1 つの同期点を済ませる。own は自分が送ったもの、peer は相手から届いたもの。
//
// 転送が終わったら、送ったビットだけ SB を入れ替える（shiftedBits）。内部クロックの側が受け取るビットは、相手が転送していないあいだは 0、
// 相手も内部クロックなら 1（待っていない相手の扱いは Pan Docs に無いので、SameBoy の Core/gb.c に合わせた）。
func (b *bus) exchange(own, peer linkMessage) {
	l := b.link
	l.sent = nil
	l.ends = slices.DeleteFunc(l.ends, func(end int64) bool { return end <= own.at })
	for _, end := range []int64{own.end, peer.end} {
		if end != 0 {
			l.ends = append(l.ends, end)
		}
	}
	if own.at == l.boundary {
		l.boundary += linkInterval
	}
	switch {
	case own.done:
		l.end = 0
		if peer.mode == linkInternal {
			b.finishLinkTransfer(0xFF)
			return
		}
		skipped, n := shiftedBits(own, peer)
		// 初めの skipped ビットは 0、続く n ビットは相手の SB の上から n ビット、残り（相手がもう 1 バイト送り終えたあと）は 0
		b.finishLinkTransfer(bitsAt(peer.sb, 0, n) << (serialBits - skipped - n))
	case peer.done:
		skipped, n := shiftedBits(peer, own)
		if n == 0 {
			return
		}
		s := &b.serial
		v := s.sb<<n | bitsAt(peer.sb, skipped, n)
		if s.count+n == serialBits {
			b.finishLinkTransfer(v)
			return
		}
		// 転送の途中から待ち始めたので、まだ 1 バイトに足りない。残りは次の転送で送る
		b.catchUp()
		b.changed()
		s.sb = v
		s.count += n
	}
}

// shiftedBits は、master が内部クロックでした転送のあいだに、外部クロックの slave が何ビット送ったかを n に返す。
// skipped は、slave がまだ待っていなくて送らなかった、転送の初めのビット数。slave が外部クロックで待っていなければ n は 0。
// master の途中でのやめ直しや、slave が途中で SB に書いたことは見ない（終わったときの様子で決める）。
func shiftedBits(master, slave linkMessage) (skipped, n int) {
	if slave.mode != linkExternal {
		return 0, 0
	}
	// 1 ビット送るのは、last から bit ずつさかのぼった時刻。待ち始めたあとのものを数える（last より後に待ち始めたら 0）。
	// たとえば最後の 3 回のクロックの前に待ち始めたら、heard は 3 で、初めの 5 ビットは送っていない
	heard := int(min(serialBits, max(0, master.last-slave.since+master.bit-1)/master.bit))
	return serialBits - heard, min(heard, serialBits-int(slave.count))
}

// bitsAt は、v を上のビットから送るときの、from 番目から n 個のビットを下に詰めて返す。
func bitsAt(v byte, from, n int) byte {
	return v << from >> (serialBits - n)
}

// finishLinkTransfer は、v を受け取って転送を終える。
func (b *bus) finishLinkTransfer(v byte) {
	b.catchUp()
	b.changed()
	b.serial.finish(v)
}
