# game-emulator

[![test](https://github.com/canpok1/game-emulator/actions/workflows/test.yml/badge.svg?branch=main)](https://github.com/canpok1/game-emulator/actions/workflows/test.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/canpok1/game-emulator)](https://github.com/canpok1/game-emulator/blob/main/go.mod)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)

Go で書く、複数のゲーム機に対応したエミュレータ。いまは NES（ファミコン）・GB（ゲームボーイ、白黒とカラー）・GBA（ゲームボーイアドバンス）が動く。ウィンドウで遊ぶほかに、画面を出さずに動かして画面や動画を保存したり、AI（Claude など）に MCP で操作させたりできる。

![NES の精度テスト ROM（AccuracyCoin）の結果画面。147 項目すべてに合格](docs/images/accuracycoin.png)

## 特徴

- **ウィンドウで遊ぶ**: ROM のドラッグ&ドロップ、ゲームパッド、ステートの保存と読み込み、倍速（2 倍・4 倍・8 倍・20 倍）、電池付き RAM（`.sav`）、フルスクリーン、遊ぶ様子の録画（画面と音の MP4。直近の数分ずつを区切って残し続ける常時録画も）
- **画面なしで動かす**: 全速で動かし、指定のフレームの画面を PNG に、画面と音を MP4 に、状態をファイルに保存する。CPU の実行ログやメモリの読み書きの記録も取れる
- **自動操作スクリプト**: ボタンを押すフレームをテキストで書き、ウィンドウでも画面なしでも再生する。Lua で書けば画面の色や切り抜いた画像と比べたり、画面がどれだけ変わったかを数えたりして、待つ・止めるもできる
- **AI に操作させる（MCP）**: 人がウィンドウでするのと同じ操作だけを AI に許す
- **実機に近い動き**: NES と GB は、CPU のバスの読み書き 1 回ごとに PPU・APU を進める。精度テスト ROM（AccuracyCoin）の結果を CI で固定している
- **Windows・macOS・Linux で動く**: OS ごとの実行ファイルを配る。macOS は、ダブルクリックで開けるアプリ（`.app`）も配る

## 対応状況

| ハード | 状況 | 備考 |
|---|---|---|
| NES（ファミコン） | 動く | マッパー0（NROM）とマッパー1（MMC1、PRG-ROM 512KB の SUROM を含む）。NES の精度を確かめるテスト ROM の AccuracyCoin は 147 項目すべてに合格（上の画像）。実機とのずれは[既知の課題](docs/development/roadmap.md#既知の課題) |
| GB（ゲームボーイ、白黒とカラー） | 動く | `.gb`・`.gbc` を開くと GB と判定する。ROM のヘッダで GBC（ゲームボーイカラー）の機能を使うとしている ROM は、GBC 専用のものも白黒の GB でも動くものも GBC として色付きで動かす。GBC の機能を使わない ROM は白黒で動かす（実機の GBC がこうした ROM に自動で付ける色は付けない）。MBC1・MBC3（時計も）・MBC5 のカートリッジと電池付き RAM（`.sav`）、音、ステートに対応。2 つ起動して[通信ケーブル](docs/usage/window.md#通信ケーブルgbgbc)でつなげる（交換や対戦）。精度を確かめるテスト ROM の mooneye-test-suite で通らない項目と、実機とのずれは [testing.md](docs/development/testing.md#gb-のテスト用-rom) と[既知の課題](docs/development/roadmap.md#gb-の既知の課題)。GBC はメモリのバンク・カラーパレット・VRAM への DMA・倍速モードに対応し、テスト ROM の cgb-acid2 と SameSuite の同梱分が合格 |
| GBA（ゲームボーイアドバンス） | 動く | `.gba` を開くと GBA と判定する。画面・音・セーブ（SRAM・Flash・EEPROM の `.sav`）・ステートに対応。BIOS は一から書かれた代替のものを同梱しているので、用意しなくてよい（電源を入れたときのロゴの画面は出ない）。カートリッジの時計・振動・傾きや光のセンサーと、通信ケーブルには対応していない。CPU・メモリ・セーブのテスト ROM（jsmolka/gba-tests）の同梱分が合格。画面はラインごとにまとめて描くので、ラインの途中で絵を変える演出は出ない。ほかの実機とのずれは[既知の課題](docs/development/roadmap.md#gba-の既知の課題) |

| OS | 配っているもの |
|---|---|
| Windows | amd64・arm64 |
| macOS | アプリ（`.app`、Intel・Apple シリコン共通）と、ターミナル用の実行ファイル（amd64・arm64） |
| Linux | amd64 |

## はじめかた

### macOS（アプリとして使う）

1. [Releases](https://github.com/canpok1/game-emulator/releases) から `game-emulator_<版>_macos_app.zip` を取得して展開し、できた `game-emulator`（`.app`）を「アプリケーション」フォルダへ移す（Intel と Apple シリコンのどちらでも同じファイル。macOS 13 以降）
2. ダブルクリックで開く。Apple の公証を受けていないため、初回はブロックされる。一度開こうとしてから、「システム設定」→「プライバシーとセキュリティ」の下のほうにある「このまま開く」を1時間以内に押す（新しい版に入れ替えたときも、もう一度要る）
3. メニューの「ROM を選ぶ...」で ROM を選ぶ（ROM のファイルかフォルダをウィンドウへドラッグ&ドロップしてもよい）

画面なしの実行や、起動オプションをよく使うなら、アプリの代わりに次の「Windows・Linux と、macOS のターミナルから使う」のファイルを取得する。

### Windows・Linux と、macOS のターミナルから使う

1. [Releases](https://github.com/canpok1/game-emulator/releases) から OS と CPU に合ったファイル（macOS は `macos_arm64.tar.gz` か `macos_x86_64.tar.gz`）を取得して展開する
2. macOS 版は初回にブロックされるので、展開したフォルダで次を実行する

    ```bash
    xattr -d com.apple.quarantine ./game-emulator
    ```

3. ターミナルで起動して、メニューの「ROM を選ぶ...」で ROM を選ぶ（ROM のファイルかフォルダをウィンドウへドラッグ&ドロップしてもよい。Linux で選ぶ画面を出すには zenity が要る。Windows は `.\game-emulator.exe`）

    ```bash
    ./game-emulator
    ```

### ROM と ffmpeg

ROM は同梱していない。自分で用意する。画面と音を MP4 に保存するとき（ウィンドウの録画と画面なしの動画）だけ、[ffmpeg](https://ffmpeg.org/) を入れておく（macOS は `brew install ffmpeg`。ほかの OS は PATH に入れる）。ソースから動かすときは[開発](#開発)を見る。

## 使い方

```bash
./game-emulator [ROM かフォルダ]                                 # ウィンドウで動かす（無ければ ROM を選ぶ画面から）
./game-emulator -mcp-listen-addr localhost:8765 [ROM かフォルダ]  # ウィンドウで動かし、AI が MCP で操作できるようにする
./game-emulator headless [フラグ] <ROM>                          # 画面を出さずに動かす
./game-emulator -version                                        # 版を表示する
```

遊んでいるあいだは Esc（ゲームパッドならホームボタンか SELECT+START）でメニューを開く。キーボードの既定の割り当ては次のとおり（キーボードとゲームパッドの割り当ては、メニューの「設定...」か設定のファイルで変えられる。[変え方](docs/usage/window.md#ボタンの割り当てを変える)）。

| ボタン | キー |
|---|---|
| 十字 | 矢印キー |
| A・B・X・Y・L・R | A・B・X・Y・L・R のキー（文字ではなくキーの位置で見る。US 配列でその文字がある位置） |
| START | Space |
| SELECT | Shift |

詳しくは次のドキュメントにある。

| ドキュメント | 中身 |
|---|---|
| [ウィンドウで動かす](docs/usage/window.md) | ROM の選び方・キーボードとゲームパッドの割り当て・メニュー・設定・ステート・録画・常時録画・電池付き RAM・設定のファイルの場所 |
| [画面なしで動かす](docs/usage/headless.md) | フラグの一覧と例（PNG・MP4・ステート・実行ログ） |
| [自動操作スクリプト](docs/usage/autoplay-script.md) | テキストと Lua の書き方、フレームの数え方 |
| [AI に操作させる（MCP）](docs/usage/mcp.md) | 起動のしかた・MCP のクライアントに登録する URL（ソースで使うときは、リポジトリ直下の `.mcp.json` で Claude Code がつながる）・AI が使えるツールの一覧 |
| [状態のファイルの形式](docs/development/state-format.md) | `.state` の中身 |

## 開発

```bash
go run ./cmd/game-emulator [ROM かフォルダ]
make check   # golangci-lint・govulncheck・go mod tidy の差分
make test
```

前提条件（Go の版、Linux でウィンドウ版を動かすのに要るもの）・ビルド・開発ルール・リリースの手順は [contributing.md](docs/development/contributing.md) にある。開発を始めるときに読むものは次のとおり。

| ドキュメント | 中身 |
|---|---|
| [contributing.md](docs/development/contributing.md) | よく使うコマンド・開発ルールを強制するツール・CI・ブランチと PR のタイトル・リリース |
| [architecture.md](docs/development/architecture.md) | 層とパッケージの構成・依存の向き |
| [coding-rules.md](docs/development/coding-rules.md)・[testing.md](docs/development/testing.md) | コーディング規約・テストの書き方 |
| [review.md](docs/development/review.md)・[REVIEW.md](REVIEW.md) | 自己レビューと PR を出すときのルール・レビューの観点 |
| [roadmap.md](docs/development/roadmap.md) | 進め方と既知の課題 |
| [feature-policy.md](docs/development/feature-policy.md) | 機能の要望を入れるかの方針とこれまでの判断 |
| [docs/spec/](docs/spec/README.md) | ハードの仕様の要約 |

どこから読めばよいかは、[docs/onboarding/](docs/onboarding/README.md) にコース（エミュレータの概要・ファミコン）ごとのカリキュラム（読む順・図・確認課題）がある。作ったときのコミットを各ファイルの先頭に書いてあり、決まった時機に作り直す。Claude Code に「オンボーディングして」と頼むと、目的（コース: エミュレータの概要・ファミコン・ゲームボーイ）と経験を聞いたうえで、その時点のコードから読み手に合わせたカリキュラムを作る（`.claude/skills/onboarding/`）。

## ROM について

市販ゲームの ROM はリポジトリにも配布物にも含めない。リポジトリに置く ROM は、ライセンスを明記したテスト用の ROM（`test/roms/`）と自作のものだけ。

ステート（`.state`）は ROM そのものを含まないが、ゲームの RAM や、ROM から写した絵（NES の CHR-RAM のカートリッジと、GB・GBA の VRAM）を含む。市販ゲームの ROM で作ったステートも ROM と同じく、リポジトリに置かず、公開・配布もしない（[state-format.md](docs/development/state-format.md#中身と扱い)）。

市販ゲームの画面（スクリーンショット・録画・画面なしで作った PNG や MP4）を公開するときは、その作品の権利者が出しているガイドライン（動画・画像の投稿の条件）に従う。ガイドラインの無い作品は公開しない。エミュレータで遊んだ映像を認めないガイドラインもあるので、エミュレータでの扱いも確かめる。権利表記（©）・ネタバレの表記・公開してはいけない場面（エンディングなど）の決まりがあることも多い。

## 謝辞

- NES の実装は [canpok1/nes-go](https://github.com/canpok1/nes-go) から移した
- 仕様は [NESdev Wiki](https://www.nesdev.org/wiki/)、[Pan Docs](https://gbdev.io/pandocs/)、[GBATEK](https://problemkaputt.de/gbatek.htm) を出典にしている
- 精度の確認に [AccuracyCoin](https://github.com/100thCoin/AccuracyCoin)（MIT）を使っている
- GB の確認に [mooneye-test-suite](https://github.com/Gekkio/mooneye-test-suite)（MIT）・[dmg-acid2](https://github.com/mattcurrie/dmg-acid2)（MIT）・[mealybug-tearoom-tests](https://github.com/mattcurrie/mealybug-tearoom-tests)（MIT）・[rtc3test](https://github.com/aaaaaa123456789/rtc3test)（Unlicense）・[SingleStepTests/sm83](https://github.com/SingleStepTests/sm83)（MIT）を使う
- GBA の確認に [jsmolka/gba-tests](https://github.com/jsmolka/gba-tests)（MIT）・[SingleStepTests/ARM7TDMI](https://github.com/SingleStepTests/ARM7TDMI)（MIT）を使う。BIOS は [Cult-of-GBA/BIOS](https://github.com/Cult-of-GBA/BIOS)（MIT）を使う
- 画面・音・入力は [Ebitengine](https://ebitengine.org/)、メニューのフォントは M PLUS 1p（OFL）を使っている

## ライセンス

[MIT](LICENSE)。ただし、リポジトリのテスト用 ROM は `test/roms/` の各フォルダのライセンスに、GBA の代替の BIOS は MIT（リポジトリでは `internal/domain/gba/bios/`、配布物ではフォントと同じ `licenses/`）に、メニューのフォント（M PLUS 1p）は OFL（リポジトリでは `internal/infra/desktop/fonts/mplus1p/`、配布物では `licenses/`、macOS のアプリでは中の `Contents/Resources/licenses/`）に従う。
