# 代替の BIOS

GBA のゲームは、割り込みの受け付けや割り算・データの展開などに、本体の BIOS を使う。任天堂の BIOS は配れないので、一から書かれたオープンソースの BIOS を使う。

- 名前: Cult-of-GBA/BIOS（`bios.bin`、16KB）
- 著作権: Copyright 2020 - 2021 DenSinH and fleroviux
- ライセンス: MIT（[LICENSE](LICENSE)）
- 入手先: https://github.com/Cult-of-GBA/BIOS の `master` ブランチのビルド済みの `bios.bin`（2026-12-31 に取得。改変していない）
- SHA-256: `5b5178cb8bc10c2a95546c9a72cd59575120d2a3034e900fc772c38c48fc2dd9`

MIT ライセンスは、配るときに著作権表示と許諾文を添えることを求めるので、リリースのアーカイブと macOS のアプリにも `LICENSE` を入れている（`.goreleaser.yaml`・`packaging/macos/build-app.sh`）。`internal/domain/gba/bios.go` が `go:embed` で実行ファイルに埋め込む。

上流の README によると、正確さより、多くの市販ゲームが動くことを目指したもので、音の関数の多くはまだ作られていない。
