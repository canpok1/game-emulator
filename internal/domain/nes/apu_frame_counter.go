package nes

// 仕様: docs/spec/nes/apu.md

// フレームカウンタのステップの CPU サイクル（NTSC）。docs/spec/nes/apu.md の「フレームカウンタ（$4017）」
const (
	frameStep1Cycle         = 7457
	frameStep2Cycle         = 14913
	frameStep3Cycle         = 22371
	frameFourStepIRQ1Cycle  = 29828 // 4 ステップのモード：割り込みフラグを立てる
	frameFourStepStep4Cycle = 29829 // 4 ステップのモード：ステップ 4（割り込みフラグも立てる）
	frameFourStepEndCycle   = 29830 // 4 ステップのモード：割り込みフラグを立て、0 に戻る
	frameFiveStepStep5Cycle = 37281 // 5 ステップのモード：ステップ 5
	frameFiveStepEndCycle   = 37282 // 5 ステップのモード：0 に戻る
)

// apuFrameClock はフレームカウンタが 1 CPU サイクルで出す刻み
type apuFrameClock struct {
	quarter bool // 四分フレーム：エンベロープ・三角波の線形カウンタ
	half    bool // 半フレーム：長さカウンタ・スイープ
}

// apuFrameCounter は APU のフレームカウンタ（$4017）
type apuFrameCounter struct {
	fiveStep   bool // M: false なら 4 ステップ、true なら 5 ステップ
	irqInhibit bool // I: true ならフレーム割り込みを禁止する
	irqFlag    bool // フレーム割り込みフラグ
	// irqClearPending は $4015 を読んで、次の get サイクルの頭でフレーム割り込みフラグを下ろすのを待っている
	irqClearPending bool

	cycle int // ステップの位置（シーケンスの頭から数えた CPU サイクル）

	writeDelay int  // $4017 の書き込みが効くまでの残りサイクル。0 なら書き込みは保留されていない
	writeValue byte // 保留している $4017 の値
}

// newAPUFrameCounter は電源投入時の状態（$4017 = 0：4 ステップ、割り込み許可）のフレームカウンタを作る
func newAPUFrameCounter() *apuFrameCounter {
	return &apuFrameCounter{}
}

// write は $4017 の書き込み。I は書いた時点で効き、I = 1 なら割り込みフラグも下りる。
// モードとステップの位置のリセットは、put サイクルで書いたら 3、get サイクルで書いたら 4 CPU サイクル後に効く。
// getCycle は書き込んだ CPU サイクルが get サイクル（APU サイクルの前半）か
func (f *apuFrameCounter) write(data byte, getCycle bool) {
	f.irqInhibit = (data & 0x40) == 0x40
	if f.irqInhibit {
		f.irqFlag = false
	}

	f.writeValue = data
	if getCycle {
		f.writeDelay = 4
	} else {
		f.writeDelay = 3
	}
}

// step は 1 CPU サイクル進め、そのサイクルで出す刻みを返す
func (f *apuFrameCounter) step() apuFrameClock {
	var clock apuFrameClock

	if f.writeDelay > 0 {
		f.writeDelay--
		if f.writeDelay == 0 {
			f.fiveStep = (f.writeValue & 0x80) == 0x80
			f.cycle = 0
			if f.fiveStep {
				// 5 ステップのモードで書いたときは、すぐに1回駆動する
				clock.quarter = true
				clock.half = true
			}
			return clock
		}
	}

	f.cycle++

	switch f.cycle {
	case frameStep1Cycle, frameStep3Cycle:
		clock.quarter = true
	case frameStep2Cycle:
		clock.quarter = true
		clock.half = true
	}

	if f.fiveStep {
		switch f.cycle {
		case frameFiveStepStep5Cycle:
			clock.quarter = true
			clock.half = true
		case frameFiveStepEndCycle:
			f.cycle = 0
		}
		return clock
	}

	switch f.cycle {
	case frameFourStepIRQ1Cycle:
		f.irqFlag = true
	case frameFourStepStep4Cycle:
		clock.quarter = true
		clock.half = true
		f.irqFlag = true
	case frameFourStepEndCycle:
		// 割り込みを禁止していても、前の 2 サイクルはフラグが立つ（$4015 の bit 6 で見える）。この 3 サイクル目で I に合わせる
		// （AccuracyCoin の Frame Counter IRQ のコメント、TriCNES）
		f.irqFlag = !f.irqInhibit
		f.cycle = 0
	}
	return clock
}

// irqFlagSet はフレーム割り込みフラグ（$4015 の bit 6）
func (f *apuFrameCounter) irqFlagSet() bool {
	return f.irqFlag
}

// irqRaised は CPU へ IRQ を出しているか。割り込みを禁止（I = 1）していると、フラグが立っていても出さない
func (f *apuFrameCounter) irqRaised() bool {
	return f.irqFlag && !f.irqInhibit
}

// requestIRQClear は $4015 の読み出し。フレーム割り込みフラグは読んだ時点では下りず、次の get サイクルの頭で下りる
// （AccuracyCoin の Frame Counter IRQ のコメント。get サイクルで読むと、続く put サイクルの読み出しではまだ立っている）
func (f *apuFrameCounter) requestIRQClear() {
	f.irqClearPending = true
}

// clearPendingIRQFlag は get サイクルの頭で、step より前に呼ぶ。$4015 を読んでいたら、フレーム割り込みフラグを下ろす。
// $4017 の I = 1 の書き込みでフラグが下りても予約は残るが、下ろすだけなので結果は同じ
func (f *apuFrameCounter) clearPendingIRQFlag() {
	if f.irqClearPending {
		f.irqFlag = false
		f.irqClearPending = false
	}
}
