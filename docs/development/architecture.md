# 構成

## 層

3つの層に分ける（Standard Package Layout と同じ形）。依存は **cmd → infra → domain** の向きだけ。

| 層 | 場所 | 中身 |
|---|---|---|
| アプリケーション層 | `cmd/game-emulator/` | 組み立てだけ。インフラとハードを作って、エミュレータの機能に渡す。`internal/application` は作らない |
| インフラ層 | `internal/infra/<名前>/` | 外部のライブラリや OS を包む。外部依存ごとに1パッケージ |
| ドメイン層 | `internal/domain/<名前>/` | エミュレータの機能すべて。ハード（`machine`・`nes`・`gb`・`gba`）と、エミュレータの機能（`emulator`） |

いまあるのは `cmd/game-emulator`・`internal/infra/desktop`・`internal/infra/dialog`・`internal/infra/headless`・`internal/infra/storage`・`internal/infra/mcp`・`internal/infra/ffmpeg`・`internal/infra/lua`・`internal/infra/cable`・`internal/domain/machine`・`internal/domain/nes`・`internal/domain/gba`（CPU・メモリマップ・割り込み・タイマー・DMA・ボタン・画面・音・セーブ・ステート）・`internal/domain/gb`（ROM の判定・ヘッダ・メモリマップ・CPU・タイマー・割り込み・OAM DMA・画面の背景・ウィンドウ・スプライト・ジョイパッド・MBC1・MBC3（時計）・MBC5 と電池付き RAM・音・シリアル転送（通信ケーブルでつないだ相手とも）・ステート）・`internal/domain/emulator`（ROM の判定・自動操作スクリプト・ステートのファイル・セッション・速さ合わせ・設定・ファイルの読み書きのポート・ウィンドウ版の `App`（ROM を選んで開く・フォルダで起動・メニュー・ステートの保存と読み込み・自動操作スクリプトの再生・表示の設定・人の入力の割り当て・電池付き RAM の .sav・録画・常時録画・通信ケーブル・終了）と、外（MCP）から人と同じ操作をする `Remote` まで）。下の表のパッケージは、進め方（[roadmap.md](./roadmap.md)）に沿って足していく。

### パッケージ

| パッケージ | 中身 |
|---|---|
| `cmd/game-emulator` | バイナリは1つ。`main.go`（引数の振り分け・ハードの登録・ROM を開く処理）・`window.go`（ウィンドウの起動と、終了のシグナルを受けて終わらせるチャネル。ROM を選んで開くのは `emulator.App`）・`mcp.go`（`-mcp-listen-addr` で MCP のサーバーを HTTP で待ち受ける）・`headless.go`（`game-emulator headless`、画面なし）。`main` は `run()` を呼ぶだけにし、`main_test.go` から通しで動かす |
| `internal/infra/desktop` | ebiten を包む。ウィンドウへの描画・入力（割り当ての名前と ebiten のキー・ボタンの対応、既定の割り当て、押している入力とゲームパッドの認識の様子を集める）・音・メニューの描画・画面の下の情報パネル（FPS・録画中などの状態の行と、AI の様子を出す帯。録画の画面の下には帯だけを足す）を作る。OS のファイルマネージャでフォルダを開く（`emulator.FolderOpener` の実装、常時録画の保存先を開く）（日本語のフォント M PLUS 1p を `fonts/` に同梱、OFL）。名前はライブラリ名と重ねない |
| `internal/infra/dialog` | OS 標準の画面を出す。ROM のファイルを選ぶ画面（`emulator.ROMChooser` の実装）と、macOS のアプリがエラーで終わった理由の警告。OS ごとの違いは zenity（Go のライブラリ。cgo は使わない）に任せる |
| `internal/infra/headless` | 画面なしで全速で動かし、画面を PNG に、画面と音を MP4 に（`emulator.VideoEncoder` を通す）、状態をファイルに、実行ログ（`machine.Tracer`）をファイルに書く。自動操作スクリプトの解析と再生は `emulator`。スクリプトが終わった理由をログに書き、誤りで止まったときと、頼まれたフレームより前に止まったとき（`StopWhenScriptEnds`）はエラーを返す |
| `internal/infra/ffmpeg` | ffmpeg を外部のコマンドとして動かし、画面と音を MP4 に書く。AI の様子を出す帯があれば、画面の拡大と帯の合成もここでして、小さい形（yuv420p）で ffmpeg に渡す（`yuv.go`）。`emulator.VideoEncoder` の実装で、ウィンドウ版の録画と画面なしの `-video-file` が使う |
| `internal/infra/lua` | gopher-lua を包み、Lua で書いた自動操作スクリプトを動かす（`emulator.ScriptProgram` の実装）。スクリプトはコルーチンの中で動かし、フレームを進めるたびに Go へ戻る。スクリプトからできるのは、ボタンを押してフレームを進めることと、画面の色を見ること（用意した画像との照合を含む）、それを使って待つ・止める・記録することだけ。読めるファイルは照合の画像（スクリプトのフォルダの .png。`emulator.ScriptFolderReader` で読む）だけで、時刻・メモリには触れない（[自動操作スクリプト](../usage/autoplay-script.md#lua-で書く)） |
| `internal/infra/storage` | ファイルの読み書き（ROM・ステート・自動操作スクリプトの読み込みと、設定の読み書き。フォルダの一覧と、パスがフォルダかの判定。常時録画の古い動画を消すのと、そのフォルダを作るのもここ。電池付き RAM とステートの書き込みも、作るときにここを通す）。`emulator.Storage` の実装。書き込みは一時ファイルに書いてから名前を変えて置き換える。`.sav` のロック（`LockFile`）は、となりに置く `.lock` のファイルを OS の機能でロックする（macOS・Linux は flock、Windows は共有しない開き方。`lock_unix.go`・`lock_windows.go`）。設定のファイルは OS の設定フォルダの `game-emulator/config.json`、常時録画のフォルダは OS のキャッシュフォルダの `game-emulator/always-record/` |
| `internal/infra/mcp` | MCP の SDK を包む（AI が人と同じ操作をする）。ツールは `emulator.Remote` の操作を呼ぶだけ（返す画面の PNG への変換（`scale` 倍への拡大を含む）と、操作のあいだに撮った画面を 1 枚に並べるのはここで行う）。HTTP で待ち受けるのは `cmd/`（`-mcp-listen-addr`） |
| `internal/infra/cable` | 通信ケーブルの代わりに、同じ PC の中の TCP で 2 つのエミュレータをつなぐ（`emulator.CableNetwork` の実装）。メッセージを届けるだけで、中身は見ない |
| `internal/domain/machine` | ハードに共通の interface（`Machine`・`Factory`、任意の `Battery`・`MemoryReader`・`Tracer`・`Linker`（通信ケーブルを差せるハード））と入出力の型 |
| `internal/domain/nes` | NES。CPU・PPU・APU・カートリッジはファイルで分ける |
| `internal/domain/gb` | GB（白黒）と GBC（カラー）。NES と同じく部品ごとにファイルで分ける。GBC は同じパッケージの CGB モード（GBC として動かすときの呼び名）で、GBC だけの部品は `*_cgb.go`・`bus_vdma.go` に置く |
| `internal/domain/gba` | GBA。部品ごとにファイルで分ける。CPU は、次に何かが起きる時刻（`clock.next`）までまとめて命令を実行し、その時刻ごとに `bus` が画面とタイマーを進める。代替の BIOS は `bios/` に置く |
| `internal/domain/emulator` | エミュレータの機能（ハードを回すセッション・ウィンドウ版の速さ合わせ（音の再生か経過時間に合わせて 1 ティックに 0〜2 フレーム進める。倍速ではその倍率を掛けた数まで。ウィンドウに出るのは最後の 1 フレームだけなので、`App.StepInTick` はほかのフレームの画面を描くのを省く。録画・外からの操作・自動操作スクリプトが画面を使うフレームは描く）・メニュー・ROM の判定と一覧・ROM を選ぶ画面（いつ出して結果をどう使うか。画面を出すのはポートの `ROMChooser`）・設定・人の入力の割り当て（設定のファイルの割り当てを既定に重ねる。入力の名前はインフラ層が決める。押している入力の様子はインフラ層が集めて `App.ShowInputs` で渡し、「入力を確かめる」のページに出す）・自動操作スクリプト（テキストの再生と、プログラム（Lua）のポート `ScriptProgram` と、それを読み込む `ScriptProgramLoader`。ウィンドウ版は `AppOptions` で受け取る）・ステートのファイル・電池付き RAM の `.sav`（書き込みと控え、ほかの game-emulator と同時に使わないためのロック）・録画（いつ始めて止めるか・ファイル名。動画を書くのはポートの `VideoEncoder`。`App.Step` が進めたフレームを `videoQueue` にため、別の goroutine が `VideoEncoder` に書く）・常時録画（区切りの切り替えと古い区切りを消す。フォルダを開くのはポートの `FolderOpener`）・通信ケーブル（差す・抜く・相手待ち。つなぐのはポートの `CableNetwork`。2 台の時刻をそろえるのはハードで、相手が追いついていなければ `machine.Output.Waiting` でフレームの途中から戻り、次のティックで続きを進める）・外からの操作（`Remote`。どの goroutine からも呼べ、App を変える操作はゲームループが `App.RunRemote` で順に行う。外から押すボタンは `App.Step` が手の入力と OR する））。ファイルで分ける |

- 層の外に、開発用のパッケージが3つある。`tools/ruleguard`（golangci-lint の ruleguard のルール。ruleguard が dsl パッケージを go.mod から探すのでモジュールに含める）、`test/rules`（リポジトリの構成のテスト）、`test/it`（結合テスト。ハードは公開している `Factory` だけを使う）。macOS のアプリ（`.app`）を作る素材とスクリプトは `packaging/macos` に置く。テストの置き場所は [testing.md](./testing.md)、テスト用 ROM は `test/roms/` に置く
- パッケージは細かく分けない。`nes`・`gb`・`gba`・`emulator` はそれぞれ1パッケージで、部品はファイルで分ける。分けるのはインフラ（外部依存ごと）だけ
- ポート（ドメインが外のものを使うための interface。音の出力・ファイル・時計など）は、それを使うドメインのパッケージに置く。インフラはそれを実装する
- ハード同士で無理に共通化しない

## 依存の向き

golangci-lint の depguard（`.golangci.yml`）で確かめている。

| パッケージ | import してはいけないもの |
|---|---|
| `internal/domain/**` | `internal/infra/**` |
| `internal/infra/**` | ほかの `internal/infra/**`（組み合わせるのは `cmd/`）、`internal/domain/nes`・`internal/domain/gb`・`internal/domain/gba` |
| `internal/domain/emulator` | `nes`・`gb`・`gba`（`machine` の interface を通して使う。ハードは `cmd/` から `Factory` で受け取る） |
| `internal/domain/machine` | `nes`・`gb`・`gba`・`emulator` |
| `internal/domain/nes`・`gb`・`gba` | ほかのハード、`emulator` |

| ライブラリ | import してよい場所 |
|---|---|
| `github.com/hajimehoshi/ebiten/v2` | `internal/infra/desktop`・`cmd/` |
| `github.com/modelcontextprotocol/go-sdk` | `internal/infra/mcp`・`cmd/` |
| `github.com/yuin/gopher-lua` | `internal/infra/lua`・`cmd/` |
| `github.com/ncruces/zenity` | `internal/infra/dialog`・`cmd/` |

- ebiten は v2.10 からデスクトップのすべての OS（Linux も）で cgo を使わない。すべてのパッケージを cgo なしでビルド・テストできるように保つ（`make test` は `CGO_ENABLED=0`）
- `game-emulator headless` は ebiten を含むバイナリのまま、ウィンドウを開かずに動く（Linux の画面の無い環境で動くことを確かめてある）
