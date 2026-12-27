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
	// disableDelay は $4015 で無効にしてから、残りバイトを 0 にするまでに残っている CPU サイクル。0 なら待っていない。
	// 待っているあいだも DMA は続く（$4015 の読み出しの bit 4 はすぐ 0 になる）
	disableDelay byte
	// implicitAbortArmed は、タイマーが周期を入れ直す少し前（dmcImplicitAbortLeadGet・Put）に $4015 で有効にしたか。
	// 次に出力サイクルが終わったとき残りバイトが 0 なら、1 サイクルだけの DMA（oneCycleDMA）を頼む。
	// その出力サイクルが終わるまで、無効にしても $4010 を書いても残る（TriCNES の APU_SetImplicitAbortDMC4015 と同じ）
	implicitAbortArmed bool
	// oneCycleDMA は、読み出しをせず CPU を 1 サイクル止めるだけの DMA（Implicit DMA Abort）を頼んでいるか。
	// サイクル N のタイマーで立ち、サイクル N+1 の APU を進める頭（clearOneCycleDMA）で下りる。そのあいだにバスが見るのは
	// サイクル N+1 の CPU のアクセスの前だけ。読み出しならバスの serviceDMA が CPU を 1 サイクル止め、そのサイクルで下りるので
	// DMA は読み出しまで進まない。書き込みなら serviceDMA は呼ばれず、DMA は起きない
	oneCycleDMA bool

	shift         byte // 出力ユニットのシフトレジスタ
	bitsRemaining byte // シフトレジスタの残りのビット数（出力サイクルは 8 回の刻み）
	silence       bool // この出力サイクルで出力レベルを変えないか（始めたときにサンプルバッファが空だった）
	outputLevel   byte // 0〜127
}

// dmcLoadDelay は $4015 でサンプルを始めてからロード DMA を頼むまでに待つ、APU サイクルの区切り（put サイクルから get サイクルへ移る）の回数。
// 書き込みのサイクルの終わりの区切りも数える（put サイクルに書くと、そのサイクルの終わりが 1 回目）。
const dmcLoadDelay = 2

// dmcDisableDelayGet・dmcDisableDelayPut は、$4015 で DMC を無効にしてから残りバイトが 0 になるまでの CPU サイクル数
// （書いたサイクルは数えない）。get・put どちらに書いても、書いたサイクルを含む APU サイクルの次の APU サイクルの終わりになる。
// 書いたのと同じ APU サイクルでタイマーが周期を入れ直すときは、dmcDisableDelayOnTimerReload だけさらに遅れる（Explicit DMA Abort）。
// 待っているあいだに始まった DMA は、残りバイトが 0 になったところで止まる（バスの serviceDMA が毎サイクル needsFetch を見直す）。
const (
	dmcDisableDelayGet           = 3
	dmcDisableDelayPut           = 2
	dmcDisableDelayOnTimerReload = 2 // CPU サイクル（1 APU サイクル）
)

// dmcImplicitAbortLeadGet・dmcImplicitAbortLeadPut は、$4015 で有効にしてからタイマーが周期を入れ直すまでの CPU サイクル数
// （書いたサイクルは数えず、入れ直すサイクルを数える。cyclesUntilTimerReload）がこの値だと、
// その入れ直しで出力サイクルが終わったときに中止される DMA が起きうる（Implicit DMA Abort）。
// get・put どちらに書いても、書いたサイクルを含む APU サイクルから 4 APU サイクル後の get サイクルで入れ直すとき。
const (
	dmcImplicitAbortLeadGet = 8
	dmcImplicitAbortLeadPut = 7
)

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

// setEnabled は $4015 の bit 4。writeOnGet は書いたサイクルが get サイクルか。書いたサイクルのタイマーは進めたあとに呼ぶ。
// 無効にすると、少し遅れて（dmcDisableDelayGet・Put）残りバイトが 0 になる。待っているあいだにもう一度無効にすると、待ちを数え直す。
// 有効にしたとき、残りバイトが 0 ならサンプルを最初から始める。無効にするのを待っていたら取り消す。
// どちらでも割り込みフラグは下りる（$4015 を書くと下りる）
func (d *apuDMC) setEnabled(enabled, writeOnGet bool) {
	d.irqFlag = false
	if !enabled {
		if d.bytesRemaining > 0 {
			d.disableDelay = d.disableDelayAfterWrite(writeOnGet)
		}
		return
	}
	d.disableDelay = 0
	lead := uint16(dmcImplicitAbortLeadPut)
	if writeOnGet {
		lead = dmcImplicitAbortLeadGet
	}
	if d.cyclesUntilTimerReload() == lead {
		d.implicitAbortArmed = true
	}
	if d.bytesRemaining == 0 {
		d.restart()
		// ロード DMA は書き込みからすぐではなく、APU サイクルの区切りを 2 回待ってから頼む（AccuracyCoin の DMA + $2002 Read のコメント、TriCNES）
		d.loadDelay = dmcLoadDelay
	}
}

// disableDelayAfterWrite は $4015 で無効にしてから残りバイトを 0 にするまでの CPU サイクル数。
func (d *apuDMC) disableDelayAfterWrite(writeOnGet bool) byte {
	delay := byte(dmcDisableDelayPut)
	if writeOnGet {
		delay = dmcDisableDelayGet
	}
	if d.timerReloadsInAPUCycle(writeOnGet) {
		// DMA を起こしうる入れ直しと重なると、その DMA は止めない（TriCNES の Explicit abort）
		delay += dmcDisableDelayOnTimerReload
	}
	return delay
}

// cyclesUntilTimerReload は、いまの CPU サイクルのあと何サイクル目にタイマーが周期を入れ直すか。
// いまのサイクルのタイマー（clockTimer）を進めたあとに呼ぶ。
func (d *apuDMC) cyclesUntilTimerReload() uint16 {
	return d.timerValue + 1
}

// timerReloadsInAPUCycle は、いまの CPU サイクル（get なら onGet）を含む APU サイクルでタイマーが周期を入れ直すか。
// いまのサイクルのタイマー（clockTimer）を進めたあとに呼ぶ。入れ直すと timerValue は timerPeriod - 1 になり、
// 次のサイクルで timerPeriod - 2 になる（$4010 で周期を変えた直後はこの関係が崩れ、前のサイクルの入れ直しを見落とすことがある）。
func (d *apuDMC) timerReloadsInAPUCycle(onGet bool) bool {
	if d.timerReloaded {
		return true
	}
	if onGet {
		return d.cyclesUntilTimerReload() == 1 // 次の put サイクルで入れ直す
	}
	return d.timerValue == d.timerPeriod-2 // 前の get サイクルで入れ直した
}

// clearOneCycleDMA は CPU サイクルの頭（APU を進める前）で呼ぶ。1 サイクルだけの DMA を下ろす
func (d *apuDMC) clearOneCycleDMA() {
	d.oneCycleDMA = false
}

// clockDisableDelay は CPU サイクルの終わりで呼ぶ。無効にするのを待っていて、待ちが終わったら残りバイトを 0 にする
func (d *apuDMC) clockDisableDelay() {
	if d.disableDelay == 0 {
		return
	}
	d.disableDelay--
	if d.disableDelay == 0 {
		d.bytesRemaining = 0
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

// needsFetch は DMA を頼んでいるとき、次に読むアドレスと true を返す。頼むのは、サンプルバッファが空で残りバイトがあるときと、
// 1 サイクルだけの DMA（oneCycleDMA。残りバイトが 0 でも頼み、1 サイクルで下りるのでバスは読み出しまで進まない）のとき。
// $4015 で始めた直後のロード DMA は、loadDelay が 0 になるまで頼まない
func (d *apuDMC) needsFetch() (uint16, bool) {
	if d.oneCycleDMA {
		return d.currentAddress, true
	}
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

// clockTimer は CPU サイクルごとに呼ぶ。timerPeriod サイクルごとに出力ユニットを 1 回刻む。
// 出力レベルが変わったときだけ true を返す
func (d *apuDMC) clockTimer() bool {
	d.timerReloaded = false
	if d.timerValue > 0 {
		d.timerValue--
		return false
	}
	d.timerValue = d.timerPeriod - 1
	d.timerReloaded = true
	before := d.outputLevel
	d.clockOutput()
	return d.outputLevel != before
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
	if d.implicitAbortArmed {
		// 有効にした直後のロード DMA で最後のバイトを読み終えていると、残りバイトが 0 でも 1 サイクルだけの DMA が起きる
		d.implicitAbortArmed = false
		d.oneCycleDMA = d.bytesRemaining == 0
	}
	if !d.bufferFilled {
		d.silence = true
		return
	}
	d.silence = false
	d.shift = d.sampleBuffer
	d.bufferFilled = false
}

// isActive は残りバイトが 0 より大きく、無効にするのを待っていないか（$4015 の読み出しの bit 4）
func (d *apuDMC) isActive() bool {
	return d.bytesRemaining > 0 && d.disableDelay == 0
}

// irqRaised は DMC の割り込みフラグ（$4015 の読み出しの bit 7）
func (d *apuDMC) irqRaised() bool {
	return d.irqFlag
}

// output はミキサーへ出す値（0〜127）
func (d *apuDMC) output() byte {
	return d.outputLevel
}
