package gb

// ハードを進める入口。計算を速くするために、CPU から見えない範囲でまとめて進める（NES の ppu_run.go・apu_run.go と同じ考え方）。
//
// tick は 1 M サイクルをそのまま進め、そのあと何 M サイクルは何も起きないか（quiet）を数えておく。
// CPU がバスを使っても quiet のあいだは数えるだけにして（skip）、部品の計算は先送りする。先送りした分は catchUp がまとめて計算する。
// catchUp を呼ぶのは、CPU が部品の状態に触る前（I/O レジスタ・VRAM・OAM の読み書きなど）と、次の tick の初め、フレームの終わり。
//
// 結果は、毎回 tick を呼ぶのと同じになる（machine_run_test.go で比べる）。

// skip は 1 M サイクル進め、部品の計算は先送りする。quiet が 1 以上のときに呼ぶ。
func (b *bus) skip() {
	b.quiet--
	b.deferred++
}

// skipQuiet は quiet の残りを一度に進める。CPU が何もしないで待っている（HALT）ときに使う。
func (b *bus) skipQuiet() {
	b.deferred += b.quiet
	b.quiet = 0
}

// catchUp は先送りした分を計算し、部品の状態を今の時刻に合わせる。音はさらに先送りする（apu.catchUp）。
func (b *bus) catchUp() {
	n := b.deferred
	if n == 0 {
		return
	}
	b.deferred = 0
	dots := n * b.dotsPerCycle()
	b.frameDots += dots
	b.timer.skip(n)
	b.serial.skip(b.timer.counter, n)
	// 音とカートリッジの時計は、倍速モードでは 2 M サイクルに 1 回進む（tick と同じ）
	cycles := n
	if b.cgb.doubleSpeed {
		if b.cgb.oddCycle {
			n++
		}
		cycles, b.cgb.oddCycle = n/2, n%2 != 0
	}
	b.cart.advance(cycles)
	b.apu.deferred += cycles
	b.ppu.dmaActive = false // OAM DMA のあいだは先送りしない（quietCycles）
	// HBlank に入ったことは、次に CPU がバスを使うときに見て下ろす。最後の M サイクルより前に入ったものは、もう見終わっている
	b.vdma.hblankEdge = b.ppu.run(dots, b.dotsPerCycle())
}

// changed は、CPU が部品の状態を書き換えたので、何も起きないと数えた M サイクル数を捨てる。次の M サイクルは tick で進め、数え直す。
func (b *bus) changed() {
	b.quiet = 0
}

// quietCycles は、いまから何 M サイクルのあいだ、CPU に見えることが何も起きないかを返す（少なめに返してもよく、そこで数え直す）。
// 見えることとは、割り込みの要求・フレームの終わり・HBlank に入ったこと（HDMA が待っているとき）。CPU が部品に触らなくても進み方が変わるものを足したら、ここにも足す。
func (b *bus) quietCycles() int {
	// STOP・速さの切り替えのあとの待ち・DMA は 1 M サイクルずつ進める
	if b.stopped || b.cgb.switchWait > 0 || b.dma.active || b.dma.starting > 0 || b.vdma.pending() {
		return 0
	}
	n := min(b.timer.quietCycles(), b.serial.quietCycles(b.timer.counter))
	if n == 0 {
		return 0
	}
	dots := dotsPerFrame - b.frameDots // LCD を切っているときのフレームの終わり（gb.RunFrame）
	if b.ppu.lcdc&lcdcEnable != 0 {
		dots = b.ppu.dotsToEvent(b.vdma.hblank)
	}
	return max(min(n, (dots-1)/b.dotsPerCycle()), 0)
}

// pending は、CPU が次にバスを使う前に写すかを決めるもの（runVDMA）が残っているかを返す。
func (v *vdma) pending() bool {
	return v.running || v.missed || (v.hblankEdge && v.hblank)
}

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

// clockBit は、内部クロックを作るシステムカウンタのビット。
func (s *serial) clockBit() uint {
	if s.fast() {
		return serialFastEdgeBit
	}
	return serialEdgeBit
}

// skip は、システムカウンタが counter まで n M サイクル進んだぶんを一度に進める。quietCycles の範囲で呼ぶ（ビットは送らない）。
func (s *serial) skip(counter uint16, n int) {
	if fallsWithin(counter-uint16(n), s.clockBit(), n)%2 != 0 {
		s.clockHigh = !s.clockHigh
	}
}

// quietCycles は、システムカウンタが counter のとき、いまから何 M サイクルのあいだビットを送らないかを返す。
func (s *serial) quietCycles(counter uint16) int {
	if !s.transferring() {
		return systemCounterMask
	}
	return cyclesToFall(counter, s.clockBit()) - 1
}
