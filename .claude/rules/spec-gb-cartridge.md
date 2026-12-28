---
paths:
  - "internal/domain/gb/cartridge*.go"
---

# GB のカートリッジを触るときに読む仕様

カートリッジ（ヘッダ・ROM の判定・MBC1・MBC3 と時計・MBC5・外部 RAM）を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の Pan Docs を読んで確かめる。

**作業を始める前に、Read ツールで [docs/spec/gb/cartridge.md](../../docs/spec/gb/cartridge.md) を読む。** 一度読んでいれば読み直さなくてよい。

- GBC のフラグ（`$0143`）で GBC が動きを変えるところは [docs/spec/gb/cgb.md](../../docs/spec/gb/cgb.md#cgb-モードと互換モード) にある

GB の実装は、速くするために計算を先送りしている（`internal/domain/gb/bus_run.go`。何も起きない M サイクルは数えるだけにして、`catchUp` でまとめて計算する）。時計の進み方か、1 M サイクルごとにカートリッジがすることを変えるときは `cartridge.advance` に入れる。CPU に知らせるものを足したら `bus.quietCycles` にも足す。食い違いは `machine_run_test.go` が、1 M サイクルずつ進めた結果と比べて見つける。
