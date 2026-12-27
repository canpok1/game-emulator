# 開発者向け情報

## 前提条件

- Go: `go.mod` の `toolchain` 行の版（いまは go1.27.5）。手元の Go が古くても 1.21 以上なら、ツールチェーンの自動切り替えでこの版が取得される。CI も `go.mod` から版を選ぶ
- C コンパイラと、GL / X11 の開発ライブラリ（ヘッダー）は要らない。ebiten は v2.10 からデスクトップ（Windows・macOS・Linux・FreeBSD）では pure Go で、cgo を使わない（[Ebitengine のインストールのページ](https://ebitengine.org/en/documents/install.html)）。ビルドもテストも `CGO_ENABLED=0` でできる
- Linux でウィンドウ版を動かすには、X サーバー（Wayland なら XWayland）とグラフィックスのドライバ、実行時のライブラリ（`libX11`・`libGL`。音は PulseAudio 互換のサーバーか、ALSA の `libasound.so.2`）が要る。メニューの「ROM を選ぶ...」には zenity も要る（[window.md](../usage/window.md#rom-を選ぶ)）。パッケージの入れ方はディストリビューションごとに上のページにある

- ウィンドウ版の録画と `game-emulator headless -video-file` は ffmpeg（PATH にあるもの。macOS では Homebrew・MacPorts の置き場所からも探す）で MP4 を作る（`internal/infra/ffmpeg`）。テストも ffmpeg があれば実際に動画を作って確かめる（無ければその項目を飛ばす。CI には入れてある）

  ```bash
  sudo apt-get install -y ffmpeg  # macOS: brew install ffmpeg
  ```

- 自作のテスト ROM をソースから作り直す（`make roms`・`make check-roms`）には cc65 の ca65 / ld65 が要る。ビルド済みの ROM もコミットしているので、テストを動かすだけなら要らない。CI には入れてある

  ```bash
  sudo apt-get install -y cc65  # macOS: brew install cc65
  ```

- GB の自作テスト ROM（`test/roms/gb-cpu-test`）をソースから作り直す（`make gb-roms`・`make check-gb-roms`）には RGBDS の rgbasm / rgblink / rgbfix が要る。版で出力が変わりうるので、CI と同じ v1.0.0 を使う。ビルド済みの ROM もコミットしているので、テストを動かすだけなら要らない。CI には入れてある

  ```bash
  # Linux（x86-64）。macOS・Windows は https://github.com/gbdev/rgbds/releases/tag/v1.0.0 の配布ファイルを使う
  # 配布ファイルの直下に rgbasm などがある。ハッシュは CI（.github/workflows/test.yml）と同じ
  curl -fsSL -o /tmp/rgbds.tar.xz https://github.com/gbdev/rgbds/releases/download/v1.0.0/rgbds-linux-x86_64.tar.xz
  echo "a958b0993234a7a8d9bbf3e37b1e0fb41078f4751726b3d70a6b2712c399fa0a  /tmp/rgbds.tar.xz" | sha256sum -c -
  mkdir -p ~/.local/rgbds && tar -xJf /tmp/rgbds.tar.xz -C ~/.local/rgbds && rm /tmp/rgbds.tar.xz
  export PATH="$HOME/.local/rgbds:$PATH"
  ```

## よく使うコマンド

開発ルールのチェックは `Makefile` にまとめてあり、CI も同じターゲットを使う。golangci-lint と govulncheck は `go run パッケージ@バージョン` で動かすので、事前のインストールは要らない（初回だけビルドに時間がかかる）。

```bash
# 実行
go run ./cmd/game-emulator [ROM かフォルダ]  # ウィンドウで動かす（省略すると ROM を選ぶ画面から始まる）
go run ./cmd/game-emulator -mcp-listen-addr localhost:8765 [ROM かフォルダ]  # ウィンドウで動かし、AI が MCP で操作できるようにする（docs/usage/mcp.md。Claude Code はリポジトリ直下の .mcp.json でつながる）
go run ./cmd/game-emulator headless -stop-frame 60 <ROM>  # 画面を出さずに動かす（ウィンドウも Xvfb も要らない。使い方は docs/usage/headless.md）
go run ./cmd/game-emulator -version     # 版を表示する

make build       # ./game-emulator を作る

# テスト以外のチェックをまとめて実行（lint・vuln・check-tidy）
make check

# チェックとテストをすべて
make

# 個別に
make fmt         # gofmt・goimports で直す
make lint        # golangci-lint（設定は .golangci.yml。フォーマットの崩れも失敗になる）
make vuln        # govulncheck（使っている箇所に脆弱性があれば失敗）
make check-tidy  # go mod tidy で差分が出たら失敗
make test        # すべてのパッケージを cgo なしでテスト
make roms        # 自作のテスト ROM（test/roms/mmc1-test）をソースから作り直す（cc65 が要る）
make check-roms  # 作り直した結果がコミット済みの .nes と一致するか確かめる
go test -run '^$' -bench RunFrame ./internal/domain/nes/  # NES の 1 フレームぶんの計算の時間を測る（速くする変更の前後で比べる）
make gb-roms       # GB の自作のテスト ROM（test/roms/gb-cpu-test）をソースから作り直す（RGBDS が要る）
make check-gb-roms # 作り直した結果がコミット済みの .gb と一致するか確かめる
```

- `check-tidy` は、整理した `go.mod` / `go.sum` を作業ツリーに残す。差分が出たら中身を確かめてコミットする
- golangci-lint と govulncheck は、`go.mod` で選ばれる Go（`go env GOVERSION`）でビルドして動かす（`Makefile` の `TOOL_GO`）。`go run パッケージ@版` は既定ではツール側の `go.mod` の版を選ぶため、golangci-lint が「対象の Go より古い Go でビルドされた」と止まり、govulncheck は古い標準ライブラリの脆弱性を報告してしまう
- `make vuln` は脆弱性のデータベース（vuln.go.dev）に接続する

## 開発ルールを強制するツール

ルールはできるだけ `make check`・`make test` と CI で機械的に確かめる。機械化できないもの（作品名を出さない、仕様要約に従う、テーブル駆動で書く、ドキュメントを更新する、日本語で書く）は自己レビューのエージェントが見る（[review.md](./review.md)）。

| ルール | ツール | 設定 |
|---|---|---|
| 層の依存の向き、ハード同士の import 禁止、ebiten・MCP の SDK・zenity などの使い場所、置き換え済みのライブラリ（[architecture.md](./architecture.md#依存の向き)） | golangci-lint の depguard | `.golangci.yml` |
| `fmt.Print*`・標準の `log` を使わない。`panic` は `cmd/` だけ（[coding-rules.md](./coding-rules.md)） | golangci-lint の forbidigo | `.golangci.yml` |
| ログは slog で書き方をそろえる（キーと値と `slog.Attr` を混ぜない、メッセージは固定の文字列、キーは snake_case） | golangci-lint の sloglint | `.golangci.yml` |
| エラーは文脈を付けて包む | golangci-lint の wrapcheck・errorlint・gocritic の ruleguard（`fmt.Errorf(": %w", err)` のような文脈の無い書式を禁止） | `.golangci.yml`・`tools/ruleguard/rules.go` |
| 公開する識別子にコメント | golangci-lint の revive（exported） | `.golangci.yml` |
| バグの出やすい書き方 | golangci-lint の基本セット（govet・staticcheck・errcheck・unused・ineffassign・misspell） | `.golangci.yml` |
| フォーマット | golangci-lint の formatters（gofmt・goimports） | `.golangci.yml` |
| テストの補助関数の `t.Helper()`、並列実行の書き漏れ | golangci-lint の thelper・tparallel | `.golangci.yml` |
| 依存ライブラリの脆弱性 | govulncheck | `Makefile` |
| `go.mod` / `go.sum` を整理しておく | `make check-tidy` | `Makefile` |
| ROM は `test/roms/` の下に、ライセンスのファイルと一緒に置く | `.gitignore` と Go のテスト（`test/rules/roms_test.go`） | [testing.md](./testing.md#テスト用-rom) |
| 自作のテスト ROM は、コミット済みの `.nes` がソースから作り直したものと一致する | `make check-roms`（CI の `test` ジョブ） | `Makefile` |
| GB の自作のテスト ROM は、コミット済みの `.gb` がソースから作り直したものと一致する | `make check-gb-roms`（CI の `test` ジョブ） | `Makefile` |
| PR タイトルは「種別：内容」 | GitHub Actions（`pr-title`） | `.github/workflows/pr-title.yml`・`.github/pr-title-types.txt` |
| PR のチェックリスト | GitHub Actions（`pr-checklist`） | `.github/workflows/pr-checklist.yml` |
| main に直接コミットしない | GitHub のルールセット・Claude Code のフック | 下記「ブランチと PR」・`.claude/settings.json` |
| Claude が編集した `.go` に gofmt をかける | Claude Code のフック | `.claude/settings.json`・`.claude/hooks/` |

- 手元でコミット前にチェックを自動で回す仕組み（lefthook など）は入れない。CI と Claude Code のフックで確かめる
- Claude Code のフックは `jq` を使う（macOS 15 以降は標準で入っている）

## CI

`.github/workflows/` に4つある。

| ワークフロー | ジョブ | 内容 |
|---|---|---|
| `test.yml` | `test` | 全ブランチの push で、`make lint` → `make vuln` → `make check-tidy` → `make test` → `make check-roms`（cc65 を入れて自作のテスト ROM を作り直し、一致を確かめる）→ `make check-gb-roms`（RGBDS v1.0.0 を入れて GB の自作のテスト ROM を作り直し、一致を確かめる） |
| `pr-title.yml` | `title` | PR の作成・タイトルの編集・push・再オープン・ドラフト解除のたびに、タイトルが「種別：内容」の形か確かめる。外れたら使える種別をログに出して失敗する |
| `pr-checklist.yml` | `checklist` | ドラフトでない PR の本文に、テンプレートの「PR作成者向けチェックリスト」の項目がすべてあり、すべてチェックされているか確かめる（[review.md](./review.md)） |
| `release.yml` | `check`（タグだけ）・`goreleaser` | ブランチの push ではスナップショットをビルドし Artifacts（`game-emulator`）に添付する。`v*` タグの push では `make check test`（`check` ジョブ）を通してから GitHub Release に登録する（下記「リリース」） |

## ブランチと PR

- デフォルトブランチは `main`
- 作業ブランチを切って PR を出し、`main` へ **スカッシュマージ** する。PR はドラフトで作り、自己レビューと「PR作成者向けチェックリスト」をすべて済ませてからドラフトを解除する（[review.md](./review.md)）
- 作業ブランチの中のコミットの書き方は問わない（main に入るのは PR タイトルの1コミットだけ）

GitHub のリポジトリの設定（最初の1回だけ。管理者が画面で設定する）:

1. Settings → General → Pull Requests で「Allow squash merging」だけを有効にし（merge commit と rebase は外す）、「Default commit message」を「Pull request title」にする。件名の末尾に ` (#番号)` が付く
2. Settings → Rules → Rulesets で `main`（デフォルトブランチ）に、PR 必須・必須チェック（`test`・`checklist`・`title`）・履歴を一直線にする（Require linear history）・強制 push の禁止を設定する

### PR のタイトルとコミットの件名

PR のタイトルは `種別：内容`（全角コロン）にする。スカッシュマージでタイトルが main のコミットの件名になり、リリースノートはこの件名から作る。内容は日本語で、何をしたかを書く。

| 種別 | 使いどころ | リリースノート |
|---|---|---|
| 機能追加 | 新しい機能・ハード・命令 | 「新しい機能」に載せる |
| 改善 | 既存の機能を良くする（使い勝手・速さ・再現度） | 「改善」に載せる |
| バグ修正 | 不具合の修正 | 「不具合の修正」に載せる |
| リファクタ | 振る舞いを変えない整理 | 載せない |
| テスト | テスト・テスト ROM だけの変更 | 載せない |
| ドキュメント | ドキュメントだけの変更 | 載せない |
| 設定修正 | リポジトリの設定・依存の更新 | 載せない |
| CI | CI・リリースの仕組み | 載せない |

- 種別の一覧の正本は `.github/pr-title-types.txt`（1行1つ）。`pr-title.yml` はこのファイルを、PR が書き換えて判定を緩められないようマージ先（main）から読む（`pr-checklist.yml` のテンプレートと判定のスクリプトも同じ）。そのため一覧やテンプレートの変更は、マージしてから効く。種別を変えるときは、このファイル・上の表・`.goreleaser.yaml` の `changelog` をそろえて変える
- スカッシュマージの確認画面で件名を手で書き換えると、チェックを通らずに main に入る。そこでは書き換えない

## リリース

`v*` 形式のタグ（`v0.1.0` などのセマンティックバージョン）を push すると、`release.yml` が `make check test` を通してから GoReleaser（`.goreleaser.yaml`）でビルドし、GitHub Release に登録する。GitHub のリリースの画面で新しいタグを作ってリリースしても、タグが push されるので同じく動く。

```bash
git tag v0.1.0
git push origin v0.1.0
```

- 作るのは macOS（amd64・arm64）・Windows（amd64・arm64）・Linux（amd64）。どれも `CGO_ENABLED=0` で macOS のランナー 1 台からビルドする（ebiten が cgo を要らないため、C のクロスコンパイラが要らない。macOS なのは次のアプリを作るため）。Linux の arm64 はまだ求められていないので作っていない（要るようになったら `.goreleaser.yaml` の linux の `goarch` に足す。C のクロスコンパイラは要らない）
- macOS は、ダブルクリックで開けるアプリ（`game-emulator.app`、Intel・Apple シリコン共通）も `game-emulator_<版>_macos_app.zip` として作る。GoReleaser が `packaging/macos/build-app.sh` を呼び、`Info.plist`・アイコン・ライセンスを入れて ad-hoc 署名（開発者の証明書を使わない署名）をする。macOS のコマンド（`codesign`・`iconutil` など）を使うので、GoReleaser は macOS で動かす
- アプリのアイコンの元は `packaging/macos/icon.svg`。変えたら、ブラウザや `rsvg-convert` などで背景を透過した 1024 × 1024 の PNG に書き出し、`icon.png` を置き換える（`.icns` は `build-app.sh` が `icon.png` から作る）
- `Info.plist` の `LSMinimumSystemVersion` は、使っている Go が動くいちばん古い macOS に合わせる。Go を上げたら [Go のリリースノート](https://go.dev/doc/devel/release)の「Ports」で確かめる
- 実行ファイルの tar.gz / zip（上のアプリの zip は除く）に、`game-emulator` と README・LICENSE・利用者向けのドキュメント（`docs/usage/`）と、そこから相対リンクしている画像・`state-format.md`・`roadmap.md` を入れる（`.goreleaser.yaml` の `archives.files`）
- 版は `-ldflags "-X main.version=..."` で埋め込み、`game-emulator -version` で表示する
- タグを打つ前に、オンボーディングのカリキュラム（`docs/onboarding/`）を作り直すかを見る（時機は [docs/onboarding/README.md](../onboarding/README.md#古くなっていたら)）
- リリースノートは、前のタグからの main のコミットの件名を `changelog.groups` で「新しい機能」「改善」「不具合の修正」に分ける。ほかの種別は載せない。画面で先に Release を作ったときも、`release.mode: replace` で本文を GoReleaser のノートに置き換える
- macOS 版は Apple の開発者の証明書での署名と公証をしていない（有料の Apple Developer Program が要るため）。そのため初回はブロックされる。アプリは「システム設定」で許可し、ターミナル用の実行ファイルは `xattr -d com.apple.quarantine ./game-emulator` を実行する（Release の本文と README の「はじめかた」に書いてある）
