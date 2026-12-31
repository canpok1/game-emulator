package gba

// 仕様: docs/spec/gba/memory-map.md の「バスの幅とサイクル数」「WAITCNT」「カートリッジの先読み」

// regionCount は、アドレスの上位（bit 27〜24）で分けた場所の数。
const regionCount = 16

// 場所の番号（アドレスの bit 27〜24）。
const (
	regionBIOS    = 0x0
	regionUnused  = 0x1
	regionEWRAM   = 0x2
	regionIWRAM   = 0x3
	regionIO      = 0x4
	regionPalette = 0x5
	regionVRAM    = 0x6
	regionOAM     = 0x7
	regionROM     = 0x8 // $8〜$D。2 つずつウェイトステート 0・1・2
	regionEEPROM  = 0xD // ROM の場所の 1 つ。EEPROM のあるカートリッジだけ
	regionSRAM    = 0xE // $E・$F
)

const (
	// biosStart・biosSize は BIOS の場所
	biosStart = 0
	biosSize  = 16 << 10
	// romBlockMask で 0 になるアドレスでは、続きの読み出しでも N になる（128KB の境目）
	romBlockMask = 0x1FFFF
	// prefetchHalfwords は、カートリッジの先読みがためられる数（16 ビット単位）
	prefetchHalfwords = 8
	// ewramWaitInitial は、電源投入時の EWRAM の待ち
	ewramWaitInitial = 2
)

// regionOf は addr の場所の番号を返す。何も無い $10000000 以上は、使われていない場所にする。
func regionOf(addr uint32) uint32 {
	if addr>>28 != 0 {
		return regionUnused
	}
	return addr >> 24
}

func isROM(region uint32) bool {
	return region >= regionROM && region < regionSRAM
}

// usesGamePakBus は、カートリッジ（ROM か SRAM）の場所かを返す。
func usesGamePakBus(region uint32) bool {
	return region >= regionROM
}

// waitStates は、場所ごとの、1 回の読み書きにかかるサイクル数（待ちを含む）。
type waitStates struct {
	// n16・s16 は 8・16 ビットの、n32・s32 は 32 ビットの N と S
	n16, s16, n32, s32 [regionCount]int64
	// prefetch はカートリッジの先読みを使うか
	prefetch bool
}

// newWaitStates は電源投入時のサイクル数を作る。
func newWaitStates() *waitStates {
	w := &waitStates{}
	for r := range uint32(regionROM) {
		w.set16(r, 1, 1)
		w.n32[r], w.s32[r] = 1, 1
	}
	w.set16(regionPalette, 1, 1)
	w.set16(regionVRAM, 1, 1)
	w.setEWRAM(ewramWaitInitial)
	w.setWAITCNT(0)
	return w
}

// set16 は、バスが 16 ビットの場所のサイクル数を決める。32 ビットは 2 回に分けて読み書きする。
func (w *waitStates) set16(region uint32, n, s int64) {
	w.n16[region], w.s16[region] = n, s
	w.n32[region], w.s32[region] = n+s, 2*s
}

// setEWRAM は EWRAM の待ちを変える。
func (w *waitStates) setEWRAM(wait int64) {
	w.set16(regionEWRAM, 1+wait, 1+wait)
}

// setEWRAMControl は、$04000800 の値から EWRAM の待ちを決める。
func (w *waitStates) setEWRAMControl(v uint32) {
	w.setEWRAM(int64(15 - v>>24&0xF))
}

// setWAITCNT は、WAITCNT の値からカートリッジのサイクル数（1 + 待ち）を決める。
func (w *waitStates) setWAITCNT(v uint16) {
	first := [4]int64{4, 3, 2, 8}                 // N（と SRAM）の待ち
	second := [3][2]int64{{2, 1}, {4, 1}, {8, 1}} // ウェイトステート 0・1・2 の S の待ち
	for i := range uint32(3) {
		n := first[v>>(2+3*i)&3]
		s := second[i][v>>(4+3*i)&1]
		w.set16(regionROM+2*i, 1+n, 1+s)
		w.set16(regionROM+2*i+1, 1+n, 1+s)
	}
	sram := 1 + first[v&3]
	for r := uint32(regionSRAM); r < regionCount; r++ {
		// バスは 8 ビットだが、読み書きは幅によらず 1 回だけ
		w.n16[r], w.s16[r], w.n32[r], w.s32[r] = sram, sram, sram, sram
	}
	w.prefetch = v&(1<<14) != 0
}
