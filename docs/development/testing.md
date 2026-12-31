# テストの書き方

## テストの種類と置き場所

| 種類 | 置き場所 | 例 |
|---|---|---|
| 単体テスト | 対象と同じディレクトリに `<対象>_test.go` | `cmd/game-emulator/main_test.go`（`run()` を引数ごとに通しで動かす。headless は同梱の AccuracyCoin で、自動操作スクリプト（テキストと Lua）・PNG・状態の保存と読み込みまで）、`internal/infra/lua/lua_test.go`（Lua の自動操作スクリプトに偽の画面を渡し、フレームごとのボタンと終わった理由を確かめる）、`internal/domain/emulator/*_test.go`（ハードは `fake_test.go` の偽の Machine・Factory を使う）、`internal/domain/gb/machine_state_test.go`（GB の状態をすべてのフィールドに値を入れて保存・読み込みし、取りこぼしが無いか。保存したところから続けると、画面と状態が保存しなかったときと同じか。`internal/domain/gba/machine_state_test.go` も同じで、音も比べる） |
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

- ケースの `name` は英語で `when <条件>, <期待する結果>` の形。テスト ROM・テストデータのファイルを順に回すテスト（sm83 のオペコードごと・ARM7TDMI の命令の種類ごと・ROM ごと）は、ファイル名をそのままサブテストの名前にしてよい
- 失敗メッセージは `wrong ...` のあとに改行区切りで `want` と `got` を並べる
- テストの補助関数は `t.Helper()` を呼ぶ（thelper）。`t.Parallel()` を使うときは、サブテストでも呼ぶ（tparallel）
- 構造体の比較は `reflect.DeepEqual`、値の表示は `%#v`

## テスト用 ROM

- 市販ゲームの ROM はリポジトリに入れない。テストやドキュメントにも中身を貼らない。市販 ROM が要る確認は、リポジトリの外（手元）で行う
- 同梱してよいのは、配布条件（ライセンス）が明記されている ROM と、自作の ROM だけ。`test/roms/<名前>/` に ROM とライセンスのファイル（`LICENSE` などで始まる名前）を一緒に置く。上流のディレクトリ構成のまま置くとき（mooneye-test-suite など）は、ライセンスのファイルは `test/roms/<名前>/` の一番上にあればよい
- 自作の ROM はソースも置き、ソースから作り直せるようにする（NES は cc65、GB は RGBDS）
- NES で同梱している ROM は `test/roms/accuracycoin/`（AccuracyCoin、MIT。入手先とハッシュは同じフォルダの README.md）と、自作の `test/roms/mmc1-test/`（マッパー1 の MMC1。`test/it/mmc1_test.go` が使う）。GB と GBA は下の「GB のテスト用 ROM」「GBA のテスト用 ROM」
- 自作の ROM は `make roms`（NES）・`make gb-roms`（GB）でソースから作り直し、結果の `.nes`・`.gb` もコミットする。CI は `make check-roms`・`make check-gb-roms` で、作り直した結果がコミット済みのものと一致するか確かめる（cc65・RGBDS が要る）
- AccuracyCoin のテストは、不合格の項目も含めて今の結果を `expected.tsv` に固定している。エミュレータを直して結果が変わったら `go test ./test/it/ -run TestAccuracyCoin -update-accuracycoin` で書き直し、差分（合格が増えた・落ちた項目）を PR に書く。実行に十数秒かかる
- 合格の数は README の「対応状況」と画像（`docs/images/accuracycoin.png`）、roadmap.md の「既知の課題」にも書いてあるので、変わったら合わせて直す。画像は、`120 -`・`5 START`・`4500 -` の自動操作スクリプトで `game-emulator headless -autoplay <スクリプト> -stop-frame 4600 -screenshot-frames 4600 -screenshot-dir <フォルダ> test/roms/accuracycoin/AccuracyCoin.nes` を動かし、できた PNG をドットをぼかさずに 2 倍にして撮り直す
- ROM の拡張子（`.nes`・`.gb` など）は `.gitignore` で `test/roms/` の外を除外し、`test/rules/roms_test.go` が `git ls-files` で、`test/roms/` の外に無いこと・同じフォルダか `test/roms/<名前>/` までの親のフォルダにライセンスのファイルがあることを確かめる

### GB のテスト用 ROM

GB のテスト用 ROM として、ライセンスを確かめて（各リポジトリの LICENSE を見た）同梱しているもの。`test/roms/<名前>/` に ROM とライセンスのファイルを置き、入手先・版（タグかコミット）・ハッシュ・同梱した範囲を同じフォルダの README.md に書いている。参照画像など ROM と一緒に使うファイルも同じフォルダに置く。ROM を動かすテストは、使う部品を作る PR で足す。

| ROM（`test/roms/` の下） | ライセンス | 見るもの | 合否の判定 |
|---|---|---|---|
| [mooneye-test-suite](https://github.com/Gekkio/mooneye-test-suite)（`mooneye-test-suite/`） | MIT | CPU の命令のタイミング・割り込み・タイマー・OAM DMA・PPU のタイミング・MBC など。項目ごとに 1 本 | 終わると `LD B,B`（`$40`）を実行する。そのとき B・C・D・E・H・L が 3・5・8・13・21・34 なら合格、すべて `$42` なら不合格。同じ値をシリアル転送でも送る |
| [dmg-acid2](https://github.com/mattcurrie/dmg-acid2)（`dmg-acid2/`） | MIT | PPU の描画（背景・ウィンドウ・スプライトの優先と選び方・パレットなど） | 描き終えると `LD B,B` を実行する。その時点の画面を、参照画像（`reference-dmg.png`）と 1 ドットずつ比べる。階調 0〜3 は RGB のグレー `$FF`・`$AA`・`$55`・`$00` で出す |
| [rtc3test](https://github.com/aaaaaa123456789/rtc3test)（`rtc3test/`） | Unlicense | MBC3 の時計 | メニューで項目を選ぶと、画面に結果を文字で出す。`rom_test.go` の `TestRTC3Test` が 3 つの項目をそれぞれ選んで動かし、結果の画面を、すべて合格（PASS・期待どおりの ms）だった画面（`expected/`。このリポジトリで作った）と 1 ドットずつ比べる |
| [mealybug-tearoom-tests](https://github.com/mattcurrie/mealybug-tearoom-tests)（`mealybug-tearoom-tests/`） | MIT | PPU のモード 3 の途中でのレジスタの書き換え（ラスター効果の細かいタイミング） | `LD B,B` を実行した時点の画面を、同じ名前の参照画像（`expected/<名前>.png`。上流の `expected/DMG-blob/`）と比べる。白黒の参照画像がある 24 本だけ同梱 |
| [SingleStepTests/sm83](https://github.com/SingleStepTests/sm83)（`sm83/`） | MIT | CPU の命令 1 つずつ（ROM ではなく、オペコードごとの JSON。命令の前後のレジスタ・メモリと、M サイクルごとのバスの読み書き） | JSON の状態から 1 命令実行し、あとの状態と比べる。全部で約 1GB あるので、オペコードごとに先頭 100 ケースだけを gzip で同梱する。`internal/domain/gb/cpu_sm83_test.go` が HALT（`$76`）・STOP（`$10`）以外を確かめる（この 2 つは sm83 のデータが割り込み・ジョイパッドの無い独自の前提なので、Pan Docs に沿って別に確かめる。HALT は `cpu_test.go` の `TestCPUInterrupt` と mooneye、STOP は `joypad_test.go` の `TestStop` と `cpu_test.go` の `TestCPUStop`）。全ケースでの確認は手元で `go test ./internal/domain/gb/ -run TestSM83 -sm83-dir <上流の v1 フォルダ>` を動かし、結果を PR に書く |
| [cgb-acid2](https://github.com/mattcurrie/cgb-acid2)（`cgb-acid2/`） | MIT | GBC（CGB モード）の PPU の描画（カラーパレット・背景マップの属性・スプライトの属性と優先・LCDC bit 0 の意味など） | 描き終えると `LD B,B` を実行する。その時点の画面を参照画像（`reference.png`）と 1 ドットずつ比べる。パレットの 5 ビットの成分 `x` は `(x << 3) \| (x >> 2)` で 8 ビットにする |
| [SameSuite](https://github.com/LIJI32/SameSuite)（`samesuite/`） | X11（MIT と同じ形） | GBC の VRAM への DMA（`dma/`）とカラーパレットの番地の自動加算（`ppu/blocking_bgpi_increase`）。5 本だけ同梱 | mooneye と同じ（`LD B,B` とレジスタの値） |
| 自作（`gb-cpu-test/`） | MIT | CPU の命令 1 つずつ | mooneye と同じ（`LD B,B` とレジスタの値）。`internal/domain/gb/rom_test.go` がフォルダの `.gb` をすべて動かす。いまは NOP の 1 本だけ（命令ごとの確かめは sm83 が受け持つ） |

- `LD B,B` とレジスタの値で合否を知らせる ROM（mooneye・SameSuite・自作）は、`LD B,B` を見張る仕組みを足さずに確かめる。どれも合否をレジスタに入れて `LD B,B` を実行したあと、同じ場所で回り続けてレジスタを変えないので、1 フレームごとに CPU のレジスタを見て、合格の値になるか決まったフレーム数で止める。CPU のレジスタはハードの外から見えないので、このテストは `internal/domain/gb` の中（`package gb`）に置き、`gb.Factory` から動かす（`internal/domain/gb/rom_test.go`）
- mooneye は、合格することを確かめる ROM を `rom_test.go` の `mooneyePassing` に並べる。部品を作る PR で、その部品で通るようになったものを足す（通らないものは並べない）。mooneye の終わりの処理は、LY が 160 以上なら画面が無いとみなして画面を待たない（上流の `common/lib/quit.s`。画面を作る前の部品の PR で mooneye を動かせたのはこのため）
- mooneye の `acceptance/` で、白黒の GB 向けなのにまだ通らないもの（直すときの手がかりに残す）: `boot_hwio-dmgABCmgb`（電源投入のあと最初に読む STAT が、期待はモード 0（`$80`）なのにモード 3（`$83`）。電源投入時の画面の位置が合っていない）、`ppu/intr_2_mode0_timing_sprites`（スプライトでモード 3 が長くなるドット数。Pan Docs の計算どおりにしたが、テストの最初の項目（X = 0 のスプライト 1 つ）で 1 M サイクルずれる。X = 0 のスプライトが、同じタイルの 2 つ目以降を待たせない「見たタイル」に数えられるかも Pan Docs に無く、確かめていない）、`ppu/lcdon_timing-GS`・`ppu/lcdon_write_timing-GS`（LCD を入れた直後のライン 0 のドット単位の位置）、`di_timing-GS`・`halt_ime1_timing2-GS`（HALT から起きるときの細かいタイミング）。`emulator-only/` では `mbc1/multicart_rom_8Mb`（複数のゲームをまとめたカートリッジ MBC1M は見分けない）
- mooneye は名前の末尾で対象の機種を分けている（`-dmgABC`・`-dmg0`・`-mgb`・`-S`・`-C` など）。白黒の DMG（`dmgABC`）向けと、機種を問わないものだけを動かす
- AccuracyCoin と同じく、不合格の項目も含めて今の結果を期待値のファイルに固定し、結果が変わったら PR に差分を書く。実装の途中で不合格が多いうちも、この形で進める
- dmg-acid2・cgb-acid2 は `rom_test.go` の `TestDMGAcid2`・`TestCGBAcid2` が 30 フレーム動かしてから、画面を参照画像と 1 ドットずつ比べる
- SameSuite は mooneye と同じく、合格することを確かめる ROM を `rom_test.go` の `sameSuitePassing` に並べ、部品を作る PR で足す（同梱した 5 本すべてが通る）
- dmg-acid2・mealybug-tearoom-tests の画面と比べるときは、DMG の階調 0〜3 を RGB のグレー `$FF`・`$AA`・`$55`・`$00` で出す（両方の README）

- GBC のテスト ROM は、ヘッダの GBC のフラグ（`$0143`）の bit 7 が 1 のものだけが CGB モードで動く（[docs/spec/gb/cgb.md](../spec/gb/cgb.md#cgb-モードと互換モード)）。mooneye-test-suite の `misc/` の GBC 向け（`-C`・`-cgb`）と、mealybug-tearoom-tests の GBC の参照画像（`expected/CPU CGB C`・`CPU CGB D`）は、どちらもフラグが `$00` で、GBC の互換モードで動かした結果を期待している。このエミュレータは互換モードを作らない（[roadmap.md](./roadmap.md)）ので同梱しない
- [age-test-roms](https://github.com/c-sp/age-test-roms) はコードが MIT で倍速モードのテストがあるが、使っているフォント（OpenGameArt の別の作品）のライセンスを作業環境から確かめられなかったので同梱しない。手元で確かめて結果を PR に書くのには使ってよい
- ライセンスが明記されていない ROM は同梱しない。GB では blargg のテスト ROM（cpu_instrs など）がこれにあたる（配布元にライセンスの表示が無い）。NES の nestest と同じく、手元で確かめて結果を PR に書くのには使ってよい
- 自作のテスト ROM は RGBDS で作り、**1 命令につき 1 ファイル** にする。1 命令は [gbz80(7)](https://rgbds.gbdev.io/docs/gbz80.7) の命令の項目 1 つ（`LD r8,r8`・`BIT u3,r8` のように、レジスタだけが違うものはまとめて 1 つ）。`$CB` 前置の命令も含み、無効なオペコードは含まない。ソースは `test/roms/gb-cpu-test/` に置き、`make gb-roms` で作り直す（[README](../../test/roms/gb-cpu-test/README.md)）。合否は mooneye と同じ `LD B,B` とレジスタの値で決め、同じ仕組みで判定できるようにする
- テストの期待値は [docs/spec/gb/](../spec/gb/README.md) の要約と、その出典の Pan Docs に合わせる

### GBA のテスト用 ROM

GB と同じく、ライセンスを確かめて同梱し、入手先とハッシュを同じフォルダの README.md に書いている。

| ROM（`test/roms/` の下） | ライセンス | 見るもの | 合否の判定 |
|---|---|---|---|
| [jsmolka/gba-tests](https://github.com/jsmolka/gba-tests)（`gba-tests/`） | MIT | ARM 命令・Thumb 命令・メモリ・セーブ（SRAM・Flash）。9 本だけ同梱 | 結果を画面に文字で出す。R12（`thumb.gba` は R7）が 0 なら合格、それ以外は不合格の番号。`internal/domain/gba/rom_test.go` が、レジスタと、結果の画面が出たことを確かめる |
| [SingleStepTests/ARM7TDMI](https://github.com/SingleStepTests/ARM7TDMI)（`arm7tdmi/`） | MIT | CPU の命令 1 つずつ（ROM ではなく、命令の種類ごとのバイナリ。命令の前後のレジスタと、メモリの読み書き） | データの状態から 1 命令実行し、あとの状態と読み書きの順番を比べる。全部で約 900MB あるので、種類ごとに先頭 100 ケースだけを gzip で同梱する。`internal/domain/gba/cpu_arm7tdmi_test.go` が確かめる。GBATEK で禁止されている R15 などの使い方のケースと、掛け算のあとの C と、`thumb_undefined_bcc` は比べない。全ケースでの確認は手元で `go test ./internal/domain/gba/ -run TestARM7TDMI -args -arm7tdmi-dir <上流の v1 フォルダの絶対パス>` を動かし、結果を PR に書く |

- 任天堂の BIOS は使えないので、任天堂の BIOS の中身を前提にしたテストは同梱しない。テストは代替の BIOS（`internal/domain/gba/bios/`）で動かす
- FuzzARM（GPLv3）と armwrestler（ライセンスの表示が無い）は同梱しない
