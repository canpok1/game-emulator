---
paths:
  - "**/*.go"
---

# Go ファイル編集ルール

## 編集前に読むもの

- [docs/development/coding-rules.md](../../docs/development/coding-rules.md)
- パッケージを足す・import を変えるときは [docs/development/architecture.md](../../docs/development/architecture.md)
- テストを書く・直すときは [docs/development/testing.md](../../docs/development/testing.md)

## 進め方

- バグ修正は、先にその不具合を再現するテストを書いて落ちることを確かめてから直す
- 機能追加も、テストで確かめられる単位（レジスタの更新、アドレス変換など）はテストを先に書く

## 編集後のチェック

`.go` を編集したら次を実行し、指摘があれば直してからコミットする。CI（`.github/workflows/test.yml`）と同じ内容。gofmt は編集のたびにフックで自動的にかかる。

- `make check`（golangci-lint・govulncheck・go mod tidy の差分）
- `make test`

golangci-lint の指摘（depguard の依存の向き、forbidigo、sloglint、wrapcheck、ruleguard など）は、`.golangci.yml` を緩めて黙らせず、コードを直す。ルールそのものを変えたいときは、ユーザーに確認したうえで docs/development/ と `.golangci.yml` をそろえて変える。
