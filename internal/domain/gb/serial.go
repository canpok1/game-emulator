package gb

// 仕様: docs/spec/gb/memory-map.md の「シリアル転送」

// シリアル転送のレジスタのアドレス。
const (
	sbAddr = 0xFF01
	scAddr = 0xFF02
)

const (
	// scTransfer は SC の「転送の要求・転送中」のビット。
	scTransfer = 0x80
	// scInternal は SC の「内部クロック」のビット。
	scInternal = 0x01
	// scFast は SC の「速いクロック」のビット（GBC だけ。docs/spec/gb/cgb.md の「シリアル転送の速さ」）。
	scFast = 0x02
	// scUnused は SC の読むと 1 のビット（bit 6〜1。bit 1 は GBC の速さで、DMG では 1）。
	scUnused = 0x7E
	// scUnusedCGB は GBC の SC の読むと 1 のビット（bit 6〜2）。
	scUnusedCGB = scUnused &^ scFast
	// serialEdgeBit は、シリアルのクロックを作るシステムカウンタ（M サイクルで数える）のビット。ドットで数えると bit 7 で、256 ドットごとに 1 から 0 になる。
	serialEdgeBit = 7 - 2
	// serialFastEdgeBit は、GBC の速いクロックを作るシステムカウンタのビット（M サイクルで数えて bit 0。ドットで数えると bit 2）。
	// 8 ドットごとに 1 から 0 になり、1 ビット 16 ドットで 262144 Hz（8192 Hz の 32 倍）。どのビットかは Pan Docs に無いので、周波数が合うビットにした。
	serialFastEdgeBit = 0
	// serialBits は 1 回の転送のビット数。
	serialBits = 8
	// powerOnSC は電源投入時の SC（読むと $7E）。
	powerOnSC = 0x00
	// powerOnSCCGB は GBC（CGB モード）の電源投入時の SC（読むと $7F）。内部クロックと速いクロックを選んでいる。
	powerOnSCCGB = scInternal | scFast
	// powerOnSerialClock は電源投入時の内部クロックの高低（clockHigh）。Pan Docs に無いので、mooneye-test-suite の boot_sclk_align に合わせた。
	powerOnSerialClock = true
)

// serial は SB・SC。通信ケーブルを差していなければ相手がいないので、受け取るビットはいつも 1。
// 差しているとき（linked）は 1 ビットずつ送らず、転送が終わる時刻に 1 バイトをまとめて入れ替える（serial_link.go）。
//
// 内部クロック（8192 Hz）は、システムカウンタのビットが 1 から 0 になるたびに入れ替わるクロックで作り、それが 0 になるたびに 1 ビット送る。
// クロックは電源投入からのシステムカウンタで決まるので、SC に書いた時刻とは関係なくそろう（mooneye-test-suite の boot_sclk_align）。
// どのビットを使うか、入れ替わるクロックを持つかは Pan Docs に無いので、SameBoy（MIT）の Core/timing.c に合わせた。
// 外部クロックの転送は、相手がクロックを出すまで進まない。
type serial struct {
	sb byte
	sc byte
	// clockHigh は内部クロックの高低。serialEdgeBit が 1 から 0 になるたびに入れ替わり（256 ドットごと）、低くなるたびに 1 ビット送る（512 ドットで 1 ビット）。
	// GBC で速いクロックを選んでいるときは、serialFastEdgeBit で入れ替わる（fastEdge）
	clockHigh bool
	count     int // この転送で送ったビット数。SC に書くと 0 に戻る
	// cgb は GBC（CGB モード）か。GBC だけ SC の bit 1 で速いクロックを選べる
	cgb bool
	// linked は通信ケーブルを差しているか（bus.link があるか）
	linked bool

	intr *interrupts
}

// read は SB・SC を読む。
func (s *serial) read(addr uint16) byte {
	if addr == sbAddr {
		return s.sb
	}
	return s.sc | s.unused()
}

// unused は SC の読むと 1 のビット。
func (s *serial) unused() byte {
	if s.cgb {
		return scUnusedCGB
	}
	return scUnused
}

// fast は、GBC の速いクロックを選んでいるとき true を返す。
func (s *serial) fast() bool {
	return s.cgb && s.sc&scFast != 0
}

// write は SB・SC に書く。
func (s *serial) write(addr uint16, v byte) {
	if addr == sbAddr {
		s.sb = v
		return
	}
	s.sc = v &^ s.unused()
	s.count = 0
}

// edge はシステムカウンタの serialEdgeBit が 1 から 0 になったとき（タイマーが呼ぶ）。速いクロックを選んでいなければ clock を進める。
func (s *serial) edge() {
	if !s.fast() {
		s.clock()
	}
}

// fastEdge はシステムカウンタの serialFastEdgeBit が 1 から 0 になったとき（タイマーが呼ぶ）。速いクロックを選んでいれば clock を進める。
// 遅いクロックと速いクロックで内部クロックの高低（clockHigh）を分けるかは Pan Docs に無いので、1 つを共に使う。
func (s *serial) fastEdge() {
	if s.fast() {
		s.clock()
	}
}

// transferring は、内部クロックで 1 ビットずつ転送しているとき true を返す（外部クロックの転送は自分では進まない。
// 通信ケーブルを差しているときの転送は serial_link.go が進める）。
func (s *serial) transferring() bool {
	return !s.linked && s.sc&(scTransfer|scInternal) == scTransfer|scInternal
}

// clock は内部クロックを入れ替え、低くなったら 1 ビット送る。
func (s *serial) clock() {
	s.clockHigh = !s.clockHigh
	if s.clockHigh || !s.transferring() {
		return
	}
	s.sb = s.sb<<1 | 1
	s.count++
	if s.count == serialBits {
		s.finish(s.sb)
	}
}

// finish は、受け取ったバイト v を SB に入れて転送を終え、割り込みを要求する。
func (s *serial) finish(v byte) {
	s.sb = v
	s.count = 0
	s.sc &^= scTransfer
	s.intr.request(intSerial)
}
