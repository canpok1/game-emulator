package gb

// 仕様: docs/spec/gb/timer.md

// タイマーのレジスタのアドレス。
const (
	divAddr  = 0xFF04
	timaAddr = 0xFF05
	tmaAddr  = 0xFF06
	tacAddr  = 0xFF07
)

const (
	// systemCounterMask はシステムカウンタ（14 ビット）の範囲。
	systemCounterMask = 0x3FFF
	// divShift は、システムカウンタから DIV（bit 6〜13）を取り出すシフト量。
	divShift = 6
	// tacEnable は TAC の「TIMA を進める」ビット。
	tacEnable = 0x04
	// tacUnused は TAC の使われていない bit 3〜7。読むと 1。
	tacUnused = 0xF8
)

// tacCounterBit は、TAC の bit 1〜0 ごとに TIMA が見るシステムカウンタのビット（docs/spec/gb/timer.md の表）。
// システムカウンタは M サイクルで数えるので、ドット（T サイクル）で数えたときのビット（9・3・5・7）より 2 小さい。
var tacCounterBit = [4]uint{7, 1, 3, 5}

// timer は DIV・TIMA・TMA・TAC。M サイクルごとに tick で進める。
//
// TIMA は「TAC で選んだシステムカウンタのビット AND TAC の bit 2」（signal）が 1 から 0 に変わったときに 1 進む。
// DIV・TAC への書き込みで signal が変わったときも同じように進む。
type timer struct {
	counter        uint16 // システムカウンタ（14 ビット、M サイクルごとに 1 進む）
	tima, tma, tac byte

	// overflowed は、この M サイクルに TIMA があふれて $00 になったこと（次の M サイクルで TMA を入れる）
	overflowed bool
	// reloading は、この M サイクルに TIMA へ TMA を入れたこと（このあいだの TIMA への書き込みは無視、TMA への書き込みは TIMA にも入る）
	reloading bool

	intr *interrupts
	// divAPU は DIV の bit 4 が 1 から 0 になったときに呼ぶ（数えて変わったときも、DIV に書いて 0 にしたときも。音の DIV-APU を進める。docs/spec/gb/timer.md の「DIV と音」）。nil なら呼ばない
	divAPU func()
	// serialEdge はシステムカウンタの serialEdgeBit が 1 から 0 になったときに呼ぶ（シリアルの内部クロック）。nil なら呼ばない
	serialEdge func()
	// serialFastEdge はシステムカウンタの serialFastEdgeBit が 1 から 0 になったときに呼ぶ（GBC のシリアルの速い内部クロック）。nil なら呼ばない
	serialFastEdge func()
	// doubleSpeed は GBC の倍速モード（DIV-APU を進めるビットが変わる）。バスの倍速モードと同じ値にする
	doubleSpeed bool
}

// tick は 1 M サイクル進める。前の M サイクルにあふれていれば TMA を入れて割り込みを要求し、システムカウンタを 1 進める。
func (t *timer) tick() {
	t.reload()
	t.setCounter(t.counter + 1)
}

// reload は、前の M サイクルにあふれていれば TMA を入れて割り込みを要求する（システムカウンタは進めない）。
func (t *timer) reload() {
	t.reloading = false
	if t.overflowed {
		t.overflowed = false
		t.tima = t.tma
		t.intr.request(intTimer)
		t.reloading = true
	}
}

// signal は、TIMA を進める元の信号（TAC で選んだシステムカウンタのビット AND TAC の bit 2）。
func (t *timer) signal() bool {
	return t.tac&tacEnable != 0 && t.counter>>tacCounterBit[t.tac&3]&1 != 0
}

// setCounter はシステムカウンタを v にし、signal が 1 から 0 に変わったら TIMA を進める。
func (t *timer) setCounter(v uint16) {
	before := t.signal()
	old := t.counter
	t.counter = v & systemCounterMask
	t.fallingEdge(before)
	if falls(old, t.counter, serialEdgeBit) && t.serialEdge != nil {
		t.serialEdge()
	}
	if falls(old, t.counter, serialFastEdgeBit) && t.serialFastEdge != nil {
		t.serialFastEdge()
	}
	if falls(old, t.counter, t.divAPUBit()) && t.divAPU != nil {
		t.divAPU()
	}
}

// divAPUBit は DIV-APU を進めるシステムカウンタのビット。倍速モードでは DIV が倍の速さで進むので、1 つ上のビットで同じ 512 Hz にする。
func (t *timer) divAPUBit() uint {
	if t.doubleSpeed {
		return divAPUBit + 1
	}
	return divAPUBit
}

// fallingEdge は、変わる前の signal が before で、いまの signal が 0 なら TIMA を 1 進める。あふれたら $00 にして、次の M サイクルで TMA を入れる。
func (t *timer) fallingEdge(before bool) {
	if !before || t.signal() {
		return
	}
	t.tima++
	if t.tima == 0 {
		t.overflowed = true
	}
}

// read はタイマーのレジスタ addr を読む。
func (t *timer) read(addr uint16) byte {
	switch addr {
	case divAddr:
		return byte(t.counter >> divShift)
	case timaAddr:
		return t.tima
	case tmaAddr:
		return t.tma
	case tacAddr:
		return t.tac | tacUnused
	default:
		return openBus
	}
}

// write はタイマーのレジスタ addr に書く。
func (t *timer) write(addr uint16, v byte) {
	switch addr {
	case divAddr:
		// 何を書いてもシステムカウンタ全体が 0 になる
		t.setCounter(0)
	case timaAddr:
		if t.reloading {
			return
		}
		// あふれた M サイクルに書くと、あふれは無かったことになる
		t.tima = v
		t.overflowed = false
	case tmaAddr:
		t.tma = v
		if t.reloading {
			t.tima = v
		}
	case tacAddr:
		before := t.signal()
		t.tac = v &^ tacUnused
		t.fallingEdge(before)
	}
}

// falls は、システムカウンタが old から now に変わって、ビット bit が 1 から 0 になったとき true を返す。
func falls(old, now uint16, bit uint) bool {
	return old>>bit&1 == 1 && now>>bit&1 == 0
}
