package gb

// 仕様: docs/spec/gb/apu.md の「CH4 ノイズ」

// NR43 のビット。
const (
	noiseShiftShift = 4
	noiseShort      = 0x08
	noiseDivMask    = 0x07
	// noiseNoClockShift は、これ以上のシフトでは LFSR を進めない。
	noiseNoClockShift = 14
	// noiseLengthMask は NR41 の長さ（bit 5〜0）。
	noiseLengthMask = 0x3F
)

// noiseDivisors は NR43 の分周ごとの、LFSR を進める間隔（M サイクル、シフト 0 のとき）。
// 262144 Hz（16 ドット = 4 M サイクル）× 分周で、分周 0 は 0.5 として扱う。
var noiseDivisors = [8]uint32{2, 4, 8, 12, 16, 20, 24, 28}

// apuNoise はノイズのチャンネル（CH4）。
type apuNoise struct {
	active   bool
	length   apuLength
	envelope apuEnvelope
	poly     byte   // NR43
	timer    uint32 // 次に LFSR を進めるまでの M サイクル数
	lfsr     uint16
	out      byte // 最後に押し出したビット（ずらす前の bit 0）。トリガーで 0
}

// newAPUNoise は APU の電源を入れた直後の CH4 を作る。
func newAPUNoise() apuNoise {
	return apuNoise{length: apuLength{max: 64}}
}

// writeEnvelope は NR42 を書く。DAC が切れたらチャンネルも止まる。
func (n *apuNoise) writeEnvelope(v byte) {
	n.envelope.reg = v
	if !n.envelope.dacOn() {
		n.active = false
	}
}

// interval は LFSR を進める間隔（M サイクル）。
func (n *apuNoise) interval() uint32 {
	return noiseDivisors[n.poly&noiseDivMask] << (n.poly >> noiseShiftShift)
}

// trigger はチャンネルをトリガーする。LFSR を 0 にする。
func (n *apuNoise) trigger() {
	n.lfsr = 0
	n.out = 0
	n.timer = n.interval()
	n.active = n.envelope.dacOn()
}

// tick は 1 M サイクル進める。
func (n *apuNoise) tick() {
	if !n.active {
		return
	}
	n.timer--
	if n.timer > 0 {
		return
	}
	n.timer = n.interval()
	if n.poly>>noiseShiftShift >= noiseNoClockShift {
		return
	}
	// bit 0 と bit 1 が同じなら 1 を bit 15（7 ビットのときは bit 7 にも）に入れ、右へ 1 つずらす
	bit := ^(n.lfsr ^ n.lfsr>>1) & 1
	n.lfsr = n.lfsr&0x7FFF | bit<<15
	if n.poly&noiseShort != 0 {
		n.lfsr = n.lfsr&^0x80 | bit<<7
	}
	n.out = byte(n.lfsr & 1)
	n.lfsr >>= 1
}

// output はデジタルの出力（0〜15）。押し出したビットが 1 なら音量、0 なら 0（Audio Registers の NR43 の節）。
func (n *apuNoise) output() byte {
	if !n.active || n.out == 0 {
		return 0
	}
	return n.envelope.volume
}
