package gb

import (
	"encoding/binary"
	"time"
)

// 仕様: docs/spec/gb/cartridge.md の「時計のレジスタ」

const (
	// rtcCyclesPerSecond は時計が 1 秒進む M サイクル数（4194304 Hz ÷ 4）。時計は実機では別の水晶で動くが、
	// ゲームの中の時間と合うように GB の M サイクルで数える。
	rtcCyclesPerSecond = clockHz / dotsPerMCycle
	// 時計のレジスタの番号（$4000〜$5FFF に書く値）。
	rtcSeconds = 0x08
	rtcMinutes = 0x09
	rtcHours   = 0x0A
	rtcDayLow  = 0x0B
	rtcDayHigh = 0x0C
	// rtcRegisters は時計のレジスタの数。
	rtcRegisters = 5
	// DH（$0C）のビット。
	rtcDayBit8    = 0x01
	rtcHalt       = 0x40
	rtcDayCarry   = 0x80
	rtcDayHighUse = rtcDayBit8 | rtcHalt | rtcDayCarry
	// rtcSaveSize は .sav の後ろに足す時計の大きさ（いまの 5 つ・ラッチした 5 つを 4 バイトずつと、保存した時刻 8 バイト。
	// 多くのエミュレータが使う形）。
	rtcSaveSize = rtcRegisters*4*2 + 8
	// rtcMaxAdvance は電源を切っていたあいだに進める上限。日は 512 日で一周してあふれのビットが立つので、それより長く進めても変わらない
	// （あふれのビットは立ったまま、日だけが変わる）。上限を 2 周ぶんにして、1 秒ずつ進める回数を抑える。
	rtcMaxAdvance = 2 * 512 * 24 * time.Hour
)

// rtcMasks はレジスタごとに使うビット（使わないビットは読むと 0）。
var rtcMasks = [rtcRegisters]byte{0x3F, 0x3F, 0x1F, 0xFF, rtcDayHighUse}

// rtc は MBC3 の時計。秒・分・時・日（9 ビット）と、止める・日のあふれのビットを持つ。
type rtc struct {
	regs    [rtcRegisters]byte // いまの値（S・M・H・DL・DH の順）
	latched [rtcRegisters]byte // ラッチした値（CPU が読むのはこちら）
	sub     int                // いまの秒の中で進んだ M サイクル数
	// latchArmed は、$6000〜$7FFF に最後に書いた値が $00（次に $01 を書くとラッチする）
	latchArmed bool
}

// tick は 1 M サイクル進める。止めるビットが 1 なら進めない。
func (r *rtc) tick() {
	if r.regs[4]&rtcHalt != 0 {
		return
	}
	r.sub++
	if r.sub == rtcCyclesPerSecond {
		r.sub = 0
		r.addSecond()
	}
}

// addSecond は 1 秒進める。秒・分は 6 ビット、時は 5 ビットで数え、59・59・23 から進むと 0 にして次を進める。
// 範囲の外の値（60〜63 など）から 6 ビット（5 ビット）があふれたときは 0 にするだけで、次は進めない。
func (r *rtc) addSecond() {
	if !wrapUnit(&r.regs[0], 59, 0x3F) || !wrapUnit(&r.regs[1], 59, 0x3F) || !wrapUnit(&r.regs[2], 23, 0x1F) {
		return
	}
	day := int(r.regs[4]&rtcDayBit8)<<8 | int(r.regs[3]) + 1
	if day > 0x1FF {
		day = 0
		r.regs[4] |= rtcDayCarry
	}
	r.regs[3] = byte(day)
	r.regs[4] = r.regs[4]&^rtcDayBit8 | byte(day>>8)
}

// wrapUnit は v を 1 進め、last から進んだら 0 にして true（次の単位を進める）を返す。mask を超えたら 0 にして false を返す。
func wrapUnit(v *byte, last, mask byte) bool {
	if *v == last {
		*v = 0
		return true
	}
	*v = (*v + 1) & mask
	return false
}

// latch は $6000〜$7FFF への書き込み。$00 のあと $01 を書くと、いまの値をラッチする。
func (r *rtc) latch(v byte) {
	if r.latchArmed && v == 1 {
		r.latched = r.regs
	}
	r.latchArmed = v == 0
}

// read は時計のレジスタ reg（$08〜$0C）のラッチした値を読む。
func (r *rtc) read(reg int) byte {
	return r.latched[reg-rtcSeconds]
}

// write は時計のレジスタ reg（$08〜$0C）に書く。いまの値とラッチした値の両方を変える。秒に書くと、秒の中の進みを 0 に戻す。
func (r *rtc) write(reg int, v byte) {
	i := reg - rtcSeconds
	v &= rtcMasks[i]
	r.regs[i] = v
	r.latched[i] = v
	if reg == rtcSeconds {
		r.sub = 0
	}
}

// advance は時計を d だけ進める（電源を切っているあいだに進んだぶん）。止めるビットが 1 なら進めない。
func (r *rtc) advance(d time.Duration) {
	if d <= 0 || r.regs[4]&rtcHalt != 0 {
		return
	}
	d = min(d, rtcMaxAdvance)
	for range int64(d / time.Second) {
		r.addSecond()
	}
}

// save は .sav の後ろに足す時計（いまの値・ラッチした値・now の UNIX 時刻）を返す。
func (r *rtc) save(now time.Time) []byte {
	b := make([]byte, rtcSaveSize)
	for i := range rtcRegisters {
		binary.LittleEndian.PutUint32(b[i*4:], uint32(r.regs[i]))
		binary.LittleEndian.PutUint32(b[(rtcRegisters+i)*4:], uint32(r.latched[i]))
	}
	binary.LittleEndian.PutUint64(b[rtcRegisters*8:], uint64(now.Unix()))
	return b
}

// load は save で作った時計を戻し、保存した時刻から now までのぶん進める。now が zero なら進めない。
func (r *rtc) load(b []byte, now time.Time) {
	for i := range rtcRegisters {
		r.regs[i] = byte(binary.LittleEndian.Uint32(b[i*4:])) & rtcMasks[i]
		r.latched[i] = byte(binary.LittleEndian.Uint32(b[(rtcRegisters+i)*4:])) & rtcMasks[i]
	}
	if now.IsZero() {
		return
	}
	saved := time.Unix(int64(binary.LittleEndian.Uint64(b[rtcRegisters*8:])), 0)
	r.advance(now.Sub(saved))
}
