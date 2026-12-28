---
paths:
  - "internal/domain/gb/machine*.go"
---

# GB の本体（部品の同期・割り込みの配線・入力）を触るときに読む仕様

CPU・PPU・APU・タイマーを進める順番、割り込みの配線、ジョイパッドへの入力の渡し方、電源投入時の状態を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の Pan Docs を読んで確かめる。

**作業を始める前に、Read ツールで次の要約を読む。** 一度読んでいれば読み直さなくてよい。

- [docs/spec/gb/cpu.md](../../docs/spec/gb/cpu.md#割り込み)（割り込みの受け付け、電源投入時のレジスタ）
- [docs/spec/gb/ppu.md](../../docs/spec/gb/ppu.md#フレームのタイミング)（フレームのタイミング、VBlank・STAT 割り込み）
- [docs/spec/gb/timer.md](../../docs/spec/gb/timer.md)（タイマー割り込み、DIV-APU）
- [docs/spec/gb/apu.md](../../docs/spec/gb/apu.md#div-apu)（APU を進める単位、DIV-APU）
- [docs/spec/gb/joypad.md](../../docs/spec/gb/joypad.md)（ジョイパッド）
- [docs/spec/gb/memory-map.md](../../docs/spec/gb/memory-map.md#電源投入時の-io-レジスタ)（電源投入時の I/O レジスタ）
- GBC（CGB モード）の判定、倍速モードで部品ごとに進む速さ、GBC の電源投入時の値：[docs/spec/gb/cgb.md](../../docs/spec/gb/cgb.md)

GB の実装は、速くするために計算を先送りしている（`internal/domain/gb/bus_run.go`。何も起きない M サイクルは数えるだけにして、`catchUp` でまとめて計算する）。フレームの途中で部品の状態を見る・変えるコードを足すときは、その前に `bus.catchUp`（音は続けて `apu.catchUp`）を呼ぶ。`RunFrame` から返るときには先送りを残さない。食い違いは `machine_run_test.go` が、1 M サイクルずつ進めた結果と比べて見つける。
