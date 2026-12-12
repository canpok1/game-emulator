# 開発ルールのチェックは CI（.github/workflows/test.yml）もこのターゲットを使う（docs/development/contributing.md）

# ツールは go.mod で選ばれる Go（toolchain 行の版か、それより新しい手元の Go）でビルドする。
# go run パッケージ@版 はそのツールの go.mod の版を選ぶため、golangci-lint が「対象の Go より古い」と止まったり、
# govulncheck が古い標準ライブラリの脆弱性を報告したりする
TOOL_GO       := GOTOOLCHAIN=$(shell go env GOVERSION) go
GOLANGCI_LINT := $(TOOL_GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
GOVULNCHECK   := $(TOOL_GO) run golang.org/x/vuln/cmd/govulncheck@v1.11.0

.PHONY: all build check fmt lint vuln check-tidy test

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

# すべてのパッケージを cgo なしでテストする。ebiten は v2.10 からデスクトップ（Linux も）で cgo を使わないので、
# C コンパイラも GL / X11 の開発ライブラリも要らない（docs/development/contributing.md の「前提条件」）
test:
	CGO_ENABLED=0 go test ./...
