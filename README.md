# game-emulator

Go で書く、複数のゲーム機に対応したエミュレータ。NES（ファミコン）と GB（ゲームボーイ、白黒）を動かすことを目指している。いまは NES をウィンドウと画面なし（`game-emulator headless`）で動かせる。

## 使い方

[Releases](https://github.com/canpok1/game-emulator/releases) から OS に合ったファイルを取得して展開する。

```bash
./game-emulator [ROM かフォルダ]         # ウィンドウで動かす（無ければ ROM を選ぶ画面から）
./game-emulator -mcp-listen-addr localhost:8765 [ROM かフォルダ]  # ウィンドウで動かし、AI が MCP で操作できるようにする
./game-emulator headless [フラグ] <ROM>  # 画面を出さずに動かす
./game-emulator -version                 # 版を表示する
```

### ウィンドウで動かす

`game-emulator` でウィンドウを開くと、ROM を選ぶ画面から始まる。ROM のファイルかフォルダをウィンドウへドラッグ&ドロップするか、メニューの「最近使った ROM」「ROM のフォルダ」「フォルダをたどって選ぶ」から選ぶ。2 回目からは、先頭の「前回の ROM」に合っているカーソルで Enter を押すだけで始まる。ROM の一覧にはハードの名前を付け、開けない ROM は理由を添えて薄く出す。

`game-emulator <ROM>` なら、その ROM の電源を入れたところから始まる。`game-emulator <フォルダ>`（またはフォルダのドラッグ&ドロップ）は、ROM が 1 つならすぐ始まり、2 つ以上なら一覧を出す（ROM・セーブ・ステートを「1 フォルダ＝1 ゲーム」で置けば、フォルダを渡すだけで遊べる）。開いたフォルダは ROM のフォルダとして覚える。ウィンドウを閉じると終わる。音も鳴り、速さは音の再生に合わせて実機と同じにする。開いた ROM は最近使った ROM として 10 件まで、開いたフォルダは ROM のフォルダとして 1 つ、設定のファイル（OS の設定フォルダの `game-emulator/config.json`。Linux は `$XDG_CONFIG_HOME`（未設定なら `~/.config`）、macOS は `~/Library/Application Support`、Windows は `%AppData%`）に覚える。オーディオデバイスが無くて起動できないときは `-disable-sound` を付けると、音を鳴らさずに動く。キーボードの割り当ては次のとおり。

| ボタン | キー |
|---|---|
| 十字 | 矢印キー |
| A・B・X・Y・L・R | 同じ文字のキー（A・B・X・Y・L・R。US 配列での位置） |
| START | Space |
| SELECT | Shift |

ゲームパッドはつなぐだけで使える（標準の配置として認識できるもの。何台つないでも 1P になる）。十字ボタンと左スティックが十字、右側の 4 つのボタンは位置で割り当て、右＝A・下＝B・上＝X・左＝Y（SFC のコントローラと同じ並び。Xbox 系のパッドでは刻印の A と B、X と Y がそれぞれ入れ替わる）。LB・RB が L・R、スタートボタン（右の中央のボタン）が START、セレクトボタン（左の中央のボタン）が SELECT。標準の配置として認識できないゲームパッドは使わず、ログにその名前を出す。キーボードとゲームパッドを合わせて左右（上下）が両方押されたときは、両方とも離したことにする。

遊んでいるあいだに Esc（ゲームパッドならホームボタンか SELECT+START）でメニューを開く（ゲームは止まる）。メニューは矢印キーと Enter・Esc、ゲームパッドの十字ボタン（左スティックは使わない）と右（決定）・下（戻る）のボタン、マウス（左クリックで決定・右クリックで戻る）で操作する。メニューからは、ゲームに戻る・電源を入れ直す・ステートを保存する・ステートを読み込む・自動操作スクリプトを再生する・別の ROM を選ぶ・設定を変える・操作方法を見る・終了するができる。「設定...」では、ウィンドウの大きさ（ハードの画面の 1〜4 倍。モニタに収まる倍率まで）・フルスクリーン（F11 でも切り替え。macOS は fn+F11）・FPS の表示（画面の右上）を変えられ、設定のファイルに覚える。ステート（いまの状態）は ROM と同じフォルダに `ROM名-日時.state`（例: `game-20261211-120304.state`）として保存し、読み込むときはその ROM のステートを新しい順に並べ、読み込む前に確かめる。自動操作スクリプト（下の「画面なしで動かす」と同じ書式）は、ROM と同じフォルダの `.txt` から選び、電源を入れてから再生するか、いまから再生するかを選ぶ。再生中は画面の下にその旨を出し、手の操作は効かない。終わると手の操作に戻る（メニューの「自動操作を止める」で途中でもやめられる。ステートを読み込んだときと電源を入れ直したときも止まる）。カートリッジに電池付き RAM があれば（NES は iNES ヘッダのフラグ 6 の bit 1）、ROM と同じフォルダの `ROM名.sav` から読み、書き換わってから数秒ごとと、電源を入れ直す・別の ROM を開く・終了するときに書く。ステートを読み込むと電池付き RAM もステートの中身になるので、読み込む前に `.sav` を `ROM名-日時.sav.bak` に控える。`.sav` が壊れていて読めないときは、上書きしない。電源を入れてから数秒は、画面の下にメニューの開き方を出す。ウィンドウの大きさは変えられ、画面は縦横の比を保って拡大する。

### AI に操作させる（MCP）

`game-emulator -mcp-listen-addr localhost:8765 [ROM かフォルダ]` で起動すると、AI（Claude など）が MCP（Model Context Protocol、Streamable HTTP）でウィンドウを操作できる。MCP のクライアントには `http://localhost:8765/` を登録する。待ち受けるのは自分の PC の中（`localhost`・`127.0.0.1`・`::1`）だけ。フラグは ROM やフォルダより前に書く。

AI ができるのは、人がウィンドウを見てキーボードやメニューでするのと同じ操作だけ。メモリを読む・1 フレームずつ進める・速さを変えるといった人にできない操作と、ウィンドウを閉じる操作は出さない（調べものは「画面なしで動かす」で行う）。ゲームは AI が考えているあいだも進む。

| ツール | すること |
|---|---|
| `screenshot` | いまの画面（PNG）と、ウィンドウに出ていること（ROM・止めているか・メニューの項目・知らせ・自動操作スクリプトの進み具合） |
| `press_buttons` | ボタンを決めた長さ（ミリ秒、10 秒まで）押して離し、離したあとの画面を返す。メニューを開いているあいだと自動操作スクリプトの再生中は断る。押しているあいだに電源の入れ直しやステートの読み込みがあると、離して失敗を返す |
| `hold_buttons` | ボタンを押したままにする（空なら全部離す）。`press_buttons` と同じときに断る。電源の入れ直し・別の ROM・ステートの読み込み・自動操作スクリプトの再生で離す |
| `pause`・`resume` | メニューを開いてゲームを止める・メニューを閉じてゲームに戻る |
| `open_rom`・`list_roms` | ROM かフォルダを開く（ドラッグ&ドロップと同じ）・最近使った ROM と ROM のフォルダの中の一覧 |
| `power_cycle` | 電源を入れ直す |
| `play_script`・`stop_script` | 自動操作スクリプトを再生する（電源を入れてからか、いまから）・止める |
| `save_state`・`list_states`・`load_state` | ステートを保存する・一覧（新しい順）・読み込む（読み込んだ直後から自動操作スクリプトを再生することもできる） |

ボタンの名前は自動操作スクリプトと同じ（`UP`・`DOWN`・`LEFT`・`RIGHT`・`A`・`B`・`X`・`Y`・`L`・`R`・`START`・`SELECT`）。AI が押すボタンとキーボード・ゲームパッドのボタンは、どちらかが押していれば押したことになる。AI が使っているあいだ（AI が最後に画面を見るか操作してから 30 秒と、ボタンを押しているあいだ）は、画面の右上に「AI 操作中」と、AI が押しているボタンを出す。左右（上下）が両方押されたときは、キーボード・ゲームパッドと同じく両方とも離したことにする。

### 画面なしで動かす

ROM を全速で動かし、指定のフレームの画面を PNG に、動かしたあいだの画面と音を MP4 に、状態（ステート）をファイルに保存する。フラグの一覧は `game-emulator headless -h`。フレームの番号は 1 から数える（n フレーム目＝n 回目のフレームを描き終えたところ）。

| フラグ | 中身 |
|---|---|
| `-stop-frame N` | N フレーム目まで動かして止める。省略すると自動操作スクリプトの長さ + 1。自動操作スクリプトが無く `-save-state` があれば、動かさずに保存する |
| `-autoplay FILE` | 自動操作スクリプト（下記）でボタンを自動で押す |
| `-load-battery-sav FILE` | 電池付き RAM を `.sav` から読む（読むだけで書かない）。省略すると `.sav` を読まない。電池付き RAM の無い ROM ではエラー。`-load-state` もあると、電池付き RAM はステートの中身になる |
| `-load-state FILE` | 電源を入れる代わりに、状態のファイル（`.state`）から始める |
| `-save-state FILE`・`-save-state-frame N` | N フレーム目（省略すると最後）のあとに状態を保存する |
| `-screenshot-frames N,N,...`・`-screenshot-every N`・`-screenshot-dir DIR` | 指定のフレームの画面を `DIR/frame000123.png` に保存する（`DIR` は既にあるもの） |
| `-video-file FILE`・`-video-scale N` | 動かしたフレームすべての画面と音を MP4（H.264・AAC）で保存する（動かすフレームが要るので、`-stop-frame` か `-autoplay` と使う）。失敗したときは、前からあるファイルを上書きしない。画面はドットをぼかさずに N 倍（省略すると 3 倍）に拡大する。[ffmpeg](https://ffmpeg.org/) を PATH に入れておく（macOS: `brew install ffmpeg`、Ubuntu: `sudo apt install ffmpeg`） |
| `-print-memory ADDR,...` | PNG を保存するときと最後に、CPU のメモリの値を表示する（16 進） |
| `-trace-file FILE`・`-trace-start-frame N`・`-trace-stop-frame N` | デバッグ用。N〜N フレーム目（省略すると最初・最後）の実行ログを書く。書くものは次の 2 つで選ぶ（どちらかが要る）。いまは NES のみで、ほかのハードではエラー |
| `-trace-instructions` | 実行ログに CPU の命令ごとに 1 行を書く（NES は nestest.log の形）。1 フレームで約 1 万行になる |
| `-trace-memory-access ADDR-ADDR,ADDR,...` | 実行ログに、CPU がこの範囲のアドレスを読み書きしたら 1 回 1 行を書く（16 進）。行には読み書きした瞬間の時刻の位置（NES は PPU のドットとライン）が付く。DMA の読み書きは書かない |

```bash
# 600 フレーム目まで動かしながら自動操作スクリプトを電源投入から再生し、600 フレーム目の画面を PNG に保存する
./game-emulator headless -stop-frame 600 -autoplay play.txt -screenshot-frames 600 game.nes

# 保存した状態から自動操作スクリプトを再生し、最後に CPU のメモリの値を表示する
./game-emulator headless -load-state start.state -autoplay play.txt -print-memory 0x0770,0x075F game.nes

# 保存した状態から自動操作スクリプトを再生し、そのあいだの画面と音を動画にする
./game-emulator headless -load-state start.state -autoplay play.txt -video-file play.mp4 game.nes

# 10 フレーム目の命令と、I/O レジスタの読み書き（どのドットで読み書きしたか）を trace.log に書く
./game-emulator headless -load-state start.state -stop-frame 10 -trace-file trace.log -trace-start-frame 10 -trace-instructions -trace-memory-access 0x2000-0x401F game.nes

# RAM の $0770 がいつ読み書きされたかだけを trace.log に書く
./game-emulator headless -load-state start.state -stop-frame 600 -trace-file trace.log -trace-memory-access 0x0770 game.nes
```

自動操作スクリプトは 1 行に「フレーム数 ボタン...」を書く。ボタンは `A` `B` `X` `Y` `L` `R` `SELECT` `START` `UP` `DOWN` `LEFT` `RIGHT`（大文字小文字は問わない。ハードに無いボタンは無視される）。何も押さないときはボタンの代わりに `-` だけを書く。`#` 以降はコメント。nes-go の入力スクリプト（`-input`）もそのまま読める。ただし実機に合わせて CPU のサイクル数などを直したので、処理落ちの出かたが変わり、同じ結果にならないことがある（[既知の課題](docs/development/roadmap.md#既知の課題)）。

```text
120 -          # 120 フレーム何もしない
2   START      # 2 フレーム START を押す
60  RIGHT B    # 60 フレーム右と B を押す
```

スクリプトのフレームは、`-load-state` で読み込んだ直後から数える。電源投入から再生するときは、ハードが最初のフレームでは入力を読まないので、2 フレーム目から数える（nes-go と同じ）。状態のファイルの形式は [docs/development/state-format.md](docs/development/state-format.md)。

macOS 版は署名していないため、初回は Gatekeeper にブロックされる。展開後に次を実行する。

```bash
xattr -d com.apple.quarantine ./game-emulator
```

## 開発

ソースから動かす・ビルドする手順と開発ルールは [docs/development/contributing.md](docs/development/contributing.md) にある。

```bash
go run ./cmd/game-emulator [ROM かフォルダ]
make check   # golangci-lint・govulncheck・go mod tidy の差分
make test
```

市販ゲームの ROM はリポジトリに含めない。

どこから読めばよいかは、Claude Code に「オンボーディングして」と頼むと、目的（コース: エミュレータの概要・ファミコン・ゲームボーイ）と経験を聞いたうえで、その時点のコードから読む順・図・確認課題をまとめたカリキュラムを作る（`.claude/skills/onboarding/`）。構成がよく変わるため、固定の入門ドキュメントは置いていない。

## ライセンス

[MIT](LICENSE)
