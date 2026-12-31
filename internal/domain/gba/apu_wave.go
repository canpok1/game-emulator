package gba

// 仕様: docs/spec/gba/apu.md の「チャンネル 3」

const (
	waveLengthMax = 256
	// waveBankSize は波形 RAM の 1 つの面のバイト数、waveBankDigits は値（4 ビット）の数
	waveBankSize   = 16
	waveBankDigits = waveBankSize * 2
)

// SOUND3CNT_L のビット。
const (
	waveTwoBanks = 1 << 5
	waveBank1    = 1 << 6
	wavePlay     = 1 << 7
)

// waveForce75 は SOUND3CNT_H の、音量を 75% にするビット。
const waveForce75 = 1 << 15

// waveVolumes は、SOUND3CNT_H の bit 13〜14 ごとの音量（4 分のいくつか）。
var waveVolumes = [4]int64{0, 4, 2, 1}

// waveChannel は、波形 RAM の値を順に出すチャンネル。
type waveChannel struct {
	on        bool
	frequency uint16
	length    soundLength
	// position は次に出す値の番号（面の先頭から）、left は次に進むまでのサイクル数
	position int
	left     int64
	ram      [2][waveBankSize]byte
}

// playBank は、鳴らす面の番号を返す。CPU が読み書きするのは、もう片方の面。
func playBank(reg uint16) int {
	if reg&waveBank1 != 0 {
		return 1
	}
	return 0
}

func (c *waveChannel) readRAM(off uint32, reg uint16) uint16 {
	bank := &c.ram[1-playBank(reg)]
	return uint16(bank[off]) | uint16(bank[off+1])<<8
}

func (c *waveChannel) writeRAM(off uint32, reg, v, mask uint16) {
	bank := &c.ram[1-playBank(reg)]
	if mask&0xFF != 0 {
		bank[off] = byte(v)
	}
	if mask&0xFF00 != 0 {
		bank[off+1] = byte(v >> 8)
	}
}

// writeControl は、周波数と鳴らし始めのレジスタに書く。reg は SOUND3CNT_L。
func (c *waveChannel) writeControl(v, mask, reg uint16) {
	merge(&c.frequency, v, mask&soundFrequency)
	if mask&soundUseLength != 0 {
		c.length.used = v&soundUseLength != 0
	}
	if v&mask&soundTrigger == 0 {
		return
	}
	c.on = reg&wavePlay != 0
	c.length.trigger(waveLengthMax)
	c.position = 0
	c.left = c.interval()
}

// interval は、値を 1 つ進める間隔（サイクル数）を返す。
func (c *waveChannel) interval() int64 {
	return int64(soundFrequency+1-c.frequency) * 8
}

// run は cycles だけ進め、音の大きさの合計（大きさ × サイクル数）を返す。control は SOUND3CNT_L、level は SOUND3CNT_H。
func (c *waveChannel) run(cycles int64, control, level uint16) int64 {
	if !c.on {
		return 0
	}
	digits := waveBankDigits
	if control&waveTwoBanks != 0 {
		digits *= 2
	}
	var sum int64 // 値（0〜15） × サイクル数
	for left := cycles; left > 0; {
		n := min(left, c.left)
		sum += c.digit(playBank(control)) * n
		left -= n
		c.left -= n
		if c.left == 0 {
			c.left = c.interval()
			c.position = (c.position + 1) % digits
		}
	}
	volume := waveVolumes[level>>13&3]
	if level&waveForce75 != 0 {
		volume = 3
	}
	// 0〜15 を −15〜15 に広げて、ほかのチャンネルの音量と同じ単位にする
	return (2*sum - volumeMax*cycles) * psgLevel * volume / 4
}

// digit は、面 bank から始めたときの、いま出している値を返す。1 バイトのうち上位の 4 ビットが先。
func (c *waveChannel) digit(bank int) int64 {
	if c.position >= waveBankDigits { // 2 つの面を続けて鳴らしていて、もう片方の面に入った
		bank = 1 - bank
	}
	v := c.ram[bank][c.position%waveBankDigits/2]
	if c.position%2 == 0 {
		return int64(v >> 4)
	}
	return int64(v & 0xF)
}
