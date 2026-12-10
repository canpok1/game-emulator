# game-emulator

Go で書く、複数のゲーム機に対応したエミュレータ。NES（ファミコン）と GB（ゲームボーイ、白黒）を動かすことを目指している。いまは骨組み（ハローワールド）の段階。

## 使い方

[Releases](https://github.com/canpok1/game-emulator/releases) から OS に合ったファイルを取得して展開する。

```bash
./game-emulator              # ウィンドウを開く
./game-emulator headless     # 画面を出さずに動かす
./game-emulator -version     # 版を表示する
```

macOS 版は署名していないため、初回は Gatekeeper にブロックされる。展開後に次を実行する。

```bash
xattr -d com.apple.quarantine ./game-emulator
```

## 開発

ソースから動かす・ビルドする手順と開発ルールは [docs/development/contributing.md](docs/development/contributing.md) にある。

```bash
go run ./cmd/game-emulator
make check   # golangci-lint・govulncheck・go mod tidy の差分
make test
```

市販ゲームの ROM はリポジトリに含めない。

## ライセンス

[MIT](LICENSE)
