---
paths:
  - "internal/domain/gb/cpu*.go"
---

# GB の CPU を触るときに読む仕様

CPU（命令・フラグ・サイクル数・割り込み・HALT・STOP・電源投入時のレジスタ）を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の Pan Docs を読んで確かめる。

**作業を始める前に、Read ツールで [docs/spec/gb/cpu.md](../../docs/spec/gb/cpu.md) を読む。** 一度読んでいれば読み直さなくてよい。

- 割り込みの発生元を触るときは、[docs/spec/gb/ppu.md](../../docs/spec/gb/ppu.md#stat-割り込み)（VBlank・STAT）、[docs/spec/gb/timer.md](../../docs/spec/gb/timer.md#tima-があふれたとき)（タイマー）、[docs/spec/gb/joypad.md](../../docs/spec/gb/joypad.md#ジョイパッド割り込み)（ジョイパッド）も読む
-  倍速モードの切り替え（SPD と STOP）と、GBC の電源投入時のレジスタは [docs/spec/gb/cgb.md](../../docs/spec/gb/cgb.md) にある
