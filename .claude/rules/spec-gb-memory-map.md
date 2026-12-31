---
paths:
  - "internal/domain/gb/bus*.go"
  - "internal/domain/gb/serial*.go"
---

# GB のバス（メモリマップ）を触るときに読む仕様

アドレス空間、エコー RAM、I/O レジスタの読み書きの行き先、シリアル転送、OAM DMA、VRAM・OAM を読み書きできる時間を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の Pan Docs を読んで確かめる。

**作業を始める前に、Read ツールで [docs/spec/gb/memory-map.md](../../docs/spec/gb/memory-map.md) を読む。** 一度読んでいれば読み直さなくてよい。

触るアドレスに応じて、次も読む。

- `$0000`〜`$7FFF`・`$A000`〜`$BFFF`（カートリッジ）：[docs/spec/gb/cartridge.md](../../docs/spec/gb/cartridge.md)
- `$8000`〜`$9FFF`（VRAM）・`$FE00`〜`$FE9F`（OAM）・`$FF40`〜`$FF4B`（画面のレジスタ）：[docs/spec/gb/ppu.md](../../docs/spec/gb/ppu.md)
- `$FF00`（JOYP）：[docs/spec/gb/joypad.md](../../docs/spec/gb/joypad.md)
- `$FF04`〜`$FF07`（タイマー。SB・SC のクロックのもとにもなる）：[docs/spec/gb/timer.md](../../docs/spec/gb/timer.md)
- `$FF0F`（IF）・`$FFFF`（IE）：[docs/spec/gb/cpu.md](../../docs/spec/gb/cpu.md#割り込み)
- `$FF10`〜`$FF3F`（音・波形 RAM）：[docs/spec/gb/apu.md](../../docs/spec/gb/apu.md)
- GBC で増えるレジスタ（`$FF4C`・`$FF4D`・`$FF4F`・`$FF51`〜`$FF56`・`$FF68`〜`$FF6C`・`$FF70`・`$FF72`〜`$FF77`。WRAM・VRAM のバンク、VRAM への DMA、倍速モード、パレット、赤外線など）・`$D000`〜`$DFFF`（WRAM のバンク）・シリアル転送の速さ（SC bit 1）：[docs/spec/gb/cgb.md](../../docs/spec/gb/cgb.md)

GB の実装は、速くするために計算を先送りしている（`internal/domain/gb/bus_run.go`。何も起きない M サイクルは数えるだけにして、`catchUp` でまとめて計算する）。CPU が部品（画面・音・タイマー・シリアル・カートリッジの時計）の状態を見る・変える道を足すときは、その前に `bus.catchUp` を呼び、進み方が変わる書き込みなら `bus.changed` も呼ぶ（I/O レジスタは `readIO`・`writeIO` が呼ぶ）。CPU に知らせるものや、1 M サイクルごとにバスがすることを足したら `bus.quietCycles` にも足す。シリアルの進み方を変えたら `serial_run.go` もそろえて変える（通信ケーブルでつないでいるあいだの転送は `serial_link.go` が進め、`skipQuiet` は 2 台の時刻をそろえるところを越えない）。食い違いは `machine_run_test.go` が、1 M サイクルずつ進めた結果と比べて見つける。
