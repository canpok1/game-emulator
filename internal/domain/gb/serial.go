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
	// scUnused は SC の読むと 1 のビット（bit 6〜1。bit 1 は GBC の速さで、DMG では 1）。
	scUnused = 0x7E
	// serialEdgeBit は、シリアルのクロックを作るシステムカウンタ（M サイクルで数える）のビット。ドットで数えると bit 7 で、256 ドットごとに 1 から 0 になる。
	serialEdgeBit = 7 - 2
	// serialBits は 1 回の転送のビット数。
	serialBits = 8
	// powerOnSC は電源投入時の SC（読むと $7E）。
	powerOnSC = 0x00
	// powerOnSCCGB は GBC（CGB モード）の電源投入時の SC。bit 0（内部クロック）が 1 で、読むと $7F（bit 1 は scUnused で 1 に読める）。
	powerOnSCCGB = 0x01
	// powerOnSerialClock は電源投入時の内部クロックの高低（clockHigh）。Pan Docs に無いので、mooneye-test-suite の boot_sclk_align に合わせた。
	powerOnSerialClock = true
)

// serial は SB・SC。通信ケーブルの相手はいないので、受け取るビットはいつも 1。
//
// 内部クロック（8192 Hz）は、システムカウンタのビットが 1 から 0 になるたびに入れ替わるクロックで作り、それが 0 になるたびに 1 ビット送る。
// クロックは電源投入からのシステムカウンタで決まるので、SC に書いた時刻とは関係なくそろう（mooneye-test-suite の boot_sclk_align）。
// どのビットを使うか、入れ替わるクロックを持つかは Pan Docs に無いので、SameBoy（MIT）の Core/timing.c に合わせた。
// 外部クロックの転送は、相手がいないので進まない。
type serial struct {
	sb byte
	sc byte
	// clockHigh は内部クロックの高低。serialEdgeBit が 1 から 0 になるたびに入れ替わり（256 ドットごと）、低くなるたびに 1 ビット送る（512 ドットで 1 ビット）
	clockHigh bool
	count     int // この転送で送ったビット数。SC に書くと 0 に戻る

	intr *interrupts
}

// read は SB・SC を読む。
func (s *serial) read(addr uint16) byte {
	if addr == sbAddr {
		return s.sb
	}
	return s.sc | scUnused
}

// write は SB・SC に書く。
func (s *serial) write(addr uint16, v byte) {
	if addr == sbAddr {
		s.sb = v
		return
	}
	s.sc = v &^ scUnused
	s.count = 0
}

// edge はシステムカウンタの serialEdgeBit が 1 から 0 になったとき（タイマーが呼ぶ）。内部クロックを入れ替え、低くなったら 1 ビット送る。
func (s *serial) edge() {
	s.clockHigh = !s.clockHigh
	if s.clockHigh || s.sc&(scTransfer|scInternal) != scTransfer|scInternal {
		return
	}
	s.sb = s.sb<<1 | 1
	s.count++
	if s.count == serialBits {
		s.count = 0
		s.sc &^= scTransfer
		s.intr.request(intSerial)
	}
}
