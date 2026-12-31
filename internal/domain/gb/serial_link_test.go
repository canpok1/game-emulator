package gb

import (
	"errors"
	"slices"
	"testing"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// errFakeLink は fakeLink が切れているときのエラー。
var errFakeLink = errors.New("fake link is closed")

// fakeLink はテスト用の通信ケーブルの片側。送ったものを相手の inbox に入れる。
type fakeLink struct {
	inbox  [][]byte
	peer   *fakeLink
	closed bool
	second bool
	sends  int // 送った回数
}

func newFakeLinks() (a, b *fakeLink) {
	a, b = &fakeLink{}, &fakeLink{second: true}
	a.peer, b.peer = b, a
	return a, b
}

func (l *fakeLink) Send(msg []byte) error {
	if l.closed || l.peer.closed {
		return errFakeLink
	}
	l.peer.inbox = append(l.peer.inbox, slices.Clone(msg))
	l.sends++
	return nil
}

func (l *fakeLink) Second() bool {
	return l.second
}

func (l *fakeLink) Receive() ([]byte, bool, error) {
	if len(l.inbox) == 0 {
		if l.closed || l.peer.closed {
			return nil, false, errFakeLink
		}
		return nil, false, nil
	}
	msg := l.inbox[0]
	l.inbox = l.inbox[1:]
	return msg, true, nil
}

const (
	linkTestCode   = 0x0150
	linkTestResult = 0xC100 // 受け取ったバイトを順に置く場所
)

// linkTestProgram は、SC に sc を書いて 1 バイトの転送を始めて終わりを待ち、受け取ったバイトを linkTestResult から順に置くのをくり返す
// プログラムを作る。送るバイトは first から 1 ずつ増やす。転送の前に delay × 4 M サイクルほど待つ。useHalt なら、終わりを HALT と割り込みで待つ。
func linkTestProgram(first, sc, delay byte, useHalt bool) []byte {
	code := []byte{
		0xF3,       // di
		0xAF,       // xor a
		0xE0, 0x0F, // ldh [IF], a
		0x3E, intSerial, // ld a, intSerial
		0xE0, 0xFF, // ldh [IE], a
		0x21, linkTestResult & 0xFF, linkTestResult >> 8, // ld hl, linkTestResult
		0x06, first, // ld b, first
	}
	loop := len(code)
	code = append(code,
		0x0E, delay, // ld c, delay
		0x0D,       // dec c
		0x20, 0xFD, // jr nz, -3
		0x78,       // ld a, b
		0x04,       // inc b
		0xE0, 0x01, // ldh [SB], a
		0x3E, sc, // ld a, sc
		0xE0, 0x02, // ldh [SC], a
	)
	if useHalt {
		code = append(code,
			0x76,       // halt（IME は 0 なので、割り込みの処理には飛ばずに続きへ進む）
			0x00,       // nop
			0xAF,       // xor a
			0xE0, 0x0F, // ldh [IF], a
		)
	} else {
		code = append(code,
			0xF0, 0x02, // ldh a, [SC]
			0x07,       // rlca
			0x38, 0xFB, // jr c, -5
		)
	}
	code = append(code,
		0xF0, 0x01, // ldh a, [SB]
		0x22, // ld [hl+], a
	)
	return append(code, 0x18, byte(loop-len(code)-2)) // jr loop
}

func newLinkTestGB(t *testing.T, code []byte, m model) *gb {
	t.Helper()

	var flag byte
	if m == modelCGB {
		flag = cgbFlagBit
	}
	rom := buildROM(t, 0x8000, 0, 0, flag)
	copy(rom[0x0100:], []byte{0xC3, linkTestCode & 0xFF, linkTestCode >> 8}) // jp linkTestCode
	copy(rom[linkTestCode:], code)
	rom[headerChecksum] = headerChecksumOf(rom)
	mc, err := Factory{}.New(rom, machine.Options{})
	if err != nil {
		t.Fatalf("failed to create GB: %v", err)
	}
	return mc.(*gb)
}

// runLinked は a と b を frames フレームずつ進める。片方が相手を待ったら、もう片方に代わる。
func runLinked(t *testing.T, a, b *gb, frames int) {
	t.Helper()

	left := [2]int{frames, frames}
	for i := 0; left[0] > 0 || left[1] > 0; i++ {
		if i > frames*1000 {
			t.Fatalf("machines do not progress; frames left: %v", left)
		}
		g := [2]*gb{a, b}[i%2]
		// 時刻をそろえる相手がまだ要るので、片方が進め終えてもう片方が待っているあいだは、進め終えたほうも続ける
		if out := g.RunFrame(machine.Input{}); !out.Waiting {
			left[i%2]--
		}
	}
}

// linkResults は g が受け取ったバイトを、はじめから n 個返す。
func linkResults(g *gb, n int) []byte {
	got := make([]byte, n)
	for i := range got {
		got[i] = g.bus.peek(linkTestResult + uint16(i))
	}
	return got
}

// countUp は first から 1 ずつ増える n 個のバイトを返す。
func countUp(first byte, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = first + byte(i)
	}
	return b
}

func TestLinkTransfer(t *testing.T) {
	t.Parallel()

	const n = 16 // 見るバイト数
	tests := []struct {
		name           string
		codeA, codeB   []byte
		modelA, modelB model
		wantA, wantB   []byte
	}{
		{
			name:  "when master and slave poll SC, exchange bytes in order",
			codeA: linkTestProgram(0x10, 0x81, 200, false), codeB: linkTestProgram(0x80, 0x80, 1, false),
			wantA: countUp(0x80, n), wantB: countUp(0x10, n),
		},
		{
			name:  "when both wait with HALT, exchange bytes in order",
			codeA: linkTestProgram(0x10, 0x81, 200, true), codeB: linkTestProgram(0x80, 0x80, 1, true),
			wantA: countUp(0x80, n), wantB: countUp(0x10, n),
		},
		{
			name:  "when GBC is linked with DMG, exchange bytes in order",
			codeA: linkTestProgram(0x10, 0x81, 200, false), codeB: linkTestProgram(0x80, 0x80, 1, false),
			modelA: modelCGB,
			wantA:  countUp(0x80, n), wantB: countUp(0x10, n),
		},
		{
			name:  "when GBC master uses fast clock, exchange bytes in order",
			codeA: linkTestProgram(0x10, 0x83, 200, false), codeB: linkTestProgram(0x80, 0x80, 1, false),
			modelA: modelCGB, modelB: modelCGB,
			wantA: countUp(0x80, n), wantB: countUp(0x10, n),
		},
		{
			name:  "when both use internal clock, both receive $FF",
			codeA: linkTestProgram(0x10, 0x81, 1, false), codeB: linkTestProgram(0x80, 0x81, 1, false),
			wantA: slices.Repeat([]byte{0xFF}, n), wantB: slices.Repeat([]byte{0xFF}, n),
		},
		{
			name:  "when slave does not start transfer, master receives $00",
			codeA: linkTestProgram(0x10, 0x81, 1, false), codeB: []byte{0x18, 0xFE}, // jr -2
			wantA: make([]byte, n), wantB: make([]byte, n),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a, b := newLinkTestGB(t, tt.codeA, tt.modelA), newLinkTestGB(t, tt.codeB, tt.modelB)
			la, lb := newFakeLinks()
			a.SetLink(la)
			b.SetLink(lb)
			runLinked(t, a, b, 5)
			gotA, gotB := linkResults(a, n), linkResults(b, n)
			if !slices.Equal(gotA, tt.wantA) || !slices.Equal(gotB, tt.wantB) {
				t.Errorf("wrong received bytes\nwant:% X / % X\ngot :% X / % X", tt.wantA, tt.wantB, gotA, gotB)
			}
		})
	}
}

func TestLinkTransferLength(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		model model
		sc    byte
		// 転送にかかるドット数の範囲
		wantMin, wantMax int64
	}{
		{name: "when slow clock, same as unlinked transfer", sc: 0x81, wantMin: 3584, wantMax: 4096},
		{name: "when GBC fast clock, stretch to sync interval", model: modelCGB, sc: 0x83, wantMin: linkInterval, wantMax: linkInterval + 4},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			b := newBus(&fakeCartridge{}, 0, tt.model)
			l, _ := newFakeLinks()
			b.setLink(l)
			b.write(scAddr, tt.sc)
			if got := b.link.end - b.linkNow(); got < tt.wantMin || got > tt.wantMax {
				t.Errorf("wrong transfer length\nwant:%v to %v\ngot :%v", tt.wantMin, tt.wantMax, got)
			}

			// 遅いクロックでは、差していないときと同じ M サイクルに終わる
			if tt.sc&scFast != 0 {
				return
			}
			alone := newBus(&fakeCartridge{}, 0, tt.model)
			alone.write(scAddr, tt.sc)
			var n int64
			for alone.read(scAddr)&scTransfer != 0 {
				alone.tick()
				n++
			}
			if got := b.link.end; got != n*dotsPerMCycle {
				t.Errorf("wrong end of transfer\nwant:%v\ngot :%v", n*dotsPerMCycle, got)
			}
		})
	}
}

func TestLinkSchedule(t *testing.T) {
	t.Parallel()

	// 進める順番や、相手のものが届く早さが変わっても、結果が同じになる
	run := func(first int) (a, b *gb) {
		a = newLinkTestGB(t, linkTestProgram(0x10, 0x81, 200, true), modelCGB)
		b = newLinkTestGB(t, linkTestProgram(0x80, 0x80, 1, false), modelDMG)
		la, lb := newFakeLinks()
		a.SetLink(la)
		b.SetLink(lb)
		if first == 0 {
			a.RunFrame(machine.Input{})
		} else {
			b.RunFrame(machine.Input{})
			b.RunFrame(machine.Input{})
		}
		// どちらも、同じ時刻（最初の 200 個の同期点）まで進める
		for a.bus.link.boundary < 200*linkInterval || b.bus.link.boundary < 200*linkInterval {
			for _, g := range []*gb{a, b} {
				if g.bus.link.boundary < 200*linkInterval {
					g.RunFrame(machine.Input{})
				} else {
					g.bus.syncLink()
				}
			}
		}
		return a, b
	}
	a1, b1 := run(0)
	a2, b2 := run(1)
	const n = 64
	if got, want := linkResults(a2, n), linkResults(a1, n); !slices.Equal(got, want) {
		t.Errorf("wrong received bytes of master\nwant:% X\ngot :% X", want, got)
	}
	if got, want := linkResults(b2, n), linkResults(b1, n); !slices.Equal(got, want) {
		t.Errorf("wrong received bytes of slave\nwant:% X\ngot :% X", want, got)
	}
}

func TestLinkWaiting(t *testing.T) {
	t.Parallel()

	a := newLinkTestGB(t, linkTestProgram(0x10, 0x81, 200, false), modelDMG)
	la, _ := newFakeLinks()
	a.SetLink(la)
	for range 3 { // 相手が進まなければ、何度呼んでも進まない
		out := a.RunFrame(machine.Input{})
		if !out.Waiting || out.Frame != nil || a.bus.linkNow() > linkInterval+100 || la.sends != 1 {
			t.Fatalf("wrong result while waiting\nwant:waiting, no frame, time about %v, 1 message\ngot :waiting %v, frame %v, time %v, %v messages",
				linkInterval, out.Waiting, out.Frame != nil, a.bus.linkNow(), la.sends)
		}
	}
}

func TestLinkUnplug(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		unplug func(a *gb, la, lb *fakeLink)
	}{
		{name: "when link is closed by peer, keep running alone", unplug: func(_ *gb, _, lb *fakeLink) { lb.closed = true }},
		{name: "when link is unplugged, keep running alone", unplug: func(a *gb, _, _ *fakeLink) { a.SetLink(nil) }},
		{name: "when message is broken, keep running alone", unplug: func(_ *gb, la, _ *fakeLink) { la.inbox = [][]byte{{1, 2, 3}} }},
		{name: "when peer time is different, keep running alone", unplug: func(_ *gb, la, _ *fakeLink) {
			la.inbox = [][]byte{(&linkMessage{at: 1}).encode()}
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			a := newLinkTestGB(t, linkTestProgram(0x10, 0x81, 200, false), modelDMG)
			b := newLinkTestGB(t, linkTestProgram(0x80, 0x80, 1, false), modelDMG)
			la, lb := newFakeLinks()
			a.SetLink(la)
			b.SetLink(lb)
			runLinked(t, a, b, 1)
			for !a.RunFrame(machine.Input{}).Waiting {
				continue
			}
			if !a.Linked() {
				t.Fatal("wrong link before unplug\nwant:linked\ngot :not linked")
			}
			tt.unplug(a, la, lb)
			for range 10 {
				if a.RunFrame(machine.Input{}).Waiting {
					t.Fatal("wrong result after unplug\nwant:not waiting\ngot :waiting")
				}
			}
			if a.Linked() {
				t.Error("wrong link after unplug\nwant:not linked\ngot :linked")
			}
			// 相手がいないので、続きは $FF を受け取る
			if got := a.bus.peek(linkTestResult + 100); got != 0xFF {
				t.Errorf("wrong received byte after unplug\nwant:$FF\ngot :$%02X", got)
			}
		})
	}
}

func TestLinkLoadState(t *testing.T) {
	t.Parallel()

	a := newLinkTestGB(t, linkTestProgram(0x10, 0x81, 200, false), modelDMG)
	data, err := a.SaveState()
	if err != nil {
		t.Fatalf("failed to save state: %v", err)
	}
	la, _ := newFakeLinks()
	a.SetLink(la)
	if err := a.LoadState(data); err != nil {
		t.Fatalf("failed to load state: %v", err)
	}
	if a.Linked() || a.bus.serial.linked {
		t.Error("wrong link after loading state\nwant:unplugged\ngot :plugged")
	}
}

func TestLinkExchangeBits(t *testing.T) {
	t.Parallel()

	const (
		end = 10000
		bit = 512
	)
	tests := []struct {
		name  string
		slave linkMessage
		// 転送が終わったあとの SB と、外部クロックの側がもう送ったビット数（0 なら 1 バイト送り終えた）
		wantMaster, wantSlave byte
		wantCount             int
	}{
		{name: "when slave waits from the start, exchange all bits", slave: linkMessage{mode: linkExternal, sb: 0xA5, since: 0}, wantMaster: 0xA5, wantSlave: 0x3C},
		{name: "when slave starts waiting before the last 3 bits, exchange 3 bits", slave: linkMessage{mode: linkExternal, sb: 0xA5, since: end - 2*bit - 1}, wantMaster: 0x05, wantSlave: 0x2C, wantCount: 3},
		{name: "when slave has 3 bits left, exchange 3 bits and finish", slave: linkMessage{mode: linkExternal, sb: 0xA5, since: 0, count: 5}, wantMaster: 0xA0, wantSlave: 0x29},
		{name: "when slave starts waiting after the last bit, exchange nothing", slave: linkMessage{mode: linkExternal, sb: 0xA5, since: end + 5*bit}, wantMaster: 0x00, wantSlave: 0xA5},
		{name: "when slave does not wait, master receives 0", slave: linkMessage{mode: linkIdle, sb: 0xA5}, wantMaster: 0x00, wantSlave: 0xA5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			newSide := func(m linkMessage) *bus {
				b := newBus(&fakeCartridge{}, 0, modelDMG)
				l, _ := newFakeLinks()
				b.setLink(l)
				b.serial.sb, b.serial.count = m.sb, int(m.count)
				return b
			}
			master := linkMessage{at: end, last: end, mode: linkInternal, sb: 0x3C, done: true, bit: bit}
			slave := tt.slave
			slave.at = end
			m, s := newSide(master), newSide(slave)
			m.exchange(master, slave)
			s.exchange(slave, master)
			if m.serial.sb != tt.wantMaster || s.serial.sb != tt.wantSlave || s.serial.count != tt.wantCount {
				t.Errorf("wrong SB after transfer\nwant:master $%02X, slave $%02X, %v bits\ngot :master $%02X, slave $%02X, %v bits",
					tt.wantMaster, tt.wantSlave, tt.wantCount, m.serial.sb, s.serial.sb, s.serial.count)
			}
		})
	}
}

func TestLinkSecond(t *testing.T) {
	t.Parallel()

	// 2 台目は半フレームずれる。1 台目が 0 のとき、2 台目の時刻はまだ来ていない
	a, b := newBus(&fakeCartridge{}, 0, modelDMG), newBus(&fakeCartridge{}, 0, modelDMG)
	la, lb := newFakeLinks()
	a.setLink(la)
	b.setLink(lb)
	if got, want := b.linkNow()-a.linkNow(), int64(-dotsPerFrame/2); got != want {
		t.Errorf("wrong time of second machine\nwant:%v\ngot :%v", want, got)
	}
	// 時刻 0 より前に始めた転送も、最初の同期点で知らせてから終わる
	b.write(scAddr, 0x81)
	if b.link.end <= linkInterval {
		t.Errorf("wrong end of transfer started before time 0\nwant:after %v\ngot :%v", linkInterval, b.link.end)
	}
}
