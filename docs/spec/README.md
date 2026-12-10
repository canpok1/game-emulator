# ハードの仕様の要約

エミュレーションの振る舞いを実装・修正するときの根拠。ハードごとにディレクトリを分ける。

| ハード | 要約 | 出典 |
|---|---|---|
| NES | `docs/spec/nes/`（NES の移植で nes-go の `docs/spec/` から移す） | [NESdev Wiki](https://www.nesdev.org/wiki/) |
| GB | `docs/spec/gb/`（GB に着手するときに書く） | [Pan Docs](https://gbdev.io/pandocs/) |

## 書き方のルール

- 節ごとに出典の URL を書く
- 実機の振る舞いだけを書き、実装の現状（どこまで作ったか、既知のずれ）は書かない
- 要約に無いことは出典で確かめる。記憶だけで書かない
- ファイルを足したら、上の表と、そのコードを開いたときに要約を示す `.claude/rules/spec-*.md` の `paths` をそろえる
