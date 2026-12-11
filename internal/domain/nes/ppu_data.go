package nes

// 仕様: docs/spec/nes/ppu.md（PPUDATA）

// ppuDataAccess は PPUDATA（$2007）の読み書きの途中の状態。
//
// CPU の読み書きが終わる（M2 が下がる）と、PPU は次のドットから数えて 2 ドット目にアドレスバスへ v を出し、3 ドット目に書き、
// 4 ドット目に読んで読み出しバッファへ入れ、v を進める（AccuracyCoin の作者の TriCNES の PPU_DATA_StateMachine を
// 1 ドット単位にしたもの）。
// DMA で 3 ドットおきに続けて読むと、前の読み出しを終える前に次が始まる。そのため、途中の読み書きをビットで持つ
// （bit n は残り n ドットの読み書き）。
type ppuDataAccess struct {
	read  byte // 途中の読み出し
	write byte // 途中の書き込み
	value byte // 書く値
}

// ppuDataStep は 1 ドットでする PPUDATA の処理。
type ppuDataStep struct {
	ale       bool // アドレスバスに v を出す
	write     bool
	read      bool
	increment bool // v を進める
}

const (
	// ppuDataAccessDots は、CPU が PPUDATA を読み書きしてから、PPU が読んで v を進めるまでのドット数。
	// CPU の読み書きの位置（サイクルの 2 ドット目と 3 ドット目のあいだ）は、実機の M2 が下がる時点より約 2 ドット前なので、
	// その 2 ドットと、M2 が下がってからの 4 ドットを足す
	ppuDataAccessDots = 6
	// ppuVUpdateDots は、$2006 の 2 回目の書き込みから t を v へ写すまでのドット数（TriCNES の PPU_Update2006Delay）
	ppuVUpdateDots = 4

	ppuDataStepALE   = 1 << 2 // 残り 2 ドットでアドレスを出す
	ppuDataStepWrite = 1 << 1 // 残り 1 ドットで書く
	ppuDataStepLast  = 1 << 0 // 残り 0 ドットで読み、v を進める
)

// startDataAccess は pending（read か write）に読み書きを足す。
func startDataAccess(pending *byte) {
	*pending |= 1 << ppuDataAccessDots
}

// next はドットを 1 つ進め、そのドットでする処理を返す。
func (d *ppuDataAccess) next() ppuDataStep {
	d.read >>= 1
	d.write >>= 1
	return ppuDataStep{
		ale:       (d.read|d.write)&ppuDataStepALE != 0,
		write:     d.write&ppuDataStepWrite != 0,
		read:      d.read&ppuDataStepLast != 0,
		increment: (d.read|d.write)&ppuDataStepLast != 0,
	}
}
