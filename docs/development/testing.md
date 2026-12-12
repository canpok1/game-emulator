# テストの書き方

## テストの種類と置き場所

| 種類 | 置き場所 | 例 |
|---|---|---|
| 単体テスト | 対象と同じディレクトリに `<対象>_test.go` | `cmd/game-emulator/main_test.go`（`run()` を引数ごとに通しで動かす。headless は同梱の AccuracyCoin で、自動操作スクリプト・PNG・状態の保存と読み込みまで）、`internal/domain/emulator/*_test.go`（ハードは `fake_test.go` の偽の Machine・Factory を使う） |
| 結合テスト | `test/it/` | `test/it/accuracycoin_test.go`（精度テスト ROM の AccuracyCoin を `nes.Factory` から動かし、項目ごとの結果が `test/roms/accuracycoin/expected.tsv` と同じか）、`test/it/state_test.go`（AccuracyCoin の実行中に状態を保存して別の NES に読み込むと、そのあとの画面と状態が同じになるか。nes-go の入力スクリプトを `emulator.Session` で電源投入から再生すると、入力を `RunFrame` に直接渡したときと同じ状態になるか）、`test/it/mmc1_test.go`（自作の MMC1 のテスト ROM を動かし、項目ごとの結果が合格か） |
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
- 同梱している ROM は `test/roms/accuracycoin/`（AccuracyCoin、MIT。入手先とハッシュは同じフォルダの README.md）と、自作の `test/roms/mmc1-test/`（マッパー1 の MMC1。`test/it/mmc1_test.go` が使う）
- 自作の ROM は `make roms` でソースから作り直し、結果の `.nes` もコミットする。CI は `make check-roms` で、作り直した結果がコミット済みのものと一致するか確かめる（cc65 が要る）
- AccuracyCoin のテストは、不合格の項目も含めて今の結果を `expected.tsv` に固定している。エミュレータを直して結果が変わったら `go test ./test/it/ -run TestAccuracyCoin -update-accuracycoin` で書き直し、差分（合格が増えた・落ちた項目）を PR に書く。実行に十数秒かかる
- 合格の数は README の「対応状況」と画像（`docs/images/accuracycoin.png`）、roadmap.md の「既知の課題」にも書いてあるので、変わったら合わせて直す。画像は、`120 -`・`5 START`・`4500 -` の自動操作スクリプトで `game-emulator headless -autoplay <スクリプト> -stop-frame 4600 -screenshot-frames 4600 -screenshot-dir <フォルダ> test/roms/accuracycoin/AccuracyCoin.nes` を動かし、できた PNG をドットをぼかさずに 2 倍にして撮り直す
- ROM の拡張子（`.nes`・`.gb` など）は `.gitignore` で `test/roms/` の外を除外し、`test/rules/roms_test.go` が `git ls-files` で、`test/roms/` の外に無いこと・同じフォルダにライセンスのファイルがあることを確かめる
