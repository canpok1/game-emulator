---
paths:
  - "internal/domain/gb/joypad*.go"
---

# GB のジョイパッドを触るときに読む仕様

ジョイパッド（JOYP・ジョイパッド割り込み）を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の Pan Docs を読んで確かめる。

**作業を始める前に、Read ツールで [docs/spec/gb/joypad.md](../../docs/spec/gb/joypad.md) を読む。** 一度読んでいれば読み直さなくてよい。
