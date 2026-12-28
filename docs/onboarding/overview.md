# オンボーディング: エミュレータの概要

> このカリキュラムは、PR [#53](https://github.com/canpok1/game-emulator/pull/53) を main にマージした時点（2026-12-12）のコードから作った。そのコミットは `git log --oneline --grep='(#53)' origin/main` で引ける。各段階の終わりの「出典」に、その段階の説明が拠っているファイルと仕様・外部のページを挙げている。それより後に構成が変わっていれば、ファイルや関数の名前が合わないことがある。合わないところはコードを正として読み、気づいたら [README.md](./README.md#古くなっていたら) の手順で作り直す。

## コースと到達目標

コースの定義は `.claude/skills/onboarding/courses/overview.md`。game-emulator が何で、どう組み立てられていて、どこに何があるかをつかむ。ハードの中身には深入りしない。[ファミコンのコース](./nes.md) の前に終えるとよい。

1. 手元でビルド・テストを通し、画面なし（headless）で同梱 ROM を動かして画面を PNG に保存できる
2. このソフトでできること（ウィンドウ版・画面なし・AI からの操作）と、いま対応しているハード・これから足すハードを説明できる
3. 層（アプリケーション・インフラ・ドメイン）と依存の向きを説明し、新しいコードをどこに置くかを決められる。ルールを破ると何が止めるかを言える
4. ハードに共通の interface と、ハードの登録・ROM からハードを選ぶ仕組みを説明できる
5. ウィンドウ版でキーを押してから画面と音が出るまでの 1 フレームの流れを、呼び出しの順にたどれる。画面なしの実行との違いを言える
6. ハードに依らない機能（メニュー・ステート・自動操作スクリプト・電池付き RAM・外からの操作）がどこにあるかと、外部のライブラリや OS を包む場所を言える
7. 変更してから main に入るまでの流れ（チェック・テスト・PR・自己レビュー・CI）を説明できる

## 対象の読み手

中級: Go は書ける。CPU・メモリ・割り込みといった計算機の一般的な仕組みは知っているが、ファミコンやエミュレータの作りは詳しくない。Go の文法やハードの基礎の説明は省き、確認課題は「どこにあるか」に加えて「なぜそうなっているか」を聞く。

全体の目安は 5〜6 時間。

## 段階の一覧

| 段階 | 名前 | 目安 | 確かめる到達目標 |
|---|---|---|---|
| 0 | 動かしてみる | 30 分 | 1 |
| 1 | 全体像 | 30 分 | 2 |
| 2 | 層と依存の向き | 45 分 | 3 |
| 3 | ハードの境目 | 30 分 | 4 |
| 4 | 1 フレームの流れ | 60 分 | 5 |
| 5 | ハードの中身（名前とつながりだけ） | 15 分 | — |
| 6 | エミュレータの機能 | 45 分 | 6 |
| 7 | インフラ | 30 分 | 6 |
| 8 | テストと品質の仕組み | 45 分 | 7 |
| 9 | 最初の一歩 | 30 分 | 3・7 |

## 段階 0. 動かしてみる（目安 30 分）

**ねらい**: 手元でチェックとテストを通し、画面を出さずに同梱 ROM を動かして結果を PNG で見る。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `docs/development/contributing.md` | 「前提条件」（Go の版、Linux でウィンドウ版を動かすのに要るもの）と「よく使うコマンド」 |
| 2 | `Makefile` | `check`・`test` が何を呼ぶか |
| 3 | `docs/usage/headless.md` | フラグの一覧と例 |
| 4 | `test/roms/accuracycoin/README.md` | 同梱 ROM（AccuracyCoin、MIT）の入手先とライセンス |

### 確認課題

1. （目標 1）`make check` と `make test` を通す。C コンパイラや GL / X11 の開発ライブラリは要らない（contributing.md の「前提条件」）
2. （目標 1）次を動かし、できた `frame000060.png` を開く

   ```bash
   mkdir -p /tmp/ob
   go run ./cmd/game-emulator headless -stop-frame 60 -screenshot-frames 60 -screenshot-dir /tmp/ob test/roms/accuracycoin/AccuracyCoin.nes
   ```

3. （目標 1）`make test` はなぜ `CGO_ENABLED=0` でテストするのか。それでウィンドウ（ebiten）を使うパッケージもテストできるのはなぜか

<details><summary>答え合わせ</summary>

1. どちらも失敗の行が出ずに終わる。`make check` は golangci-lint・govulncheck・`go mod tidy` の差分、`make test` はすべてのパッケージのテスト（`Makefile`）
2. 標準エラーに `frame 60: /tmp/ob/frame000060.png` と `frame 60: done` が出て、PNG に AccuracyCoin のテスト項目の 1 ページ目（「CPU BEHAVIOR」「PAGE 1 / 22」）が写る
3. C コンパイラの無い環境でも同じように動かせ、すべてのパッケージが cgo 無しでビルドできることを確かめるため。ebiten は v2.10 からデスクトップのすべての OS で pure Go なので、ebiten を使うパッケージも cgo 無しでビルド・テストできる（ebiten が pure Go であることは contributing.md の「前提条件」が挙げる Ebitengine の公式のページ、ebiten を使うパッケージも含めて cgo 無しで通ることは `Makefile` の `test` を実際に動かした結果、architecture.md の「依存の向き」の注記）

</details>

### 出典

- リポジトリ: `docs/development/contributing.md`（「前提条件」「よく使うコマンド」）、`Makefile`（`check`・`test`）、`docs/usage/headless.md`、`cmd/game-emulator/headless.go`（フラグ）、`internal/infra/headless/headless.go`（`Run`）、`test/roms/accuracycoin/README.md`
- 仕様・外部: [Ebitengine のインストール](https://ebitengine.org/en/documents/install.html)（v2.10 からデスクトップは pure Go で、C コンパイラと開発ヘッダーが要らない）

## 段階 1. 全体像（目安 30 分）

**ねらい**: 何ができるソフトで、どのハードに対応していて、リポジトリのどこに何があるかをつかむ。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `README.md` | 「特徴」「対応状況」「使い方」 |
| 2 | `docs/usage/` | ウィンドウ版（`window.md`）・画面なし（`headless.md`）・自動操作スクリプト（`autoplay-script.md`）・AI からの操作（`mcp.md`） |
| 3 | `docs/development/roadmap.md` | 「進め方」の 1〜5。NES は nes-go から移植済み、次は GB |
| 4 | `cmd/game-emulator/main.go` | パッケージのコメントに、起動のしかた 4 通りがまとまっている |

### 図

```mermaid
flowchart LR
  user[人] -->|キーボード・ゲームパッド| win[ウィンドウ版]
  ai[AI] -->|MCP（HTTP）| win
  script[自動操作スクリプト] --> win
  script --> hl[画面なし headless]
  win --> scr[画面と音]
  hl --> out[PNG・MP4・ステート・実行ログ]
```

### 確認課題

1. （目標 2）起動のしかたを 4 つ挙げ、それぞれ何に使うかを言う
2. （目標 2）いま対応しているハードと、その制限（マッパー）、次に足すハードは何か。ブラウザ版を作らないのはどこに書いてあるか

<details><summary>答え合わせ</summary>

1. 引数なしか ROM・フォルダを渡してウィンドウで遊ぶ、`-mcp-listen-addr` を付けてウィンドウを AI に操作させる、`headless` で画面を出さずに動かして PNG・MP4・ステート・実行ログを取る、`-version` で版を見る（`cmd/game-emulator/main.go` のパッケージのコメント）
2. NES（マッパー0 とマッパー1）。次は GB（白黒）。ブラウザ版・スマートフォン版を作らないことは `docs/development/roadmap.md` の「進め方」の下の箇条書き

</details>

### 出典

- リポジトリ: `README.md`、`docs/usage/`、`docs/development/roadmap.md`（「進め方」）、`cmd/game-emulator/main.go`（パッケージのコメント）

## 段階 2. 層と依存の向き（目安 45 分）

**ねらい**: 3 つの層とパッケージの役割、依存してよい向きと、それを何が止めているかが分かる。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `docs/development/architecture.md` | 「層」「パッケージ」「依存の向き」。ポートの interface はそれを使うドメインのパッケージに置く |
| 2 | `.golangci.yml` | `depguard` の `rules`。architecture.md の表がそのまま lint のルールになっている |
| 3 | `internal/domain/emulator/storage.go` | ポート（ドメインが外のもの、たとえばファイル・音の出力・時計を使うための interface）の例。`Storage` の interface をドメインが持ち、`internal/infra/storage` が実装する |

### 図

`go list` の import から描いた、このモジュールの中の依存（テストは除く）。描き直すときは `.claude/skills/onboarding/scripts/survey.sh` の「パッケージと内部の依存」を使う。

```mermaid
flowchart TD
  subgraph app[アプリケーション層]
    cmd[cmd/game-emulator]
  end
  subgraph infra[インフラ層]
    desktop[infra/desktop]
    headless[infra/headless]
    mcp[infra/mcp]
    storage[infra/storage]
  end
  subgraph domain[ドメイン層]
    emulator[domain/emulator]
    machine[domain/machine]
    nes[domain/nes]
  end

  cmd --> desktop & headless & mcp & storage
  cmd --> emulator & machine & nes
  desktop --> emulator & machine
  headless --> emulator & machine
  mcp --> emulator & machine
  storage --> emulator
  emulator --> machine
  nes --> machine
```

### 確認課題

1. （目標 3）`internal/domain/emulator` から `internal/domain/nes` を import してよいか。だめなら何が止め、代わりにどうするか
2. （目標 3）ファイルを読み書きする処理を足したい。OS のファイルを直接開くコードと、「何を読むか決める」コードはそれぞれどの層に置くか
3. （目標 3）インフラのパッケージ同士（たとえば `infra/mcp` から `infra/desktop`）を import しない決まりがあるのはなぜか。つなぐ必要があるときはどこでつなぐか

<details><summary>答え合わせ</summary>

1. だめ。golangci-lint の depguard（`.golangci.yml` の `emulator` のルール）が失敗させる。`emulator` は `machine` の interface だけを通してハードを使い、ハードは `cmd/` から `Factory` で受け取る（architecture.md の「依存の向き」）
2. OS のファイルを開くのは `internal/infra/storage`、何を読むかを決めるのはドメイン（`internal/domain/emulator`）。ドメインは `emulator.Storage` の interface（`internal/domain/emulator/storage.go`）を通して使う
3. 外部依存ごとに 1 パッケージにして、差し替えや取り外しを 1 か所で済ませるため。組み合わせるのはアプリケーション層の `cmd/`（たとえば `cmd/game-emulator/window.go` が `emulator.App` の `Remote` を MCP のサーバーに渡し、`desktop.Run` に `App` を渡す）

</details>

### 出典

- リポジトリ: `docs/development/architecture.md`（「層」「パッケージ」「依存の向き」）、`.golangci.yml`（`depguard`）、`internal/domain/emulator/storage.go`、`cmd/game-emulator/window.go`、図は `.claude/skills/onboarding/scripts/survey.sh` の「パッケージと内部の依存」

## 段階 3. ハードの境目（目安 30 分）

**ねらい**: どのハードも同じ interface で扱う仕組みと、ROM からハードを選ぶ流れが分かる。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `internal/domain/machine/machine.go` | `Machine`（`RunFrame`・`Info`・`SaveState`・`LoadState`）、`Factory`（`System`・`Extensions`・`Detect`・`New`）、入出力の `Input`・`Output`、任意の `Tracer`・`MemoryReader`・`Battery` |
| 2 | `internal/domain/nes/machine.go` | `Factory` の実装と、`var _ machine.Machine = (*nes)(nil)` などの「満たしていること」の確認 |
| 3 | `internal/domain/emulator/catalog.go` | `Catalog.Open` が登録順に `Detect` を呼び、当たった `Factory` の `New` で電源を入れる |
| 4 | `cmd/game-emulator/main.go` | `newCatalog` がハードを登録する唯一の場所 |

### 図

```mermaid
sequenceDiagram
  participant cmd as cmd（newCatalog・openSession）
  participant cat as emulator.Catalog
  participant f as nes.Factory
  participant s as emulator.Session
  cmd->>cat: Open(ファイル名, ROM, Options)
  cat->>f: Detect(ファイル名, ROM)
  f-->>cat: true（iNES のヘッダ）
  cat->>f: New(ROM, Options)
  f-->>cat: machine.Machine
  cat-->>cmd: Machine, System
  cmd->>s: NewSession(Machine, ROM)
```

### 確認課題

1. （目標 4）GB を足すとき、`cmd/` で変える場所はどこか。`emulator` は変える必要があるか
2. （目標 4）実行ログ（`Tracer`）や電池付き RAM（`Battery`）が `Machine` に入っていないのはなぜか。使う側はどう確かめているか
3. （目標 4）NES の `Detect` はファイル名を見るか。では `Extensions` は何に使うか

<details><summary>答え合わせ</summary>

1. `cmd/game-emulator/main.go` の `newCatalog` に `Factory` を 1 つ足す。`emulator` は `machine` の interface だけを見ているので変えなくてよい
2. 全ハードに必須ではない機能なので、別の interface にして型アサーションで使う（`machine.go` の「以下は全ハードに必須ではない機能」）。たとえば `internal/infra/headless/headless.go` の `watchValues` は `s.Machine().(machine.MemoryReader)` で確かめ、無ければ何も出さない
3. 見ない（`nes.Factory.Detect` は `isINES` で中身だけ見る）。`Extensions` はフォルダの中から ROM の候補を絞るのに使う（`Catalog.IsROMName`。`Detect` は中身を読まないと判定できないので、読む前に絞る）

</details>

### 出典

- リポジトリ: `internal/domain/machine/machine.go`、`internal/domain/nes/machine.go`（`Factory`）、`internal/domain/emulator/catalog.go`（`Open`・`IsROMName`）、`cmd/game-emulator/main.go`（`newCatalog`・`openSession`）、`internal/infra/headless/headless.go`（`watchValues`）

## 段階 4. 1 フレームの流れ（目安 60 分）

**ねらい**: ウィンドウ版でキーを押してから画面と音が出るまでを、呼び出しの順にたどる。画面なしとの違いが分かる。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `cmd/game-emulator/window.go` | `runWindow` が `emulator.NewApp` で `App` を作り、`desktop.Run` に渡す |
| 2 | `internal/infra/desktop/desktop.go` | `game.Update`（入力を集める → メニュー → `App.RunRemote` → `Pacer.Tick`）と `game.Draw` |
| 3 | `internal/domain/emulator/pacer.go` | `Pacer.Frames` が音のたまり具合か経過時間で 1 ティックに 0〜2 フレーム（倍速ではその倍率を掛けた数まで）を決め、`Tick` が音を `AudioOut` に渡す。画面に出すのは最後の 1 フレームだけ（`step` に渡す `seen`） |
| 4 | `internal/domain/emulator/remote.go` | `App.StepInTick` が手の入力と AI が押しているボタンを合わせる（`withoutOpposites`）。画面に出ないフレームは、録画などが使わなければ画面を描くのを省く |
| 5 | `internal/domain/emulator/session.go` | `Session.step` が自動操作スクリプトか手の入力を 1P（1 つ目のコントローラ）に入れ、`Machine.RunFrame` を呼ぶ |
| 6 | `internal/domain/nes/machine.go` | `nes.RunFrame` は画面を描き終えるまで CPU を 1 命令ずつ進める（中身はファミコンのコース） |
| 7 | `internal/infra/headless/headless.go` | `Run` は速さ合わせもメニューも無く、`Session.Step(0)`（`Session.step` で画面を必ず描く）を全速で回す |

### 図

```mermaid
sequenceDiagram
  participant eb as ebiten（1 秒に 60 回）
  participant g as desktop.game
  participant app as emulator.App
  participant p as emulator.Pacer
  participant s as emulator.Session
  participant m as machine.Machine（NES）
  eb->>g: Update()
  g->>g: pressedButtons（キーボード・ゲームパッド）
  g->>app: メニューの操作・RunRemote()
  g->>p: Tick(step)
  loop Frames() 回（等速なら 0〜2）
    p->>app: StepInTick(hand, seen)
    app->>s: step(hand と AI のボタンを合わせたもの)
    s->>m: RunFrame(Input)
    m-->>s: Output（画面・音）
    p->>p: 音を AudioOut（audioQueue）へ（等速のとき）
  end
  p-->>g: 最後の画面
  eb->>g: Draw(screen)
  g->>eb: 画面を描く
```

### 確認課題

1. （目標 5）上の図の流れを、`game.Update` から `nes.RunFrame` まで、通る関数の名前で順に並べる
2. （目標 5）ウィンドウ版で 1 回の `Update` が 2 フレーム進めるのはどんなときか。0 フレームのときは
3. （目標 5）画面なしの実行は、ウィンドウ版と何が違うか。同じところはどこか
4. （目標 5）手を動かす: `internal/domain/emulator/pacer_test.go` を `go test ./internal/domain/emulator/ -run Pacer -v` で動かし、ケース名から `Frames` の決め方を確かめる

<details><summary>答え合わせ</summary>

1. `game.Update` → `pressedButtons`・`gamepads.pressedButtons` → `menuInput.update` → `App.RunRemote` → `Pacer.Tick` → `Pacer.Frames` → `App.StepInTick` → `Session.step` → `nes.RunFrame`。画面は `Update` が `g.frame` に残し、`game.Draw` が描く。音は `Tick` が `audioQueue.Write` に渡し、ebiten の音の再生が `audioQueue.Read` で読む
2. 音で合わせているときは、たまっている音が少ない（`audioLowFrames` 未満）と 2、多い（`audioHighFrames` 超）と 0。音が無いときと倍速のときは経過時間から決め、遅れていれば 2（倍速では 2 × 倍率）まで（`maxFramesPerTick`）。2 倍速なら、遅れていなくても毎回 2
3. 違い: 速さ合わせ（`Pacer`）・メニュー・手の入力・AI の操作が無く、`Session.Step(0)` を指定のフレーム数だけ全速で呼ぶ。入力は自動操作スクリプトだけ。同じ: `Session` と `Machine.RunFrame` は共通
4. `ok` で終わり、`TestPacerFramesByAudio`・`TestPacerFramesByClock` などのケース名に条件と結果が並ぶ（例: `when audio buffer is below low mark, run 2 frames`）

</details>

### 出典

- リポジトリ: `cmd/game-emulator/window.go`（`runWindow`）、`internal/infra/desktop/desktop.go`（`game.Update`・`game.Draw`・`followROM`）、`internal/infra/desktop/audio.go`（`audioQueue`）、`internal/domain/emulator/pacer.go`（`Frames`・`Tick`・`audioLowFrames`・`audioHighFrames`・`maxFramesPerTick`）、`internal/domain/emulator/remote.go`（`App.Step`・`RunRemote`）、`internal/domain/emulator/session.go`（`Step`）、`internal/domain/nes/machine.go`（`RunFrame`）、`internal/infra/headless/headless.go`（`Run`）、`internal/domain/emulator/pacer_test.go`
- 仕様・外部: [ebiten v2.10.7 のパッケージのドキュメント](https://pkg.go.dev/github.com/hajimehoshi/ebiten/v2@v2.10.7)（`Game.Update` は既定で 1/60 秒ごと）

## 段階 5. ハードの中身（名前とつながりだけ、目安 15 分）

**ねらい**: NES の部品の名前とつながりを知る。中身は [ファミコンのコース](./nes.md) で読む。

```mermaid
flowchart LR
  cpu[CPU] <-->|読み書き| bus[バス]
  bus <--> ram[RAM 2KB]
  bus <--> ppu[PPU 画面]
  bus <--> apu[APU 音]
  bus <--> cart[カートリッジ]
  bus <--> pad[コントローラ]
  ppu -->|NMI| cpu
  apu -->|IRQ| cpu
```

部品はすべて `internal/domain/nes/` の 1 パッケージにあり、ファイルの頭の名前（`cpu*.go`・`ppu*.go`・`apu*.go`・`bus*.go`・`cartridge.go`・`controller.go`）で分かれている。仕様の要約は `docs/spec/nes/README.md` から読める。

### 出典

- リポジトリ: `internal/domain/nes/`（ファイルの分け方）、`internal/domain/nes/bus.go`（`sendNMI`・`sendIRQ`）、`docs/spec/nes/README.md`
- 仕様・外部: [CPU memory map](https://www.nesdev.org/wiki/CPU_memory_map)、[NMI](https://www.nesdev.org/wiki/NMI)、[IRQ](https://www.nesdev.org/wiki/IRQ)

## 段階 6. エミュレータの機能（目安 45 分）

**ねらい**: ハードに依らない機能が `internal/domain/emulator` のどのファイルにあるかが分かる。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `internal/domain/emulator/app.go` | `App`。ROM を開く（`Open`・`OpenPath`・`OpenFolder`）、メニューの操作（`Press`・`Click`・`Drop`） |
| 2 | `internal/domain/emulator/menu.go` | `MenuView`。インフラはこれだけを見て描く。操作は `MenuKey` に直して渡す |
| 3 | `internal/domain/emulator/state.go`・`app_state.go` | ステートのファイルの外側（ハードと ROM の印）と、メニューからの保存・読み込み |
| 4 | `internal/domain/emulator/script.go`・`app_script.go` | 自動操作スクリプトの解析（`ParseScript`）と再生 |
| 5 | `internal/domain/emulator/app_battery.go` | 電池付き RAM の `.sav` の書き込みと控え |
| 6 | `internal/domain/emulator/video.go`・`app_video.go`・`video_queue.go` | 録画。動画を書くポート（`VideoEncoder`）と、始める・フレームをためる（`App.Step` から。書くのは別の goroutine）・止めて別の goroutine で保存する流れ（ファイルの先頭のコメント） |
| 7 | `internal/domain/emulator/remote.go` | `Remote`。外（MCP）からの操作を、ゲームループの `App.RunRemote` で順に行う |
| 8 | `internal/domain/emulator/config.go` | 設定（最近使った ROM・表示・常時録画） |
| 9 | `docs/development/state-format.md` | 「外側」と「NES」の節 |

### 確認課題

1. （目標 6）次を変えたいとき、どのファイルを開くか: (a) メニューの項目の文言、(b) ステートのファイル名の付け方、(c) 自動操作スクリプトの書式、(d) `.sav` を書く時機
2. （目標 6）AI が MCP からボタンを押すと、その操作はどの goroutine で、どこで行われるか。なぜそうしているか
3. （目標 6）別の ROM のステートを読み込もうとしたら、どこで断られるか

<details><summary>答え合わせ</summary>

1. (a) `internal/domain/emulator/menu.go` と、各機能のメニューのページ（`app_state.go` の `statesPage`、`app_script.go` の `scriptsPage` など）。(b) `app_state.go`（`statePrefix`・`newDatedPath`）。(c) `script.go`（書式の説明は `docs/usage/autoplay-script.md`）。(d) `app_battery.go`（`SaveBattery`・`Close`。呼ぶのは `desktop.game.Update`）
2. MCP のサーバーの goroutine は `Remote.do` で依頼を列に入れて待つだけ。実際に行うのはゲームループ（ebiten の `Update` の goroutine）の `App.RunRemote`。押すボタンは `Remote.Buttons` を `App.Step` が手の入力と OR する。`App` を変えるのをゲームループの goroutine だけにして、人の操作と AI の操作が同じ順番で 1 つずつ起きるようにするため（architecture.md の `internal/domain/emulator` の行、`remote.go` の `RunRemote` のコメント）
3. `internal/domain/emulator/state.go` の `LoadState` が `rom_sha256` を比べ、`machine.ErrStateForAnotherROM` で断る

</details>

### 出典

- リポジトリ: `internal/domain/emulator/` の `app.go`・`menu.go`・`state.go`・`app_state.go`・`script.go`・`app_script.go`・`app_battery.go`・`video.go`・`app_video.go`・`remote.go`・`config.go`、`docs/development/architecture.md`（`internal/domain/emulator` の行）、`docs/development/state-format.md`、`docs/usage/autoplay-script.md`

## 段階 7. インフラ（目安 30 分）

**ねらい**: 外部のライブラリや OS を包むパッケージと、それぞれが実装するポートが分かる。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `internal/infra/desktop/desktop.go`・`audio.go` | ebiten を包む。`audioQueue` が `emulator.AudioOut`、`SystemClock` が `emulator.Clock` を実装する |
| 2 | `internal/infra/storage/storage.go` | `OS` が `emulator.Storage` を実装する。書き込みは一時ファイルに書いてから置き換える |
| 3 | `internal/infra/headless/headless.go`・`trace.go`、`internal/infra/ffmpeg/ffmpeg.go` | PNG・MP4（ffmpeg を外部のコマンドとして動かす。`emulator.VideoEncoder` の実装で、ウィンドウ版の録画も使う）・実行ログ |
| 4 | `internal/infra/mcp/mcp.go` | MCP の SDK を包む。ツールは `Controller`（`emulator.Remote` が満たす）の操作を呼ぶだけ |
| 5 | `cmd/game-emulator/mcp.go` | HTTP で待ち受けるのは `cmd/` |

### 確認課題

1. （目標 6）ebiten を `internal/domain/emulator` から使ってはいけないのはなぜか。音の出力が要るとき、ドメインは何を通して使うか
2. （目標 6）MCP に新しいツールを足すとき、変えるパッケージを 2 つ挙げる

<details><summary>答え合わせ</summary>

1. ドメインが特定のライブラリ（ウィンドウ・入力・音）に縛られ、画面の無い実行やテストで偽物に差し替えられなくなるため。depguard が止める（`.golangci.yml` の `ebiten` のルール）。音は `emulator.AudioOut`（`internal/domain/emulator/pacer.go`）を通し、`internal/infra/desktop/audio.go` の `audioQueue` が実装する
2. 操作の中身を `internal/domain/emulator/remote.go`（`Remote`）に足し、`internal/infra/mcp/mcp.go` の `NewServer` でツールとして登録する（`Controller` の interface にも足す）。使い方は `docs/usage/mcp.md` に書く

</details>

### 出典

- リポジトリ: `internal/infra/desktop/desktop.go`・`audio.go`、`internal/infra/storage/storage.go`、`internal/infra/headless/`、`internal/infra/mcp/mcp.go`（`Controller`・`NewServer`）、`cmd/game-emulator/mcp.go`、`internal/domain/emulator/pacer.go`（`AudioOut`・`Clock`）、`.golangci.yml`（`depguard` の `ebiten`）、`docs/usage/mcp.md`

## 段階 8. テストと品質の仕組み（目安 45 分）

**ねらい**: 変更してから main に入るまでに、何が何を確かめるかが分かる。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `docs/development/testing.md` | テストの種類と置き場所、テーブル駆動、テスト用 ROM |
| 2 | `internal/domain/emulator/fake_test.go` | `emulator` のテストは偽の `Machine`・`Factory` を使う |
| 3 | `test/it/accuracycoin_test.go` | AccuracyCoin の項目ごとの結果を `test/roms/accuracycoin/expected.tsv` と比べる |
| 4 | `docs/development/contributing.md` | 「開発ルールを強制するツール」「CI」「ブランチと PR」 |
| 5 | `docs/development/review.md`・`REVIEW.md` | ドラフトの PR、自己レビュー、チェックリスト |
| 6 | `.github/workflows/` | `test.yml`・`pr-title.yml`・`pr-checklist.yml`・`release.yml` |

### 確認課題

1. （目標 7）`internal/domain/emulator` の関数から `fmt.Errorf("%w", err)` のように文脈の無いエラーを返すと、どこで止まるか。`fmt.Println` を使ったときは
2. （目標 7）PR のタイトルを「fix bug」にしてドラフトを解除するとどうなるか。チェックリストに 1 つチェックが残っていたら
3. （目標 7）変更してから main に入るまでの流れを、手元・PR・CI・マージに分けて並べる

<details><summary>答え合わせ</summary>

1. どちらも `make check`（golangci-lint）。文脈の無い書式は gocritic の ruleguard（`tools/ruleguard/rules.go`）、`fmt.Print*` は forbidigo（contributing.md の「開発ルールを強制するツール」）。CI の `test.yml` でも同じく止まる
2. `pr-title.yml` が「種別：内容」の形でないとして失敗する。チェックが残っていれば `pr-checklist.yml` が失敗する（タイトルは contributing.md の「CI」「PR のタイトルとコミットの件名」、チェックリストは review.md の「ルール」）
3. 作業ブランチを切る → 変更して `make check`・`make test` → ドラフトの PR（タイトルは「種別：内容」）→ 自己レビュー（`/code-review` とレビューのエージェント）と指摘への対応 → チェックリストをすべてチェック → ドラフトを解除 → CI（`test`・`title`・`checklist`）が通る → main へスカッシュマージ

</details>

### 出典

- リポジトリ: `docs/development/testing.md`、`docs/development/contributing.md`（「開発ルールを強制するツール」「CI」「PR のタイトルとコミットの件名」）、`docs/development/review.md`（「ルール」）、`REVIEW.md`、`tools/ruleguard/rules.go`、`.golangci.yml`、`.github/workflows/`、`internal/domain/emulator/fake_test.go`、`test/it/accuracycoin_test.go`

## 段階 9. 最初の一歩（目安 30 分）

**ねらい**: 小さな変更を 1 つ選び、どこを変えて何を確かめるかを書き出せる。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `docs/development/roadmap.md` | 「既知の課題」 |
| 2 | `docs/usage/headless.md` | フラグの一覧 |
| 3 | `cmd/game-emulator/headless.go`・`internal/infra/headless/headless.go` | フラグを読む場所と、`Options` を使う場所 |

### 確認課題

1. （目標 3・7）練習として「`headless` に、PNG のファイル名の頭に付ける文字列を選ぶフラグを足す」とする。変えるファイル（コード・テスト・ドキュメント）と、PR のタイトルを書き出す。実際に PR まで進めるかは任意

<details><summary>答え合わせ</summary>

1. フラグを読むのは `cmd/game-emulator/headless.go`、値を使うのは `internal/infra/headless/headless.go`（`Options` に足し、`Run` の PNG のパスを作るところで使う）。テストは `internal/infra/headless/headless_test.go` と `cmd/game-emulator/main_test.go`（テーブル駆動でケースを足す）。ドキュメントは `docs/usage/headless.md` のフラグの表。フラグの名前は `docs/development/coding-rules.md` の「コマンドのオプション名」に従う。タイトルは「機能追加：画面なしの実行で PNG のファイル名の頭を選べるようにする」のような形

</details>

### 出典

- リポジトリ: `docs/development/roadmap.md`、`docs/usage/headless.md`、`docs/development/coding-rules.md`（「コマンドのオプション名」）、`cmd/game-emulator/headless.go`、`internal/infra/headless/headless.go`・`headless_test.go`、`cmd/game-emulator/main_test.go`

## 到達目標のチェックリスト

- [ ] 1: 段階 0 の課題 1〜3
- [ ] 2: 段階 1 の課題 1・2
- [ ] 3: 段階 2 の課題 1〜3、段階 9 の課題 1
- [ ] 4: 段階 3 の課題 1〜3
- [ ] 5: 段階 4 の課題 1〜4
- [ ] 6: 段階 6 の課題 1〜3、段階 7 の課題 1・2
- [ ] 7: 段階 8 の課題 1〜3、段階 9 の課題 1

## 最近変わったところ

作った時点の直近の変更のうち、読んだ内容に関わるもの。このあたりは資料が古くなりやすい。

- AI が MCP でウィンドウを操作する機能（`-mcp-listen-addr`、[#47](https://github.com/canpok1/game-emulator/pull/47)）。段階 6 の `Remote`、段階 7 の `internal/infra/mcp`
- 画面なしで画面と音を MP4 に保存する（`-video-file`、[#46](https://github.com/canpok1/game-emulator/pull/46)）。段階 7 の `internal/infra/ffmpeg/ffmpeg.go`（ウィンドウ版の録画も同じものを使う）
- 実行ログに、指定の範囲のアドレスの読み書きを書く（`-trace-memory-access`、[#40](https://github.com/canpok1/game-emulator/pull/40)）。ファミコンのコースの段階 0
- 自己レビューに、前提を知らない読み手の役のレビュー（`readability-reviewer`）が加わった（[#51](https://github.com/canpok1/game-emulator/pull/51)）。段階 8
