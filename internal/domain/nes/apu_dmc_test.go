package nes

import (
	"fmt"
	"reflect"
	"testing"
)

// dmcMemory は DMC が読むメモリの代わり。読んだアドレスを記録する
type dmcMemory struct {
	data  map[uint16]byte
	reads []uint16
}

// fetch は DMC が読みたがっていれば読んで渡す
func (m *dmcMemory) fetch(d *apuDMC) {
	if addr, ok := d.needsFetch(); ok {
		m.reads = append(m.reads, uint16(addr))
		d.fill(m.data[uint16(addr)])
	}
}

// テストの setEnabled の 2 つ目の引数（書いたサイクルが get か）は true にそろえる（runDMC も get サイクルから始まるとみなす）。

// runDMC は CPU サイクル cycles 回ぶん、タイマーを進めて必要なら読む（APU.Run と同じ順）。
// get サイクルから始まるとみなし、2 サイクルごとに put から get へ移る区切りでロード DMA の待ちを減らす（apu.run の isGetCycle の判定と同じ）
func runDMC(d *apuDMC, m *dmcMemory, cycles int) {
	for i := 0; i < cycles; i++ {
		d.clearOneCycleDMA()
		d.clockTimer()
		d.clockDisableDelay()
		if i%2 == 1 {
			d.clockLoadDelay()
		}
		m.fetch(d)
	}
}

// dmcLoadCycles は、$4015 で始めてからロード DMA で読むまでに進めれば足りる CPU サイクル数（区切り 2 回ぶん。
// get サイクルに書くと 3 サイクル、put サイクルに書くと 2 サイクルで頼むので、どちらでも足りる）。
const dmcLoadCycles = dmcLoadDelay * 2

// newTestDMC は、レート $F（54 サイクル）・開始 $C000・長さ length バイトにした DMC を返す
func newTestDMC(control byte, lengthReg byte) *apuDMC {
	d := newAPUDMC()
	d.writeControl(control | 0x0F)
	d.writeSampleAddress(0x00)
	d.writeSampleLength(lengthReg)
	return d
}

func TestAPUDMCOutputLevel(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		level  byte // $4011
		sample byte // $C000 の値
		want   []byte
	}{
		{
			// bit が 1 なら +2、0 なら -2。下位のビットから使う（$0F なら +2 ×4、-2 ×4）
			name:   "when sample bits are played, output level changes by 2 from low bit",
			level:  64,
			sample: 0x0F,
			want:   []byte{66, 68, 70, 72, 70, 68, 66, 64},
		},
		{
			// 125 より大きければ増やさない（127 を超えない）
			name:   "when output level is 126, it does not increase",
			level:  126,
			sample: 0xFF,
			want:   []byte{126, 126, 126, 126, 126, 126, 126, 126},
		},
		{
			// 2 より小さければ減らさない（0 を下回らない）
			name:   "when output level is 1, it does not decrease",
			level:  1,
			sample: 0x00,
			want:   []byte{1, 1, 1, 1, 1, 1, 1, 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d := newTestDMC(0x00, 0x00) // 1 バイト
			d.writeOutputLevel(tt.level)
			m := &dmcMemory{data: map[uint16]byte{0xC000: tt.sample}}
			d.setEnabled(true, true)
			m.fetch(d) // サンプルバッファを埋める

			// 電源投入時は出力サイクルの途中（無音）なので、最初の 8 回で出力サイクルが終わり、シフトレジスタへ移る
			runDMC(d, m, 54*8)
			var got []byte
			for i := 0; i < 8; i++ {
				runDMC(d, m, 54)
				got = append(got, d.output())
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong output levels\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestAPUDMCWriteOutputLevel(t *testing.T) {
	t.Parallel()

	// $4011 は再生していなくても、出力レベルをそのまま変える（bit 7 は使わない）
	tests := []struct {
		name string
		data byte
		want byte
	}{
		{name: "when $4011 is written, output level is set", data: 0x45, want: 0x45},
		{name: "when bit 7 is set, it is ignored", data: 0xC5, want: 0x45},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d := newAPUDMC()
			d.writeOutputLevel(tt.data)
			if got := d.output(); got != tt.want {
				t.Errorf("wrong output level\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestAPUDMCMemoryReader(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		control   byte // $4010 の bit 7（IRQ）・bit 6（ループ）
		address   byte // $4012
		lengthReg byte // $4013
		cycles    int
		wantReads []uint16
		wantIRQ   bool
		wantLive  bool // 残りバイトが 0 より大きいか
	}{
		{
			// 長さ 1×16+1 = 17 バイトを順に読む。読むのは、サンプルバッファがシフトレジスタへ移って空になったとき（8 刻みごと）
			name:      "when sample is played, read bytes in order until length",
			address:   0x00,
			lengthReg: 0x01,
			cycles:    54 * 8 * 20,
			wantReads: []uint16{
				0xC000, 0xC001, 0xC002, 0xC003, 0xC004, 0xC005, 0xC006, 0xC007, 0xC008,
				0xC009, 0xC00A, 0xC00B, 0xC00C, 0xC00D, 0xC00E, 0xC00F, 0xC010,
			},
			wantLive: false,
		},
		{
			// $FFFF の次は $8000 に戻る（$FFC0 から 65 バイト）
			name:      "when address passes $FFFF, it wraps to $8000",
			address:   0xFF,
			lengthReg: 0x04,
			cycles:    54 * 8 * 70,
			wantReads: append(seqAddresses(0xFFC0, 64), 0x8000),
			wantLive:  false,
		},
		{
			// IRQ が有効でループしないなら、残りバイトが 0 になったときに割り込みフラグが立つ
			name:      "when IRQ is enabled and sample ends, IRQ flag is set",
			control:   0x80,
			lengthReg: 0x00,
			cycles:    10,
			wantReads: []uint16{0xC000},
			wantIRQ:   true,
		},
		{
			// ループなら、終わったら最初から読み直し、割り込みフラグは立たない。
			// 読むのは 0 サイクル目と、出力サイクルが終わる 8 刻みごと（378・810 サイクル目）
			name:      "when loop is set, sample restarts without IRQ",
			control:   0xC0,
			lengthReg: 0x00,
			cycles:    54*8*2 + 100,
			wantReads: []uint16{0xC000, 0xC000, 0xC000},
			wantIRQ:   false,
			wantLive:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d := newAPUDMC()
			d.writeControl(tt.control | 0x0F)
			d.writeSampleAddress(tt.address)
			d.writeSampleLength(tt.lengthReg)
			m := &dmcMemory{data: map[uint16]byte{}}
			d.setEnabled(true, true)
			runDMC(d, m, tt.cycles)

			if !reflect.DeepEqual(m.reads, tt.wantReads) {
				t.Errorf("wrong reads\nwant:%#04x\ngot :%#04x", tt.wantReads, m.reads)
			}
			if got := d.irqRaised(); got != tt.wantIRQ {
				t.Errorf("wrong IRQ flag\nwant:%v\ngot :%v", tt.wantIRQ, got)
			}
			if got := d.isActive(); got != tt.wantLive {
				t.Errorf("wrong active\nwant:%v\ngot :%v", tt.wantLive, got)
			}
		})
	}
}

// seqAddresses は start から n 個の連続したアドレスを返す
func seqAddresses(start uint16, n int) []uint16 {
	s := make([]uint16, n)
	for i := range s {
		s[i] = start + uint16(i)
	}
	return s
}

func TestAPUDMCEnableAndIRQ(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// operate は IRQ 有効・長さ 1 バイトの DMC を操作する。m は読み出しに使う
		operate  func(t *testing.T, d *apuDMC, m *dmcMemory)
		wantIRQ  bool
		wantLive bool
	}{
		{
			// 無効にすると残りバイトが 0 になり、読み出しが止まる
			name: "when disabled, bytes remaining becomes 0",
			operate: func(t *testing.T, d *apuDMC, m *dmcMemory) {
				t.Helper()
				d.writeSampleLength(0x01)
				d.setEnabled(true, true)
				d.setEnabled(false, true)
			},
			wantLive: false,
		},
		{
			// 再生中に有効にし直しても、やり直さない（残りバイトは減ったまま）
			name: "when enabled while playing, sample does not restart",
			operate: func(t *testing.T, d *apuDMC, m *dmcMemory) {
				t.Helper()
				d.writeSampleLength(0x01)
				d.setEnabled(true, true)
				runDMC(d, m, dmcLoadCycles) // ロード DMA で 1 バイト目を読む
				d.setEnabled(true, true)
				if _, ok := d.needsFetch(); ok {
					// サンプルバッファが埋まっているあいだは読まない
					t.Fatalf("wrong fetch\nwant:false (sample buffer is filled)\ngot :true")
				}
			},
			wantLive: true,
		},
		{
			// $4015 を書くと（有効・無効によらず）割り込みフラグが下りる
			name: "when $4015 is written, IRQ flag is cleared",
			operate: func(t *testing.T, d *apuDMC, m *dmcMemory) {
				t.Helper()
				d.setEnabled(true, true)
				runDMC(d, m, dmcLoadCycles) // ロード DMA で 1 バイト目を読む
				d.setEnabled(false, true)
			},
			wantIRQ: false,
		},
		{
			// $4010 で IRQ を無効にすると割り込みフラグが下りる
			name: "when IRQ is disabled by $4010, IRQ flag is cleared",
			operate: func(t *testing.T, d *apuDMC, m *dmcMemory) {
				t.Helper()
				d.setEnabled(true, true)
				runDMC(d, m, dmcLoadCycles) // ロード DMA で 1 バイト目を読む
				d.writeControl(0x0F)
			},
			wantIRQ: false,
		},
		{
			// $4010 で IRQ を有効なまま書いても割り込みフラグは下りない
			name: "when $4010 is written with IRQ enabled, IRQ flag stays",
			operate: func(t *testing.T, d *apuDMC, m *dmcMemory) {
				t.Helper()
				d.setEnabled(true, true)
				runDMC(d, m, dmcLoadCycles) // ロード DMA で 1 バイト目を読む
				d.writeControl(0x8F)
			},
			wantIRQ: true,
		},
		{
			// $4013 を書いても、再生中のサンプルの長さは変わらない
			name: "when $4013 is written while playing, current length does not change",
			operate: func(t *testing.T, d *apuDMC, m *dmcMemory) {
				t.Helper()
				d.writeSampleLength(0x01)
				d.setEnabled(true, true)
				d.writeSampleLength(0x00)
				runDMC(d, m, 54*8*20)
				if len(m.reads) != 17 {
					t.Fatalf("wrong number of reads\nwant:17\ngot :%v", len(m.reads))
				}
			},
			wantIRQ: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d := newTestDMC(0x80, 0x00)
			m := &dmcMemory{data: map[uint16]byte{}}
			tt.operate(t, d, m)
			if got := d.irqRaised(); got != tt.wantIRQ {
				t.Errorf("wrong IRQ flag\nwant:%v\ngot :%v", tt.wantIRQ, got)
			}
			if got := d.isActive(); got != tt.wantLive {
				t.Errorf("wrong active\nwant:%v\ngot :%v", tt.wantLive, got)
			}
		})
	}
}

func TestAPUDMCRegisters(t *testing.T) {
	t.Parallel()

	// docs/spec/nes/apu.md の「DMC」のレートの表（NTSC、CPU サイクル）
	rates := [16]uint16{428, 380, 340, 320, 286, 254, 226, 214, 190, 160, 142, 128, 106, 84, 72, 54}

	tests := []struct {
		name       string
		control    byte
		address    byte
		length     byte
		wantPeriod uint16
		wantAddr   uint16
		wantLength uint16
	}{
		{name: "when registers are 0, start at $C000 with 1 byte", control: 0x00, address: 0x00, length: 0x00, wantPeriod: rates[0], wantAddr: 0xC000, wantLength: 1},
		{name: "when registers are max, start at $FFC0 with 4081 bytes", control: 0x0F, address: 0xFF, length: 0xFF, wantPeriod: rates[15], wantAddr: 0xFFC0, wantLength: 4081},
	}
	for r := range rates {
		tests = append(tests, struct {
			name       string
			control    byte
			address    byte
			length     byte
			wantPeriod uint16
			wantAddr   uint16
			wantLength uint16
		}{name: fmt.Sprintf("when rate is $%X, period is %d", r, rates[r]), control: 0xC0 | byte(r), wantPeriod: rates[r], wantAddr: 0xC000, wantLength: 1})
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d := newAPUDMC()
			d.writeControl(tt.control)
			d.writeSampleAddress(tt.address)
			d.writeSampleLength(tt.length)
			if d.timerPeriod != tt.wantPeriod {
				t.Errorf("wrong period\nwant:%v\ngot :%v", tt.wantPeriod, d.timerPeriod)
			}
			if d.sampleAddress != tt.wantAddr {
				t.Errorf("wrong address\nwant:%#04x\ngot :%#04x", tt.wantAddr, d.sampleAddress)
			}
			if d.sampleLength != tt.wantLength {
				t.Errorf("wrong length\nwant:%v\ngot :%v", tt.wantLength, d.sampleLength)
			}
		})
	}
}

func TestAPUDMCWriteControlOnReload(t *testing.T) {
	t.Parallel()

	// レート $F（54 サイクル）で動かし、タイマーが入れ直す前後のサイクルで $4010 にレート $0（428 サイクル）を書く
	tests := []struct {
		name      string
		cycles    int // 書く前に進める CPU サイクル数。54 回目でタイマーが入れ直す
		wantValue uint16
	}{
		{name: "when written 1 cycle before the reload, reload with the new period", cycles: 53, wantValue: 0},
		{name: "when written on the reload cycle, reload with the new period", cycles: 54, wantValue: 427},
		{name: "when written 1 cycle after the reload, keep the old period until the next reload", cycles: 55, wantValue: 52},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			d := newAPUDMC()
			d.writeControl(0x0F)
			d.timerValue = 53
			for range tt.cycles {
				d.clockTimer()
			}
			d.writeControl(0x00)
			checkEqual(t, "timer value", tt.wantValue, d.timerValue)
			checkEqual(t, "timer period", uint16(428), d.timerPeriod)
		})
	}
}
