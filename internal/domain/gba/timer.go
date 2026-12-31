package gba

import "math"

// 仕様: docs/spec/gba/timer.md

const (
	timerCount = 4
	// timerPeriod はカウンタが 1 周する数
	timerPeriod = 1 << 16
	// soundTimers は、音の FIFO を進められるタイマー（0・1）の数
	soundTimers = 2
	// never は、起きないイベントの時刻
	never = math.MaxInt64
)

// TMxCNT_H のビット。
const (
	timerCascade     = 1 << 2
	timerIRQ         = 1 << 6
	timerEnable      = 1 << 7
	timerControlMask = 0x00C7
)

// timerShifts は、TMxCNT_H の bit 0〜1 ごとの、進む間隔（2 の何乗サイクルか）。
var timerShifts = [4]uint{0, 6, 8, 10}

// timer はタイマー 1 本。サイクルごとには進めず、count と since からカウンタの値を計算する。
type timer struct {
	reload, control uint16
	// count は時刻 since でのカウンタの値
	count uint16
	since int64
	// overflowAt は次にあふれる時刻。止まっているか、前のタイマーで進むなら never
	overflowAt int64
}

type timers [timerCount]timer

func (ts *timers) powerOn() {
	for i := range ts {
		ts[i].overflowAt = never
	}
}

// counts は、時間で進んでいるか（動いていて、前のタイマーで進むのではない）を返す。
func (t *timer) counts() bool {
	return t.control&(timerEnable|timerCascade) == timerEnable
}

// value は時刻 now のカウンタの値を返す。
func (t *timer) value(now int64) uint16 {
	if !t.counts() {
		return t.count
	}
	return t.count + uint16((now-t.since)>>timerShifts[t.control&3])
}

// schedule は、次にあふれる時刻を決め直す。
func (t *timer) schedule() {
	t.overflowAt = never
	if t.counts() {
		t.overflowAt = t.since + (timerPeriod-int64(t.count))<<timerShifts[t.control&3]
	}
}

// read は、タイマーのレジスタの先頭から off の位置を読む。
func (ts *timers) read(off uint32, now int64) uint16 {
	t := &ts[off/4]
	if off&2 != 0 {
		return t.control
	}
	return t.value(now)
}

func (ts *timers) write(off uint32, v, mask uint16, now int64) {
	t := &ts[off/4]
	if off&2 == 0 {
		merge(&t.reload, v, mask)
		return
	}
	mask &= timerControlMask
	if off/4 == 0 {
		mask &^= timerCascade
	}
	t.count = t.value(now)
	wasEnabled := t.control&timerEnable != 0
	merge(&t.control, v, mask)
	if !wasEnabled && t.control&timerEnable != 0 {
		t.count = t.reload
	}
	t.since = now
	t.schedule()
}

// next は、いちばん早くあふれる時刻を返す。
func (ts *timers) next() int64 {
	return min(ts[0].overflowAt, ts[1].overflowAt, ts[2].overflowAt, ts[3].overflowAt)
}

// overflowTimers は、時刻が来たタイマーのあふれを、残りが無くなるまで処理する。
// CPU は命令の途中で時刻を進めるので、あふれる時刻を過ぎてからレジスタを読み書きすることがある。そのときも、先にこれを呼ぶ。
func (b *bus) overflowTimers() {
	for b.timers.next() <= b.clk.now {
		for i := range b.timers {
			t := &b.timers[i]
			if t.overflowAt > b.clk.now {
				continue
			}
			t.since = t.overflowAt
			b.reloadTimer(i, t.since)
			t.schedule()
		}
	}
}

// reloadTimer は、時刻 at にあふれたタイマー i に値を入れ直し、割り込みを要求し、音の FIFO と、つながっている次のタイマーを進める。
func (b *bus) reloadTimer(i int, at int64) {
	t := &b.timers[i]
	t.count = t.reload
	if t.control&timerIRQ != 0 {
		b.request(intTimer0 << i)
	}
	if i < soundTimers {
		b.clockFIFO(i, at)
	}
	if i+1 == timerCount {
		return
	}
	next := &b.timers[i+1]
	if next.control&(timerEnable|timerCascade) != timerEnable|timerCascade {
		return
	}
	next.count++
	if next.count == 0 {
		b.reloadTimer(i+1, at)
	}
}
