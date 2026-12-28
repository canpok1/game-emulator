package nes

import "slices"

// 待ちループをまとめて進める。
//
// ゲームは 1 フレームの処理を終えると、割り込み（NMI など）がメモリを書き換えるのを、同じ所を回って待つことが多い。
// ループを 1 周して CPU の状態が同じに戻り、そのあいだに時間で変わるもの（PPU・APU・コントローラ）に触らず、メモリも変えていなければ、
// 次に PPU・APU が CPU に何かを知らせるまで（bus.quietCycles のあいだ）は何周しても同じなので、その周回のサイクルを一度に数える。
//
// 待つあいだに RAM の値を INC で数え続ける（乱数の種にする）ループも、数えた値がループの動きに影響しなければ、周回の数を足して同じように進める。
//
// 覚えた様子と比べるのは、bus.timeApplied が同じあいだだけ。RunFrame の終わりで必ず変わるので、フレームのあいだに外からメモリやステートを
// 書き換えられても、前の様子とは比べない。
//
// どちらも 1 命令ずつ進めるのと同じ結果になる（machine_run_test.go・idle_loop_test.go で比べる）。

// idleLoopMaxBytes は、RAM を数える待ちループとして調べる命令列の長さの上限（バイト）。
const idleLoopMaxBytes = 24

// idleLoop は、最後に後ろへ飛んだときの様子。次に後ろへ飛んだときに、同じ状態に戻ったかを比べる。
type idleLoop struct {
	cpu          cpu // PC が飛んだ先（ループの頭）を指している
	openBus      byte
	internalBus  byte
	timeApplied  uint64
	memoryWrites uint64
	// skippedCycles は bus.skippedCycles の値。timeApplied が同じあいだは 0 に戻らないので、差が 1 周のサイクル数になる
	skippedCycles int
}

// skipIdleLoop は、アドレス from の命令で後ろへ飛んだあとに呼び、待ちループを回っていれば、次の知らせの手前まで周回をまとめて進める。
func (n *nes) skipIdleLoop(from uint16) {
	b := n.bus
	if b.quietCycles == 0 {
		// 数えるだけのサイクルが切れるときは timeApplied も変わるので、残った古い様子と一致することは無い
		return
	}
	last := &n.idleLoop
	if b.timeApplied == last.timeApplied && b.openBus == last.openBus && b.internalBus == last.internalBus && *n.cpu == last.cpu {
		if counters, ok := n.idleLoopCounters(from, b.memoryWrites-last.memoryWrites); ok {
			// 1 命令は 2 サイクル以上なので、0 にはならない
			lapCycles := b.skippedCycles - last.skippedCycles
			laps := b.quietCycles / lapCycles
			b.quietCycles -= laps * lapCycles
			b.skippedCycles += laps * lapCycles
			for _, addr := range counters {
				b.ram[addr] += byte(laps) // INC と同じく 256 で一周する
			}
		}
	}
	*last = idleLoop{
		cpu:           *n.cpu,
		openBus:       b.openBus,
		internalBus:   b.internalBus,
		timeApplied:   b.timeApplied,
		memoryWrites:  b.memoryWrites,
		skippedCycles: b.skippedCycles,
	}
}

// idleLoopCounters は、いま PC にいて from の命令で戻ってきたループが、メモリを変えないか、RAM を INC で数えるだけなら、
// 数えるアドレス（bus.ram の添字）と true を返す。writes は 1 周のあいだにメモリへ書いた回数。
func (n *nes) idleLoopCounters(from uint16, writes uint64) ([]uint16, bool) {
	if writes == 0 {
		return nil, true
	}
	counters, ok := n.countingLoop(n.cpu.pc, from)
	// INC は、元の値と足した値の 2 回書く
	return counters, ok && writes == 2*uint64(len(counters))
}

// countingLoop は start から、start へ戻る命令（end のアドレスにある分岐か JMP）の手前までの命令を読み、RAM の値を INC で数えることのほかはメモリを読むだけの、
// 途中で分岐しないループなら、数えるアドレスと true を返す。数えた値を読むもの・INC の結果のフラグで分岐するもの（数えた値で動きが変わる）と、
// 知らない命令があるものは false。
// 時間で変わるアドレス（$2002 など）を読むかは見ない（読めば bus.timeApplied が変わり、呼ぶ前の比較で外れる）。
func (n *nes) countingLoop(start, end uint16) ([]uint16, bool) {
	switch opcodes[n.bus.peek(end)].mode {
	case modeRelative:
	case modeAbsolute: // JMP。JSR なら戻り先を積むので、書いた回数が合わない
	default:
		// JMP ($nnnn) や RTS は、数えた値を読んで飛ぶかもしれない
		return nil, false
	}
	if start < 0x8000 || end-start > idleLoopMaxBytes {
		// ROM のコードだけを調べる（RAM のコードは、数えることで書き換わるかもしれない）
		return nil, false
	}
	var counters, reads []uint16
	flagsFromCounter := false // N・Z が INC の結果のままか
	pc := start
	for pc < end {
		o := &opcodes[n.bus.peek(pc)]
		var addr uint16
		switch o.mode {
		case modeImplied, modeImmediate:
		case modeZeroPage:
			addr = uint16(n.bus.peek(pc + 1))
		case modeAbsolute:
			addr = uint16(n.bus.peek(pc+2))<<8 | uint16(n.bus.peek(pc+1))
		default:
			return nil, false
		}
		if addr <= 0x1FFF {
			addr &= 0x07FF
		}
		switch o.mnemonic {
		case "NOP":
		case "INC":
			if addr > 0x07FF {
				return nil, false
			}
			counters = append(counters, addr)
			flagsFromCounter = true
		case "LDA", "LDX", "LDY", "CMP", "CPX", "CPY", "BIT":
			if o.mode != modeImmediate {
				reads = append(reads, addr)
			}
			flagsFromCounter = false
		default:
			return nil, false
		}
		pc += 1 + uint16(o.mode.operandSize())
	}
	if pc != end || flagsFromCounter {
		return nil, false
	}
	for i, addr := range counters {
		if slices.Contains(reads, addr) || slices.Contains(counters[:i], addr) {
			return nil, false
		}
	}
	return counters, true
}
