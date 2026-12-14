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
