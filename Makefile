# 開発ルールのチェックは CI（.github/workflows/test.yml）もこのターゲットを使う（docs/development/contributing.md）

# ツールは go.mod で選ばれる Go（toolchain 行の版か、それより新しい手元の Go）でビルドする。
# go run パッケージ@版 はそのツールの go.mod の版を選ぶため、golangci-lint が「対象の Go より古い」と止まったり、
# govulncheck が古い標準ライブラリの脆弱性を報告したりする
TOOL_GO       := GOTOOLCHAIN=$(shell go env GOVERSION) go
GOLANGCI_LINT := $(TOOL_GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
GOVULNCHECK   := $(TOOL_GO) run golang.org/x/vuln/cmd/govulncheck@v1.11.0

# ebiten を使わないパッケージ。cgo なし・画面なしでテストできる
# ebiten を使ってよい internal/infra/desktop と cmd/ 以外のすべて（新しいパッケージは自動で含まれる）
MODULE    := github.com/canpok1/game-emulator
CORE_PKGS  = $(shell go list ./... | grep -v -E -e '^$(MODULE)/cmd/' -e '^$(MODULE)/internal/infra/desktop($$|/)')
# ebiten を使うパッケージ（CORE_PKGS の残り）
UI_PKGS    = $(shell go list ./... | grep -E -e '^$(MODULE)/cmd/' -e '^$(MODULE)/internal/infra/desktop($$|/)')

.PHONY: all build check fmt lint vuln check-tidy test test-core

all: check test

# ./game-emulator を作る
build:
	go build -o game-emulator ./cmd/game-emulator

# テスト以外のチェックをまとめて実行する
check: lint vuln check-tidy

# フォーマットを直す（gofmt・goimports）
fmt:
	$(GOLANGCI_LINT) fmt ./...

# golangci-lint（フォーマット・依存の向き・使ってはいけない関数・ログ・エラーの包み方など）。設定は .golangci.yml
lint:
	$(GOLANGCI_LINT) run ./...

# 依存ライブラリの脆弱性（使っている箇所にあれば失敗する）
vuln:
	$(GOVULNCHECK) ./...

# go mod tidy で差分が出たら失敗する
check-tidy:
	go mod tidy
	@git diff --exit-code -- go.mod go.sum || \
	(echo "go.mod / go.sum が整理されていません。go mod tidy の結果をコミットしてください"; exit 1)

# ebiten を使わないパッケージを cgo なしでテストしてから、残りの ebiten を使うパッケージをテストする
# （すべてを go test ./... し直すと、時間のかかる結合テストを 2 回動かすことになる）
test: test-core
	go test $(UI_PKGS)

# ebiten を使わないパッケージだけ。GL / X11 の開発ライブラリが無くても動く
test-core:
	CGO_ENABLED=0 go test $(CORE_PKGS)
