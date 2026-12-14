package nes

// 仕様: docs/spec/nes/apu.md

// dmcRateTable は DMC のタイマーの周期（NTSC、CPU サイクル）。docs/spec/nes/apu.md の「DMC」の表
var dmcRateTable = [16]uint16{
	428, 380, 340, 320, 286, 254, 226, 214, 190, 160, 142, 128, 106, 84, 72, 54,
}

// apuDMC は DMC（1 ビット差分の PCM）のチャンネル。
// メモリの読み出しそのものは APU が行う（needsFetch で読むアドレスを知らせ、fill で読んだ値を受け取る）
type apuDMC struct {
	irqEnabled bool
	loop       bool
	irqFlag    bool

	timerPeriod uint16 // 出力レベルを変える間隔（CPU サイクル）
	timerValue  uint16
	// timerReloaded はこの CPU サイクルでタイマーが周期を入れ直したか。同じサイクルの $4010 の書き込みは新しい周期で入れ直させる
	timerReloaded bool

	sampleAddress uint16 // $4012 から決まる開始アドレス
	sampleLength  uint16 // $4013 から決まるバイト数

	currentAddress uint16 // 次に読むアドレス
	bytesRemaining uint16 // 残りのバイト数

	sampleBuffer byte
	bufferFilled bool
	// loadDelay は $4015 でサンプルを始めてから、最初の読み出し（ロード DMA）を頼むまでに残っている
	// APU サイクルの区切り（put サイクルから get サイクルへ移る回数）。0 なら待っていない
	loadDelay byte

	shift         byte // 出力ユニットのシフトレジスタ
	bitsRemaining byte // シフトレジスタの残りのビット数（出力サイクルは 8 回の刻み）
	silence       bool // この出力サイクルで出力レベルを変えないか（始めたときにサンプルバッファが空だった）
	outputLevel   byte // 0〜127
}

// dmcLoadDelay は $4015 でサンプルを始めてからロード DMA を頼むまでに待つ、APU サイクルの区切り（put サイクルから get サイクルへ移る）の回数。
// 書き込みのサイクルの終わりの区切りも数える（put サイクルに書くと、そのサイクルの終わりが 1 回目）。
const dmcLoadDelay = 2

// newAPUDMC は DMC を作る。レジスタは 0 を書いた状態（開始アドレス $C000、長さ 1 バイト）から始める
func newAPUDMC() *apuDMC {
	return &apuDMC{
		timerPeriod:   dmcRateTable[0],
		sampleAddress: 0xC000,
		sampleLength:  1,
		bitsRemaining: 8,
		silence:       true,
	}
}

// writeControl は $4010（IL-- RRRR）。IRQ を無効にすると割り込みフラグが下りる
func (d *apuDMC) writeControl(data byte) {
	d.irqEnabled = (data & 0x80) == 0x80
	d.loop = (data & 0x40) == 0x40
	d.timerPeriod = dmcRateTable[data&0x0F]
	if d.timerReloaded {
		// タイマーが入れ直すのと同じサイクルに書くと、新しい周期で入れ直す（AccuracyCoin の DMC Reload Timing のコメント）
		d.timerValue = d.timerPeriod - 1
	}
	if !d.irqEnabled {
		d.irqFlag = false
	}
}

// writeOutputLevel は $4011（-DDD DDDD）。出力レベルを直接設定する（再生していなくても効く）
func (d *apuDMC) writeOutputLevel(data byte) {
	d.outputLevel = data & 0x7F
}

// writeSampleAddress は $4012。開始アドレス = $C000 + A × 64
func (d *apuDMC) writeSampleAddress(data byte) {
	d.sampleAddress = 0xC000 + uint16(data)*64
}

// writeSampleLength は $4013。バイト数 = L × 16 + 1
func (d *apuDMC) writeSampleLength(data byte) {
	d.sampleLength = uint16(data)*16 + 1
}

// setEnabled は $4015 の bit 4。無効にすると残りバイトが 0 になる。有効にしたとき、残りバイトが 0 ならサンプルを最初から始める。
// どちらでも割り込みフラグは下りる（$4015 を書くと下りる）
func (d *apuDMC) setEnabled(enabled bool) {
	d.irqFlag = false
	if !enabled {
		d.bytesRemaining = 0
		return
	}
	if d.bytesRemaining == 0 {
		d.restart()
		// ロード DMA は書き込みからすぐではなく、APU サイクルの区切りを 2 回待ってから頼む（AccuracyCoin の DMA + $2002 Read のコメント、TriCNES）
		d.loadDelay = dmcLoadDelay
	}
}

// clockLoadDelay は put サイクルから get サイクルへ移るたびに呼ぶ。ロード DMA の待ちを 1 つ減らす
func (d *apuDMC) clockLoadDelay() {
	if d.loadDelay > 0 {
		d.loadDelay--
	}
}

// restart は読むアドレスと残りバイトを $4012・$4013 の値に戻す
func (d *apuDMC) restart() {
	d.currentAddress = d.sampleAddress
	d.bytesRemaining = d.sampleLength
}

// needsFetch はサンプルバッファが空で残りバイトがあるとき、次に読むアドレスと true を返す。
// $4015 で始めた直後のロード DMA は、loadDelay が 0 になるまで頼まない
func (d *apuDMC) needsFetch() (uint16, bool) {
	if d.bufferFilled || d.bytesRemaining == 0 || d.loadDelay > 0 {
		return 0, false
	}
	return d.currentAddress, true
}

// fill は needsFetch のアドレスから読んだ値をサンプルバッファに入れる。
// アドレスを進め（$FFFF の次は $8000）、残りバイトを減らす。0 になったら、ループならやり直し、IRQ が有効なら割り込みフラグを立てる
func (d *apuDMC) fill(data byte) {
	d.sampleBuffer = data
	d.bufferFilled = true

	if d.currentAddress == 0xFFFF {
		d.currentAddress = 0x8000
	} else {
		d.currentAddress++
	}

	d.bytesRemaining--
	if d.bytesRemaining > 0 {
		return
	}
	if d.loop {
		d.restart()
	} else if d.irqEnabled {
		d.irqFlag = true
	}
}

// clockTimer は CPU サイクルごとに呼ぶ。timerPeriod サイクルごとに出力ユニットを 1 回刻む
func (d *apuDMC) clockTimer() {
	d.timerReloaded = false
	if d.timerValue > 0 {
		d.timerValue--
		return
	}
	d.timerValue = d.timerPeriod - 1
	d.timerReloaded = true
	d.clockOutput()
}

// clockOutput は出力ユニットを 1 回刻む。シフトレジスタの bit 0 が 1 なら出力レベルを +2、0 なら -2（0〜127 を超えない）。
// 8 回刻むと出力サイクルが終わり、サンプルバッファが空なら次の 8 回は出力レベルを変えず、そうでなければシフトレジスタへ移す
func (d *apuDMC) clockOutput() {
	if !d.silence {
		if (d.shift & 0x01) == 0x01 {
			if d.outputLevel <= 125 {
				d.outputLevel += 2
			}
		} else if d.outputLevel >= 2 {
			d.outputLevel -= 2
		}
	}
	d.shift >>= 1

	d.bitsRemaining--
	if d.bitsRemaining > 0 {
		return
	}
	d.bitsRemaining = 8
	if !d.bufferFilled {
		d.silence = true
		return
	}
	d.silence = false
	d.shift = d.sampleBuffer
	d.bufferFilled = false
}

// isActive は残りバイトが 0 より大きいか（$4015 の読み出しの bit 4）
func (d *apuDMC) isActive() bool {
	return d.bytesRemaining > 0
}

// irqRaised は DMC の割り込みフラグ（$4015 の読み出しの bit 7）
func (d *apuDMC) irqRaised() bool {
	return d.irqFlag
}

// output はミキサーへ出す値（0〜127）
func (d *apuDMC) output() byte {
	return d.outputLevel
}
