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
	// rtcSaveSize は .sav の後ろに足す時計の大きさ。いまの 5 つ・ラッチした 5 つを 4 バイトずつ（リトルエンディアン）と、
	// 保存した UNIX 時刻 8 バイト。BGB などのエミュレータが使う形。時刻が 4 バイトの形（rtcSaveSizeShort、VBA など）も読む。
	rtcSaveSize      = rtcRegisters*4*2 + 8
	rtcSaveSizeShort = rtcRegisters*4*2 + 4
	// rtcDays は日のレジスタが数える日数（9 ビット）。
	rtcDays = 0x200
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

// tick は cycles M サイクル（1 秒ぶんまで）進める。止めるビットが 1 なら進めない。
func (r *rtc) tick(cycles int) {
	if r.regs[4]&rtcHalt != 0 {
		return
	}
	r.sub += cycles
	if r.sub >= rtcCyclesPerSecond {
		r.sub -= rtcCyclesPerSecond
		r.addSecond()
	}
}

// addSecond は 1 秒進める。秒・分は 6 ビット、時は 5 ビットで数え、59・59・23 から進むと 0 にして次を進める。
// 範囲の外の値（60〜63 など）から 6 ビット（5 ビット）があふれたときは 0 にするだけで、次は進めない。
func (r *rtc) addSecond() {
	if !wrapUnit(&r.regs[0], 59, 0x3F) || !wrapUnit(&r.regs[1], 59, 0x3F) || !wrapUnit(&r.regs[2], 23, 0x1F) {
		return
	}
	r.addDays(1)
}

// addDays は日を n 日進める。512 日を超えたら一周させて、日のあふれのビットを立てる（プログラムが 0 にするまで立ったまま）。
func (r *rtc) addDays(n int64) {
	day := int64(r.regs[4]&rtcDayBit8)<<8 | int64(r.regs[3])
	day += n
	if day >= rtcDays {
		day %= rtcDays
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

// advance は時計を d だけ進める（電源を切っているあいだに進んだぶん）。止めるビットが 1 なら進めない。1 秒未満は捨てる。
// 範囲の外の値（秒が 60 など）があるあいだは 1 秒ずつ進め（addSecond と同じ進み方にするため）、範囲に収まったら残りを割り算でまとめて足す。
func (r *rtc) advance(d time.Duration) {
	if d <= 0 || r.regs[4]&rtcHalt != 0 {
		return
	}
	n := int64(d / time.Second)
	for ; n > 0 && (r.regs[0] > 59 || r.regs[1] > 59 || r.regs[2] > 23); n-- {
		r.addSecond()
	}
	t := int64(r.regs[0]) + int64(r.regs[1])*60 + int64(r.regs[2])*3600 + n
	r.regs[0] = byte(t % 60)
	r.regs[1] = byte(t / 60 % 60)
	r.regs[2] = byte(t / 3600 % 24)
	if days := t / 86400; days > 0 {
		r.addDays(days)
	}
}

// save は .sav の後ろに足す時計（いまの値・ラッチした値・now の UNIX 時刻）を返す。now が zero なら時刻は 0（分からない）にする。
func (r *rtc) save(now time.Time) []byte {
	b := make([]byte, rtcSaveSize)
	for i := range rtcRegisters {
		binary.LittleEndian.PutUint32(b[i*4:], uint32(r.regs[i]))
		binary.LittleEndian.PutUint32(b[(rtcRegisters+i)*4:], uint32(r.latched[i]))
	}
	if !now.IsZero() {
		binary.LittleEndian.PutUint64(b[rtcRegisters*8:], uint64(now.Unix()))
	}
	return b
}

// load は save で作った時計（rtcSaveSize か rtcSaveSizeShort バイト）を戻し、保存した時刻から now までのぶん進める。
// now が zero か、保存した時刻が 0（分からない）なら進めない。1 秒の中の進みとラッチの途中の状態は 0 から始める。
func (r *rtc) load(b []byte, now time.Time) {
	for i := range rtcRegisters {
		r.regs[i] = byte(binary.LittleEndian.Uint32(b[i*4:])) & rtcMasks[i]
		r.latched[i] = byte(binary.LittleEndian.Uint32(b[(rtcRegisters+i)*4:])) & rtcMasks[i]
	}
	r.sub, r.latchArmed = 0, false
	var unix int64
	if len(b) == rtcSaveSize {
		unix = int64(binary.LittleEndian.Uint64(b[rtcRegisters*8:]))
	} else {
		unix = int64(binary.LittleEndian.Uint32(b[rtcRegisters*8:]))
	}
	if now.IsZero() || unix == 0 {
		return
	}
	r.advance(now.Sub(time.Unix(unix, 0)))
}
