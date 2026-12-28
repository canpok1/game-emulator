---
paths:
  - "internal/domain/gb/apu*.go"
---

# GB の音（APU）を触るときに読む仕様

音（チャンネル・長さ・エンベロープ・スイープ・DAC・ミキサー）を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の Pan Docs を読んで確かめる。

**作業を始める前に、Read ツールで [docs/spec/gb/apu.md](../../docs/spec/gb/apu.md) を読む。** 一度読んでいれば読み直さなくてよい。

- DIV-APU（長さ・エンベロープ・スイープを進める元）を触るときは [docs/spec/gb/timer.md](../../docs/spec/gb/timer.md#div-と音div-apu) も読む
- GBC の PCM12・PCM34（各チャンネルの出力を読むレジスタ）と、倍速モードでの DIV-APU は [docs/spec/gb/cgb.md](../../docs/spec/gb/cgb.md) にある

GB の実装は、速くするために計算を先送りしている（`internal/domain/gb/bus_run.go`。何も起きない M サイクルは数えるだけにして、`catchUp` でまとめて計算する）。チャンネルの `tick` か出力を変えたら、`apu_run.go` の `quietCycles`・`skip` もそろえて変える。音の状態を見る・変えるコードを足すときは、その前に `apu.catchUp` を呼ぶ。食い違いは `machine_run_test.go` が、1 M サイクルずつ進めた結果と比べて見つける。
