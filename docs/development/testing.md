# テストの書き方

## テストの種類と置き場所

| 種類 | 置き場所 | 例 |
|---|---|---|
| 単体テスト | 対象と同じディレクトリに `<対象>_test.go` | `cmd/game-emulator/main_test.go`（`run()` を引数ごとに通しで動かす） |
| 結合テスト | `test/it/` | （NES の移植で AccuracyCoin の結果の照合などを置く） |
| リポジトリの構成のテスト | `test/rules/` | `test/rules/roms_test.go`（ROM が `test/roms/` の下にライセンスのファイルと一緒にあるか） |

- テストのパッケージ名は、同じディレクトリの既存テストに合わせる。非公開の関数を直接確かめたいときは同じパッケージ、そうでなければ `_test` パッケージ
- ebiten を使うパッケージ（`internal/infra/desktop`）はウィンドウが要るので、振る舞いはなるべく ebiten を使わないパッケージに置いてテストする

## 単体テストはテーブル駆動で書く

```go
func TestRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{
			name:     "when unknown subcommand, fail",
			args:     []string{"unknown"},
			wantCode: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer
			got := run(tt.args, &stdout, &stderr)
			if got != tt.wantCode {
				t.Errorf("wrong exit code\nwant:%d\ngot :%d", tt.wantCode, got)
			}
		})
	}
}
```

- ケースの `name` は英語で `when <条件>, <期待する結果>` の形
- 失敗メッセージは `wrong ...` のあとに改行区切りで `want` と `got` を並べる
- テストの補助関数は `t.Helper()` を呼ぶ（thelper）。`t.Parallel()` を使うときは、サブテストでも呼ぶ（tparallel）
- 構造体の比較は `reflect.DeepEqual`、値の表示は `%#v`

## テスト用 ROM

- 市販ゲームの ROM はリポジトリに入れない。テストやドキュメントにも中身を貼らない。市販 ROM が要る確認は、リポジトリの外（手元）で行う
- 同梱してよいのは、配布条件（ライセンス）が明記されている ROM と、自作の ROM だけ。`test/roms/<名前>/` に ROM とライセンスのファイル（`LICENSE` などで始まる名前）を一緒に置く
- 自作の ROM はソースも置き、ソースから作り直せるようにする（NES は cc65、GB は RGBDS）
- ROM の拡張子（`.nes`・`.gb` など）は `.gitignore` で `test/roms/` の外を除外し、`test/rules/roms_test.go` が `git ls-files` で、`test/roms/` の外に無いこと・同じフォルダにライセンスのファイルがあることを確かめる
