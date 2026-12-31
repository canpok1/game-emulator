- 日本語で回答してください。

## プロジェクト概要

game-emulator は Go で書く、複数のゲーム機に対応したエミュレータ。NES（ファミコン）と GB（ゲームボーイ、白黒とカラー）を動かす。GBA（ゲームボーイアドバンス）は作っている途中。NES は [canpok1/nes-go](https://github.com/canpok1/nes-go) から移植する。
進め方は [docs/development/roadmap.md](../docs/development/roadmap.md) を参照する。

## CLAUDE.md の方針

- このファイルはできるだけシンプルに保つ
- 詳細なルールは `docs/development/` に置き、ここからリンクする
- 特定のファイルを編集するときだけ必要なルールは `.claude/rules/` に置く（`paths` に一致するファイルを扱うときに読み込まれる）

## 参照するドキュメント

| 内容 | ドキュメント |
|---|---|
| 使い方（ウィンドウ・画面なし・自動操作スクリプト・MCP） | [docs/usage/](../docs/usage/) |
| よく使うコマンド・開発ルールを強制するツール・CI・ブランチと PR タイトル・リリース | [docs/development/contributing.md](../docs/development/contributing.md) |
| 層とパッケージの構成・依存の向き | [docs/development/architecture.md](../docs/development/architecture.md) |
| コーディング規約（エラー・ログ・命名・文言の言語・コマンドのオプション名） | [docs/development/coding-rules.md](../docs/development/coding-rules.md) |
| テストの書き方（テーブル駆動・テスト用 ROM） | [docs/development/testing.md](../docs/development/testing.md) |
| 状態のファイル（ステート）の形式 | [docs/development/state-format.md](../docs/development/state-format.md) |
| 自己レビューと PR を出すときのルール | [docs/development/review.md](../docs/development/review.md) |
| レビューの観点（重要度・報告しないもの・規約・テスト・ドキュメント・理解しやすさ・ハードの仕様） | [REVIEW.md](../REVIEW.md) |
| 進め方 | [docs/development/roadmap.md](../docs/development/roadmap.md) |
| 機能を入れるかの方針（要望を入れるか・説明で済ませるか・入れないかの基準と、これまでの判断） | [docs/development/feature-policy.md](../docs/development/feature-policy.md) |
| オンボーディングのカリキュラム（コースごと） | [docs/onboarding/](../docs/onboarding/README.md) |
| ハードの仕様の要約 | [docs/spec/README.md](../docs/spec/README.md) |

- 「オンボーディングして」「どこから読めばいい？」と頼まれたら、`onboarding` スキル（`.claude/skills/onboarding/`）で、目的（コース）と経験を聞いたうえでその時点のコードからカリキュラムを作る
- リポジトリ版のカリキュラム（`docs/onboarding/`）は、[docs/onboarding/README.md](../docs/onboarding/README.md#古くなっていたら) の時機に、同じスキルの「リポジトリ版を作り直す」で作り直す

## 守ること

- 市販ゲームの ROM はリポジトリに入れない。テストやドキュメントにも中身を貼らない。ROM を置いてよいのは `test/roms/` の下の、ライセンスを明記したものと自作のものだけ（`make test` で確かめる）
- 市販ゲームの ROM で作ったステート（`.state`）も、ROM と同じくリポジトリに入れない（[state-format.md](../docs/development/state-format.md#中身と扱い)）
- 市販ゲームの画面（スクリーンショット・録画・画面なしの PNG や MP4）を、リポジトリ・PR・Issue・コメントに載せない。テストや説明の画面は `test/roms/` の ROM で撮る
- PR・コミット・コード・ドキュメントに市販ゲームの作品名を書かない（「マッパー0の市販 ROM」のように書く）
- 機能の要望（MCP・自動操作スクリプト・ウィンドウなど）を受けたら、作る前に [feature-policy.md](../docs/development/feature-policy.md) の基準に照らして、入れる・説明で済ませる・入れないのどれかを理由つきで返す。入れたか入れなかったかを決めたら、同じ文書の「これまでの判断」に足す
- エミュレーションの振る舞いを実装・修正するときは、[docs/spec/](../docs/spec/README.md) のハードごとの仕様要約に従う。要約に無いことは出典（NES は NESdev Wiki、GB は Pan Docs、GBA は GBATEK）で確かめ、記憶だけで実装しない
- `.go` を変更したら、コミット前に `make check` と `make test` を通す（[contributing.md](../docs/development/contributing.md)）。層の依存の向きや使ってはいけない関数は golangci-lint で検査している
- main に直接コミットしない（フックで止まる）。作業ブランチを切って PR を出す
- PR のタイトルは「種別：内容」（全角コロン）にする。スカッシュマージで main のコミットの件名になり、リリースノートの元になる（[contributing.md](../docs/development/contributing.md#pr-のタイトルとコミットの件名)）
- PR はドラフトで作り、自己レビューして指摘に対応し、PR作成者向けチェックリストをすべてチェックしてからドラフトを解除する（[review.md](../docs/development/review.md)）。チェックが残ったまま解除すると CI（pr-checklist）が失敗する

## レビュー

- 変更をレビューするとき（`/code-review` を含む）は、[REVIEW.md](../REVIEW.md) の観点・重要度・報告しないものに従う
- 「自己レビューして」と頼まれたら、`make check`・`make test` を実行したうえで、`/code-review` と `spec-reviewer`・`coding-rule-reviewer`・`test-reviewer`・`readability-reviewer`・`doc-sync-reviewer` の5つのエージェントを同時に動かし、指摘をまとめて報告する（[review.md](../docs/development/review.md#自己レビューの手順)）

## GitHub の Issue と PR

- Issue・PR・コメントの本文は日本語で書く
- 作成後に、レイアウト崩れなどの不備がないか確認する
