package gb

// タイマーをまとめて進める（先送りの全体の作りは bus_run.go）。

// skip は n M サイクルを一度に進める。quietCycles の範囲で呼ぶ（TIMA はあふれず、DIV-APU も進まない）。
func (t *timer) skip(n int) {
	if t.tac&tacEnable != 0 {
		t.tima += byte(fallsWithin(t.counter, tacCounterBit[t.tac&3], n))
	}
	t.counter = (t.counter + uint16(n)) & systemCounterMask
}

// quietCycles は、いまから何 M サイクルのあいだ、割り込みの要求も DIV-APU も無いかを返す。
func (t *timer) quietCycles() int {
	if t.overflowed || t.reloading {
		return 0
	}
	n := cyclesToFall(t.counter, t.divAPUBit())
	if t.tac&tacEnable != 0 {
		// あふれるのは、TIMA を進めるビットが (256 − TIMA) 回 1 から 0 になったとき
		bit := tacCounterBit[t.tac&3]
		n = min(n, cyclesToFall(t.counter, bit)+(0xFF-int(t.tima))<<(bit+1))
	}
	return n - 1
}

// cyclesToFall は、システムカウンタが counter から進んで、ビット bit が次に 1 から 0 になるまでの M サイクル数を返す。
func cyclesToFall(counter uint16, bit uint) int {
	period := 1 << (bit + 1)
	return period - int(counter)&(period-1)
}

// fallsWithin は、システムカウンタが counter から n 進むあいだに、ビット bit が 1 から 0 になる回数を返す。
func fallsWithin(counter uint16, bit uint, n int) int {
	return (int(counter)&(1<<(bit+1)-1) + n) >> (bit + 1)
}
