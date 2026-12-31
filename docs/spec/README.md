# ハードの仕様の要約

エミュレーションの振る舞いを実装・修正するときの根拠。ハードごとにディレクトリを分ける。

| ハード | 要約 | 出典 |
|---|---|---|
| NES | [`docs/spec/nes/`](./nes/README.md) | [NESdev Wiki](https://www.nesdev.org/wiki/) |
| GB | [`docs/spec/gb/`](./gb/README.md) | [Pan Docs](https://gbdev.io/pandocs/)（命令の細部は [gbz80(7)](https://rgbds.gbdev.io/docs/gbz80.7)） |
| GBA | [`docs/spec/gba/`](./gba/README.md) | [GBATEK](https://problemkaputt.de/gbatek.htm)（届かない環境での読み方は [gba/README.md](./gba/README.md#出典の読み方)） |

## 書き方のルール

- 節ごとに出典の URL を書く
- 実機の振る舞いだけを書き、実装の現状（どこまで作ったか、既知のずれ）は書かない
- 要約に無いことは出典で確かめる。記憶だけで書かない
- ファイルを足したら、上の表と、そのコードを開いたときに要約を示す `.claude/rules/spec-*.md` の `paths` をそろえる
- 1ファイルが長くなりすぎたら（目安 400 行）、部品の中でファイルを分ける。`.claude/rules/` の指示で作業の前に丸ごと読まれるため、長いほどコンテキストを使う
- 用語・数値の表記：アドレスは `$2000` のように `$` 付きの16進数。ビットは「bit 7」のように番号で書き、bit 0 が最下位

## Claude Code での使われ方

`.claude/rules/spec-<ハード>-*.md` が、コードのパスとこの要約を結び付けている。たとえば `internal/domain/nes/ppu.go` を読む・編集すると `.claude/rules/spec-nes-ppu.md` が読み込まれ、作業の前に [nes/ppu.md](./nes/ppu.md) を読むよう指示される。

ルールから要約を `@docs/spec/nes/ppu.md` の形で取り込む（import）ことはしない。`paths` 付きのルールの中の import は、そのルールの `paths` に一致しないときでも、ほかのルールが読み込まれた時点で一緒に展開される（nes-go で Claude Code 2.1.337 を使って確かめた）。import にすると、どのファイルを開いても全部の要約が読み込まれてしまう。
