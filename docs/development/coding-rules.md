# コーディング規約

ここに書いたルールの多くは golangci-lint で確かめている（[contributing.md](./contributing.md#開発ルールを強制するツール)）。

## フォーマット・静的解析

- gofmt と goimports に従う（`make lint` で差分があれば失敗する。`make fmt` で直す）。import は標準ライブラリ・外部・このモジュールの順にまとめる
- `make lint`（golangci-lint）を通す。設定は `.golangci.yml`
- Claude Code で `.go` を編集すると、フックで自動的に gofmt がかかる

## 文言の言語

| 文言 | 言語 |
|---|---|
| エラーのメッセージ・ログのメッセージとキー | 英語 |
| 画面に出す文言（メニュー・案内） | 日本語 |
| コードのコメント・ドキュメント・PR | 日本語 |

## エラー処理

エラーは標準の `errors` / `fmt.Errorf` で作り、呼び出し元へ返すたびに **文脈を付けて** 包む。

```go
// 下位のエラーを返すとき：何に失敗したかを足して %w で包む
if err != nil {
	return fmt.Errorf("failed to load rom: %w", err)
}

// 新しいエラー：何に失敗したか + 理由 + 関係する値
return fmt.Errorf("failed to parse header, magic number is wrong; got: %#v", magic)

// 固定のメッセージ
var ErrUnsupportedROM = errors.New("unsupported rom")
```

- メッセージは英語の小文字始まりで、`failed to <動詞>, <理由>; <名前>: <値>` の形
- 文脈の無い包み方（`fmt.Errorf(": %w", err)`・`fmt.Errorf("%w", err)`）は使わない（ruleguard）
- 他のパッケージのエラーを包まずに返さない（wrapcheck）。同じパッケージの中の `return err` は検査されないので、レビューで見る
- エラーの比較は `errors.Is`・`errors.As` を使う（errorlint）
- `golang.org/x/xerrors` は使わない（depguard）
- `panic` してよいのは `cmd/` だけ（forbidigo）。それ以外はエラーを返す

## ログ

標準の `log/slog` を使う。標準の `log` や `fmt.Print*` を使わない（forbidigo）。利用者に見せる出力（`-version` など）は、`io.Writer` に `fmt.Fprint*` で書く。

```go
logger.Info("rom loaded", slog.String("path", path), slog.Int("size", len(rom)))
```

- メッセージは固定の文字列にし、変わる値は属性に入れる（sloglint）
- キーと値を並べる書き方と `slog.Attr` を1つの呼び出しで混ぜない。キーは snake_case（sloglint）
- 1命令ごとに出る細かいログには Trace レベルを使う。slog に無いので、エミュレータ本体を移植するときに `slog.LevelDebug - 4` として定義する
- 1命令ごとに呼ばれる場所のログや、引数を作るのが重いログは `if logger.Enabled(ctx, level) { ... }` で囲む。ログを出さないときも引数の評価が走り、エミュレータが遅くなるため

## 命名・コメント

- 公開する識別子には `// 名前 ...` で始まるコメントを付ける（revive の exported）。コメントの本文は日本語でよい
- パッケージにはパッケージコメント（`// Package 名前 は ...`）を付ける

## コマンドのオプション名

利用者が打つオプション名（`game-emulator headless -stop-frame` など）は、名前だけで「何をするか」と「何についての値か」が分かるようにする。ヘルプや README を読まないと意味が分からない名前にしない。

- 動詞か目的語を入れる。`-frames`（何をするフレーム数か分からない）ではなく `-stop-frame`、`-watch`（何を見るか分からない）ではなく `-print-memory`
- 対象を省かない。`-out`（何の出力先か分からない）ではなく `-screenshot-dir`、`-save-frame`（画面の保存と読める）ではなく `-save-state-frame`
- `input`・`data`・`file` のような汎用の語だけにしない。`-input` ではなく `-autoplay`（自動操作スクリプト）
- 同じ仲間のオプションは頭をそろえる（`-screenshot-frames`・`-screenshot-every`・`-screenshot-dir`、`-load-state`・`-save-state`・`-save-state-frame`）
- 単語はハイフンでつなぐ小文字にする（`-stop-frame`）

### 設定のページの項目と起動オプション

ウィンドウ版の設定のページ（メニューの「設定...」）の項目は、同じ意味の起動オプションでも指定できるようにする（`cmd/game-emulator/settings_flags.go`）。設定のページに項目を足すときは、同じ PR で起動オプションも足し、[ウィンドウで動かす](../usage/window.md#設定)の表に書く。起動オプションの値はその起動のあいだだけ効かせ、設定のファイルには書かない（書くのは設定のページの「保存する」だけ）。

例外: ボタンの割り当て（「ボタンの割り当て...」）は起動オプションを作らない。ゲームのボタン 12 個 × キーボードとゲームパッドで項目が多く、起動のたびに変える使い方も考えにくいため（2026-12-21 決定）。
