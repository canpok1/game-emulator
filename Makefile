# 開発ルールのチェックは CI（.github/workflows/test.yml）もこのターゲットを使う（docs/development/contributing.md）

# ツールは go.mod で選ばれる Go（toolchain 行の版か、それより新しい手元の Go）でビルドする。
# go run パッケージ@版 はそのツールの go.mod の版を選ぶため、golangci-lint が「対象の Go より古い」と止まったり、
# govulncheck が古い標準ライブラリの脆弱性を報告したりする
TOOL_GO       := GOTOOLCHAIN=$(shell go env GOVERSION) go
GOLANGCI_LINT := $(TOOL_GO) run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0
GOVULNCHECK   := $(TOOL_GO) run golang.org/x/vuln/cmd/govulncheck@v1.11.0

.PHONY: all build check fmt lint vuln check-tidy test roms check-roms gb-roms check-gb-roms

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

# 自作のテスト ROM をソースから作る（cc65 の ca65 / ld65 が要る。brew install cc65 / apt install cc65）。
# MMC1 のテスト ROM は、固定のバンクのプログラム（fixed.s）を先に作り、mmc1.s がそれを PRG-ROM の 2 か所に入れる
# 途中のファイル（.o・fixed.bin）は build/roms に作る（.gitignore で除外。失敗しても ROM のディレクトリに残らない）
MMC1_ROM_DIR = test/roms/mmc1-test
ROM_BUILD_DIR = build/roms
roms:
	mkdir -p $(ROM_BUILD_DIR)
	ca65 -o $(ROM_BUILD_DIR)/fixed.o $(MMC1_ROM_DIR)/fixed.s
	ld65 -C $(MMC1_ROM_DIR)/fixed.cfg -o $(ROM_BUILD_DIR)/fixed.bin $(ROM_BUILD_DIR)/fixed.o
	ca65 --bin-include-dir $(ROM_BUILD_DIR) -o $(ROM_BUILD_DIR)/mmc1.o $(MMC1_ROM_DIR)/mmc1.s
	ld65 -C $(MMC1_ROM_DIR)/mmc1.cfg -o $(MMC1_ROM_DIR)/mmc1.nes $(ROM_BUILD_DIR)/mmc1.o

# テスト ROM を作り直して差分が出たら失敗する（ソースを変えたのに .nes をコミットしていない）
check-roms: roms
	@git ls-files --error-unmatch $(MMC1_ROM_DIR)/mmc1.nes >/dev/null && \
	git diff --exit-code HEAD -- $(MMC1_ROM_DIR)/mmc1.nes || \
	(echo "$(MMC1_ROM_DIR)/mmc1.nes がソースと一致していません。make roms の結果をコミットしてください"; exit 1)

# GB の自作テスト ROM をソースから作る（RGBDS の rgbasm / rgblink / rgbfix が要る。docs/development/contributing.md の「前提条件」）。
# test/roms/gb-cpu-test の .asm 1 つから同じ名前の .gb を 1 つ作る。途中のファイル（.o）は build/roms/gb に作る
# rgbfix の -v はヘッダのロゴとチェックサムを正しい値にし、-p 0xFF は ROM の大きさ（32KB）まで $FF で埋める
GB_ROM_DIR = test/roms/gb-cpu-test
GB_ROM_SOURCES = $(wildcard $(GB_ROM_DIR)/*.asm)
gb-roms:
	mkdir -p $(ROM_BUILD_DIR)/gb
	@for src in $(GB_ROM_SOURCES); do \
		name=$$(basename $$src .asm); \
		echo "build $(GB_ROM_DIR)/$$name.gb"; \
		rgbasm -I $(GB_ROM_DIR) -o $(ROM_BUILD_DIR)/gb/$$name.o $$src && \
		rgblink -o $(GB_ROM_DIR)/$$name.gb $(ROM_BUILD_DIR)/gb/$$name.o && \
		rgbfix -v -p 0xFF $(GB_ROM_DIR)/$$name.gb || exit 1; \
	done

# GB の自作テスト ROM を作り直して、次のときに失敗する
# - .gb がコミットされていないか、作り直した .gb とコミット済みのものが違う（ソースを変えたのに .gb をコミットしていない）
# - ソースの .asm が無い .gb がコミットされている（.asm を消したり名前を変えたりしたのに .gb が残っている）
check-gb-roms: gb-roms
	@for src in $(GB_ROM_SOURCES); do \
		rom=$${src%.asm}.gb; \
		if ! git ls-files --error-unmatch $$rom >/dev/null 2>&1 || ! git diff --quiet HEAD -- $$rom; then \
			echo "$$rom がソースと一致していません。make gb-roms の結果をコミットしてください"; exit 1; \
		fi; \
	done
	@for rom in $$(git ls-files '$(GB_ROM_DIR)/*.gb'); do \
		if [ ! -f $${rom%.gb}.asm ]; then \
			echo "$$rom のソース（$${rom%.gb}.asm）がありません。消すか、ソースを足してください"; exit 1; \
		fi; \
	done
