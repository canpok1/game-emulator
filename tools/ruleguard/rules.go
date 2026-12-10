// Package gorules は gocritic の ruleguard で使うルール（.golangci.yml から読む）。
// 書き方は https://github.com/quasilyte/go-ruleguard を参照。
// ruleguard がルールを読むときに dsl パッケージを go.mod から探すため、go:build ignore にせずモジュールに含めている。
package gorules

import "github.com/quasilyte/go-ruleguard/dsl"

// ErrorWithoutContext は文脈の無い包み方（fmt.Errorf(": %w", err) など）を禁止する（docs/development/coding-rules.md）。
func ErrorWithoutContext(m dsl.Matcher) {
	m.Match(`fmt.Errorf($format, $*_)`).
		Where(m["format"].Text.Matches("^[\"`][\\s:]*%[wv][\\s:]*[\"`]$")).
		Report(`エラーには文脈を付けて包む（例: fmt.Errorf("failed to load rom: %w", err)）`)
}
