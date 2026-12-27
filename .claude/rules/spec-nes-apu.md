---
paths:
  - "internal/domain/nes/apu*.go"
---

# NES の APU を触るときに読む仕様

APU（`$4000`〜`$4013`・`$4015`・`$4017`、フレームカウンタ、長さカウンタ、各チャンネル）を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の NESdev Wiki を読んで確かめる。

**作業を始める前に、Read ツールで [docs/spec/nes/apu.md](../../docs/spec/nes/apu.md) を読む。** 一度読んでいれば読み直さなくてよい。

- フレーム IRQ・DMC IRQ は CPU の IRQ（レベルで受ける）につながる：[docs/spec/nes/cpu.md](../../docs/spec/nes/cpu.md#割り込み)

APU の 1 サイクルの処理（`apu.go` の `step` から呼ぶもの）を変えたら、同じ結果をまとめて計算する `apu_run.go`（`quietCycles`・`skip` など）もそろえて変える。CPU に知らせるものを足したら `cyclesToNextEvent` に、遅れて効くものを足したら `settled` にも足す。APU の状態を直接見る・変えるコードを足すときは、その前に `catchUp` を呼ぶ。食い違いは `apu_run_test.go` が 1 サイクルずつ進めた結果と比べて見つける。
