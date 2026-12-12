package gb

// 仕様: docs/spec/gb/apu.md の「共通の仕組み」

// apuLength は長さのタイマー。Pan Docs のとおり書いた値から上へ数える代わりに、止まるまでの残り（max − 書いた値）を下へ数える。
type apuLength struct {
	max     int  // 64（CH1・CH2・CH4）か 256（CH3）
	remain  int  // 止まるまでの残り。0 は切れている
	enabled bool // NRx4 の bit 6
}

// load は NRx1 の長さ v を書く。
func (l *apuLength) load(v int) {
	l.remain = l.max - v
}

// clock は 256 Hz の 1 回。有効で残りがあれば 1 減らし、0 になったら true（チャンネルを止める）を返す。
func (l *apuLength) clock() bool {
	if !l.enabled || l.remain == 0 {
		return false
	}
	l.remain--
	return l.remain == 0
}

// apuEnvelope はエンベロープ（NRx2）。reg は書いた値で、トリガーで初めの音量・方向・間隔を取り込む。
type apuEnvelope struct {
	reg    byte
	volume byte // いまの音量（0〜15）
	up     bool // トリガーで取り込んだ方向（true = 上げる）
	pace   byte // トリガーで取り込んだ間隔（0 は変えない）
	timer  byte
}

// NRx2 のビット。
const (
	envVolumeShift = 4
	envUp          = 0x08
	envPaceMask    = 0x07
	// envDACMask は DAC が入っているかを決めるビット（bit 7〜3）。
	envDACMask = 0xF8
	// apuPeriodZero は、エンベロープとスイープのタイマーが間隔 0 の代わりに使う値（docs/spec/gb/apu.md）。
	apuPeriodZero = 8
)

// dacOn は DAC が入っているか（NRx2 の bit 7〜3 のどれかが 1）。
func (e *apuEnvelope) dacOn() bool {
	return e.reg&envDACMask != 0
}

// trigger は NRx2 の値を取り込み直す。extra は、次の DIV-APU がエンベロープを進める回のとき 1（タイマーを 1 多くする。Audio Details の Obscure Behavior）。
func (e *apuEnvelope) trigger(extra byte) {
	e.volume = e.reg >> envVolumeShift
	e.up = e.reg&envUp != 0
	e.pace = e.reg & envPaceMask
	e.timer = periodOrEight(e.pace) + extra
}

// clock は 64 Hz の 1 回。間隔ごとに音量を 1 上げる / 下げる（0〜15 で止まる）。
func (e *apuEnvelope) clock() {
	if e.pace == 0 {
		return
	}
	e.timer--
	if e.timer > 0 {
		return
	}
	e.timer = e.pace
	switch {
	case e.up && e.volume < 15:
		e.volume++
	case !e.up && e.volume > 0:
		e.volume--
	}
}

// periodOrEight は、タイマーに入れる間隔 p を返す。0 は 8 として数える。
func periodOrEight(p byte) byte {
	if p == 0 {
		return apuPeriodZero
	}
	return p
}
