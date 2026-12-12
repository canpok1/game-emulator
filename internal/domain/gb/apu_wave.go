package gb

// 仕様: docs/spec/gb/apu.md の「CH3 波形」

const (
	// waveRAMStart は波形 RAM（16 バイト、4 ビットのサンプル 32 個）の先頭のアドレス。
	waveRAMStart = 0xFF30
	waveRAMSize  = 16
	// waveTicksPerMCycle は、CH3 の周期のカウンタ（2097152 Hz）が 1 M サイクルに進む回数。
	waveTicksPerMCycle = 2
	// waveDACOn は NR30 の DAC を入れるビット。
	waveDACOn = 0x80
	// waveLevelShift・waveLevelMask は NR32 の音量（bit 6〜5）。
	waveLevelShift = 5
	waveLevelMask  = 0x03
)

// waveLevelShifts は NR32 の音量ごとに、サンプルを右へずらす量（00 = 消す。4 ずらすと 0 になる）。
var waveLevelShifts = [4]byte{4, 0, 1, 2}

// apuWave は波形のチャンネル（CH3）。
type apuWave struct {
	active bool
	dacOn  bool // NR30 の bit 7
	length apuLength
	level  byte   // NR32 の bit 6〜5
	period uint16 // 周期の値（NR33・NR34）
	timer  uint16 // 次にサンプルを読むまでの 2097152 Hz の回数
	index  byte   // いまのサンプルの番号（0〜31）
	sample byte   // 最後に読んだサンプル（バッファ）。APU の電源を入れると 0
	ram    [waveRAMSize]byte

	// readNow は、この M サイクルに波形 RAM を読んだこと（鳴っているあいだ CPU が波形 RAM を使えるのはこの M サイクルだけ）
	readNow bool
}

// newAPUWave は APU の電源を入れた直後の CH3 を作る。波形 RAM は ram のまま（電源で消えない）。
func newAPUWave(ram [waveRAMSize]byte) apuWave {
	return apuWave{length: apuLength{max: 256}, ram: ram}
}

// writeDAC は NR30 を書く。DAC が切れたらチャンネルも止まる。
func (w *apuWave) writeDAC(v byte) {
	w.dacOn = v&waveDACOn != 0
	if !w.dacOn {
		w.active = false
	}
}

// trigger はチャンネルをトリガーする。サンプルの番号を 0 に戻すが、バッファは読み直さない（次に読むのはサンプル 1）。
// 鳴っているあいだにトリガーすると波形 RAM の先頭が書き換わる DMG の動き（Audio Details の Obscure Behavior）は真似ない。
func (w *apuWave) trigger() {
	w.timer = apuPeriodMax + 1 - w.period
	w.index = 0
	w.active = w.dacOn
}

// tick は 1 M サイクル進める。
func (w *apuWave) tick() {
	w.readNow = false
	if !w.active {
		return
	}
	for range waveTicksPerMCycle {
		w.timer--
		if w.timer > 0 {
			continue
		}
		w.timer = apuPeriodMax + 1 - w.period
		w.index = (w.index + 1) & 31
		b := w.ram[w.index/2]
		if w.index%2 == 0 {
			b >>= 4
		}
		w.sample = b & 0x0F
		w.readNow = true
	}
}

// output はデジタルの出力（0〜15）。トリガーしてもバッファは消えないので、次に読むまで前のサンプルを出す。
func (w *apuWave) output() byte {
	if !w.active {
		return 0
	}
	return w.sample >> waveLevelShifts[w.level]
}

// readRAM は CPU が波形 RAM addr を読む。鳴っているあいだは、CH3 が読んだ M サイクルなら CH3 が読んだバイト、ほかは $FF。
func (w *apuWave) readRAM(addr uint16) byte {
	if !w.active {
		return w.ram[addr-waveRAMStart]
	}
	if !w.readNow {
		return openBus
	}
	return w.ram[w.index/2]
}

// writeRAM は CPU が波形 RAM addr に書く。鳴っているあいだは、CH3 が読んだ M サイクルなら CH3 が読んだバイトに書き、ほかは無視する。
func (w *apuWave) writeRAM(addr uint16, v byte) {
	switch {
	case !w.active:
		w.ram[addr-waveRAMStart] = v
	case w.readNow:
		w.ram[w.index/2] = v
	}
}
