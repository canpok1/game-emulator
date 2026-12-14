---
paths:
  - "internal/domain/gb/apu*.go"
---

# GB の音（APU）を触るときに読む仕様

音（チャンネル・長さ・エンベロープ・スイープ・DAC・ミキサー）を実装・修正・レビューするときは、次の仕様要約に従う。要約と食い違う実装にしない。要約で判断がつかないときは、要約の「出典」の Pan Docs を読んで確かめる。

**作業を始める前に、Read ツールで [docs/spec/gb/apu.md](../../docs/spec/gb/apu.md) を読む。** 一度読んでいれば読み直さなくてよい。

- DIV-APU（長さ・エンベロープ・スイープを進める元）を触るときは [docs/spec/gb/timer.md](../../docs/spec/gb/timer.md#div-と音div-apu) も読む
-  GBC の PCM12・PCM34（各チャンネルの出力を読むレジスタ）と、倍速モードでの DIV-APU は [docs/spec/gb/cgb.md](../../docs/spec/gb/cgb.md) にある
