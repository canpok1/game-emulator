package gb

// シリアル転送のクロックをまとめて進める（先送りの全体の作りは bus_run.go）。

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
