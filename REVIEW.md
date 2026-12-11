# レビューの指示

game-emulator（Go で書いた、複数のゲーム機に対応したエミュレータ）の変更をレビューするときの観点。Claude Code の `/code-review` と、自己レビュー用のエージェント（.claude/agents/）がこのファイルを読む。`/code-review` はデフォルトブランチ（main）にマージされたこのファイルを読むので、変更はマージしてから効く。自己レビューの進め方は docs/development/review.md にある。

## 重要度

- **必ず直す**：エミュレーションの誤り（実機と違う振る舞い）、層の依存の向きの破り方（docs/development/architecture.md）、振る舞いを変えたのにテストが無い、市販 ROM やその中身・作品名が入っている
- **直したほうがよい**：docs/development/ のルールから外れた書き方、テストの書き方の不備、ドキュメントの更新漏れ
- **気になる点**：命名や書き方の好み。1回のレビューで5件まで

## 報告しないもの

- CI と `make check`・`make test` が検出するもの：フォーマット（gofmt・goimports）、golangci-lint の指摘（depguard・forbidigo・sloglint・wrapcheck・errorlint・ruleguard・revive・thelper・tparallel・基本セット）、govulncheck、`go.mod` / `go.sum` の整理、ROM の置き場所（test/rules/）、PR タイトルの形、PR のチェックリスト
- 変更していない行にある既存の違反
- テスト用 ROM（test/roms/ 配下のバイナリと、照合用のログ）

## コーディング規約の観点

coding-rule-reviewer エージェントが見る。根拠は docs/development/coding-rules.md と docs/development/architecture.md。

- エラー：下位のエラーを文脈を付けて `%w` で包んでいるか。同じパッケージの中の `return err`（wrapcheck が見ない）で文脈が失われていないか。メッセージは英語で `failed to <動詞>, <理由>; <名前>: <値>` の形か
- 文言の言語：エラー・ログは英語、画面に出す文言は日本語か
- ログ：1命令ごとに呼ばれる場所や重いログを `Enabled` で囲んでいるか
- 置き場所：パッケージを細かく分けすぎていないか（nes・gb・emulator は1パッケージで、部品はファイルで分ける）。ポートの interface を使うドメインのパッケージに置いているか。新しいパッケージの依存の向きが architecture.md と .golangci.yml の depguard にそろっているか。`cmd/` が組み立て以外の処理を持っていないか
- 命名：公開する識別子のコメントが、何をするかを説明しているか
- オプション名：利用者が打つオプション名が、名前だけで何をするか・何についての値かが分かるか（coding-rules.md の「コマンドのオプション名」）。分かりづらい名前は「気になる点」ではなく「直したほうがよい」として、より分かる名前を出す

## テストの観点

test-reviewer エージェントが見る。根拠は docs/development/testing.md。

- 振る舞いを変える変更（バグ修正・機能追加）に、それを確かめるテストがあるか。バグ修正なら、修正前に落ちるテストか
- 単体テストはテーブル駆動で、ケース名が英語の `when <条件>, <期待する結果>` の形か。失敗メッセージに want と got が出るか
- テストのパッケージ名が、同じディレクトリの既存テストとそろっているか
- テスト用 ROM を足したとき、ライセンスが明記されたものか自作のものか。自作ならソースも置いているか

## ドキュメントの観点

doc-sync-reviewer エージェントが見る。

- パッケージ構成・依存の向き・コマンド・Makefile・CI・ルールを変えたのに、docs/development/、.claude/CLAUDE.md、.claude/rules/、README.md、docs/usage/（使い方）、このファイルが古いままになっていないか
- PR タイトルの種別の一覧（.github/pr-title-types.txt、docs/development/contributing.md の表、.goreleaser.yaml の changelog）が食い違っていないか
- ドキュメント同士で食い違いやリンク切れがないか
- docs/spec/ を変えたとき、docs/spec/README.md の「書き方のルール」（節ごとに出典の URL がある、実装の現状を書かない）に沿っているか。表と `.claude/rules/spec-*.md` の `paths` がそろっているか
- ドキュメント・コメントが日本語で書かれているか

## ハードの仕様の観点

`/code-review` がバグを探すときに見るほか、spec-reviewer エージェントが見る。実機の振る舞いと合っているかを見る。

**根拠はまず docs/spec/<ハード>/ の仕様要約にする。** 変更したコードが要約の記述と食い違っていないかを確かめ、指摘には要約の該当箇所（`docs/spec/<ハード>/<ファイル>.md` の節）と、要約の「出典」の URL を添える。要約に書いていないことは出典で確かめる。要約そのものが誤っていると判断したときは、コードではなく要約の修正を指摘する。

| 差分のパス | 要約 | 出典 |
|---|---|---|
| `internal/domain/nes/` | `docs/spec/nes/` | NESdev Wiki（https://www.nesdev.org/wiki/） |
| `internal/domain/gb/` | `docs/spec/gb/` | Pan Docs（https://gbdev.io/pandocs/） |

- CPU：フラグの更新、サイクル数（ページをまたぐとき・分岐が成立したときの追加）、スタックの扱い、割り込み
- メモリマップ：ミラーリングのアドレス計算、範囲外アクセス、I/O レジスタの読み書きの行き先
- 画面（PPU）：レジスタの読み書きの副作用、スキャンライン・ドットのタイミング、割り込みの発生条件
- カートリッジ：ヘッダの各ビット、マッパー・MBC のバンク切り替え
- テストの期待値が docs/spec/ の記述と食い違っていないか（誤った期待値のテストは、誤った振る舞いを固定してしまう）

## 指摘の書き方

- 指摘ごとに、重要度・場所（`ファイル:行`）・内容（何が問題か、どう直すとよいか）を書く
- 振る舞いについての指摘は、名前からの推測ではなくコードの `ファイル:行` を根拠にする。推測で指摘するときは「推測」と明記する
