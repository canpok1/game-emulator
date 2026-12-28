---
paths:
  - "internal/domain/gb/timer*.go"
---

# GB のタイマーを触るときに読む仕様

タイマー（DIV・TIMA・TMA・TAC・タイマー割り込み）を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の Pan Docs を読んで確かめる。

**作業を始める前に、Read ツールで [docs/spec/gb/timer.md](../../docs/spec/gb/timer.md) を読む。** 一度読んでいれば読み直さなくてよい。

- DIV が音を進める DIV-APU は [docs/spec/gb/apu.md](../../docs/spec/gb/apu.md#div-apu) にある
- システムカウンタが作るシリアル転送のクロックは [docs/spec/gb/memory-map.md](../../docs/spec/gb/memory-map.md#シリアル転送) にある
- 倍速モード（DIV・TIMA が倍になる、切り替えで DIV が 0 になる）は [docs/spec/gb/cgb.md](../../docs/spec/gb/cgb.md#倍速モードspd-ff4d) にある

GB の実装は、速くするために計算を先送りしている（`internal/domain/gb/bus_run.go`。何も起きない M サイクルは数えるだけにして、`catchUp` でまとめて計算する）。タイマーの進み方か、システムカウンタから進めるものを変えたら、`timer_run.go` の `skip`・`quietCycles` もそろえて変える。食い違いは `machine_run_test.go` が、1 M サイクルずつ進めた結果と比べて見つける。
