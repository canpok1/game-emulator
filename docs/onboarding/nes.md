# オンボーディング: ファミコン（NES）

> このカリキュラムは、PR [#53](https://github.com/canpok1/game-emulator/pull/53) を main にマージした時点（2026-12-12）のコードから作った。そのコミットは `git log --oneline --grep='(#53)' origin/main` で引ける。各段階の終わりの「出典」に、その段階の説明が拠っているファイルと仕様・外部のページを挙げている。それより後に構成が変わっていれば、ファイルや関数の名前が合わないことがある。合わないところはコードを正として読み、気づいたら [README.md](./README.md#古くなっていたら) の手順で作り直す。

## コースと到達目標

コースの定義は `.claude/skills/onboarding/courses/nes.md`。NES のハードの振る舞いを、仕様要約とコードの両方から読めるようにし、小さな修正を自分で入れられるようにする。

前提のコースは [エミュレータの概要](./overview.md) の到達目標 3〜5（層と依存、ハードの境目、1 フレームの流れ）。終えていなければ、先に概要のコースの段階 2〜4 を読む。

1. NES の部品（CPU・バス・PPU・APU・カートリッジ・コントローラ）のつながりと、CPU のアドレスがどの部品に振り分けられるかを説明できる
2. CPU が 1 命令を実行するあいだに、PPU と APU がどう進むか（1 サイクルの中の順番）を説明できる
3. CPU の命令表・アドレッシング・命令の本体がどこにあり、命令を 1 つ追うことができる
4. PPU が 1 ドットごとに何をし、どこで画面を描き終えたと判断して 1 フレームが終わるかを説明できる。割り込み（NMI）が CPU に届く道を言える
5. APU のチャンネルとサンプルが画面のフレームの出力にどう乗るかを説明できる
6. 部品ごとの状態がステートのファイルにどう入るかを説明できる
7. 振る舞いを直すときに読む仕様要約と出典を選べ、実機とのずれの一覧（既知の課題）と精度テスト ROM の結果を読める
8. 実行ログ（命令ごと・アドレスの読み書きごと）を取り、ある値がいつ読み書きされたかを調べられる
9. 既知の課題から小さなものを 1 つ選び、変えるファイル・足すテスト・更新するドキュメントを挙げられる

## 対象の読み手

中級: Go は書ける。計算機の一般的な仕組み（CPU・メモリ・割り込み）は知っているが、ファミコンやエミュレータの作りは詳しくない。このコースでは、さらに概要のコースを終えているものとする。NES の部品は各段階の頭に短く説明し、確認課題は「なぜ」「変えたら何が起きるか」まで聞く。

全体の目安は 7〜8 時間。

## 段階の一覧

段階の番号は概要のコースと同じ並び（`.claude/skills/onboarding/SKILL.md` の「段階」）に合わせている。2〜4 は段階 1 にまとめ、6 は 5-6 に含めた。5-1〜5-6 は段階 5（ハードの中身）を部品ごとに分けたもの。

| 段階 | 名前 | 目安 | 確かめる到達目標 |
|---|---|---|---|
| 0 | 動かして実行ログを取る | 30 分 | 8 |
| 1 | 概要のおさらい（全体像・層・ハードの境目・1 フレーム） | 15 分 | — |
| 5-1 | メモリマップとバス | 45 分 | 1 |
| 5-2 | CPU と 1 サイクルの中の順番 | 60 分 | 2・3 |
| 5-3 | PPU とフレームの区切り・NMI | 60 分 | 4 |
| 5-4 | APU と音のサンプル | 45 分 | 5 |
| 5-5 | カートリッジとコントローラ | 30 分 | 1 |
| 5-6 | 状態（ステート） | 30 分 | 6 |
| 7 | 仕様要約・既知の課題・精度テスト | 45 分 | 7 |
| 8 | NES のテスト | 30 分 | 7 |
| 9 | 最初の一歩 | 45 分 | 9 |

## 段階 0. 動かして実行ログを取る（目安 30 分）

**ねらい**: 同梱の精度テスト ROM（AccuracyCoin）で、命令ごとの実行ログと、アドレスの読み書きのログを取れる。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `docs/usage/headless.md` | `-trace-file`・`-trace-instructions`・`-trace-memory-access`・`-trace-start-frame`・`-trace-stop-frame`・`-print-memory` |
| 2 | `internal/domain/machine/machine.go` | `Tracer` と `TraceOptions` |
| 3 | `internal/domain/nes/cpu_trace.go` | 命令ごとの 1 行の形（`cpuTrace.String`）。アドレス・命令のバイト・命令・レジスタ・`PPU:`（PPU のドットとライン）・`CYC:`（それまでの CPU サイクル数） |
| 4 | `internal/domain/nes/trace.go` | 読み書きごとの 1 行の形（`memoryAccess.String`） |

### 確認課題

1. （目標 8）最初の 2 フレームの命令ごとの実行ログを取り、先頭の 2 行を見る

   ```bash
   mkdir -p /tmp/ob
   go run ./cmd/game-emulator headless -stop-frame 2 -trace-file /tmp/ob/trace.log -trace-instructions test/roms/accuracycoin/AccuracyCoin.nes
   head -3 /tmp/ob/trace.log
   ```

2. （目標 8）10 フレーム目に `$2002`（PPUSTATUS）が読まれた位置だけをログに取る。コマンドを自分で組み立てる
3. （目標 8）1 行目の `CYC:7` と `PPU:  0,  0` は何を表すか。電源を入れてからこの命令までに 7 サイクル進んでいるのに、PPU が進んでいないのはなぜか

<details><summary>答え合わせ</summary>

1. `--- frame 1 ---` のあとに `8004  85 00     STA $00 = 00 ... PPU:  0,  0 CYC:7`、`8006  08        PHP ... PPU:  9,  0 CYC:10` のような行が出る
2. `go run ./cmd/game-emulator headless -stop-frame 10 -trace-file /tmp/ob/acc.log -trace-memory-access 0x2002 -trace-start-frame 10 test/roms/accuracycoin/AccuracyCoin.nes`。`R $2002 = $1F  PPU:337,240` のような、読み書き・アドレス・値・PPU の位置の行が出る
3. `CYC` はこの命令の前までの CPU サイクル数（リセットの 7 サイクル）、`PPU:` は PPU のドットとライン（`cpu_trace.go` の `String` が `t.dot, t.scanline` の順に書く）。実機の仕様ではなく、この実装が電源投入の直後の PPU を 7 CPU サイクル止めてから動かす取り決めにしているため（nes-go に合わせたもの。`internal/domain/nes/machine.go` の `powerOnPPUDelayCycles`、roadmap.md の「本体」）。次の行で 3 サイクル進むと PPU が 9 ドット進んでいる

</details>

### 出典

- リポジトリ: `docs/usage/headless.md`、`internal/domain/machine/machine.go`（`Tracer`・`TraceOptions`）、`internal/domain/nes/cpu_trace.go`（`String`）、`internal/domain/nes/trace.go`（`memoryAccess.String`）、`internal/domain/nes/machine.go`（`powerOnPPUDelayCycles`・`step`）、`docs/development/roadmap.md`（「本体」）

## 段階 1. 概要のおさらい（目安 15 分）

概要のコースの到達目標 3〜5 を、NES の側から見直す。

- NES はすべて `internal/domain/nes` の 1 パッケージで、部品はファイルで分かれている。外から見えるのは `Factory` だけ（`internal/domain/nes/machine.go`）
- `nes` は `machine.Machine` を満たし、任意の `MemoryReader`・`Battery`・`Tracer` も満たす（`var _ ... = (*nes)(nil)` の並び）
- `emulator.Session` が 1 フレームごとに呼ぶ `nes.RunFrame` が入口。ここから下がこのコースの中身

### 出典

- リポジトリ: `internal/domain/nes/machine.go`

## 段階 5-1. メモリマップとバス（目安 45 分）

**ねらい**: CPU のアドレスがどの部品に振り分けられ、PPU のアドレス空間がどうつながっているかが分かる。

NES の CPU は 16 ビットのアドレスで RAM・PPU のレジスタ・APU と I/O のレジスタ・カートリッジを読み書きする。PPU は別に 14 ビットのアドレス空間を持ち、パターン（CHR）・ネームテーブル・パレットを読む。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `docs/spec/nes/memory-map.md` | CPU と PPU のアドレス空間、ミラー、OAMDMA |
| 2 | `internal/domain/nes/bus.go` | `bus` の持つもの（RAM・ネームテーブル・パレット・つながる部品）、`readNoTick`・`readMemory`・`writeNoTick`（CPU 側の振り分け）、`readPPU`・`writePPU`・`paletteIndex`（PPU 側） |
| 3 | `internal/domain/nes/bus.go` の先頭 | `busPPU`・`busAPU`・`busCPU`。バスから見た部品の interface |
| 4 | `internal/domain/nes/bus_dma.go` | `serviceDMA`。OAMDMA と DMC の DMA で CPU を止める。`dmaRead` は DMA の読み出し（APU・コントローラのレジスタとのぶつかり方） |
| 5 | `internal/domain/nes/machine.go` | `newNES` が部品を作ってバスにつなぐ順 |

### 図

```mermaid
flowchart LR
  cpu[CPU] -->|read / write| bus
  subgraph bus[bus（CPU のアドレス）]
    r0["$0000-$1FFF RAM 2KB（ミラー）"]
    r1["$2000-$3FFF PPU のレジスタ（8 バイトごとのミラー）"]
    r2["$4000-$4013・$4015・$4017 APU"]
    r3["$4014 OAMDMA"]
    r4["$4016・$4017 コントローラ"]
    r5["$6000-$FFFF カートリッジ（PRG-RAM・PRG-ROM。カートリッジの領域は $4020 から。マッパー0 は $6000 から）"]
  end
  ppu[PPU] -->|readPPU / writePPU| ppubus
  subgraph ppubus[bus（PPU のアドレス）]
    p0["$0000-$1FFF CHR（カートリッジ）"]
    p1["$2000-$3EFF ネームテーブル（ミラーリングはカートリッジ）"]
    p2["$3F00-$3FFF パレット"]
  end
```

### 確認課題

1. （目標 1）CPU が `$0800` を読むと何が返るか。`$3FFA` に書くとどの部品のどのレジスタに届くか
2. （目標 1）`$4000`〜`$4014` を読むと何が返るか。根拠のコードと仕様要約の節は
3. （目標 1）`$3F10` に書いた値は `palette` のどの添字に入るか。なぜそうなっているか

<details><summary>答え合わせ</summary>

1. `$0800` は RAM のミラーなので `$0000` の値（`readMemory` の `addr&0x07FF`）。`$3FFA` は `$2000`〜`$3FFF` の範囲で 8 バイトごとのミラーなので `$2002`（PPUSTATUS）にあたり、`ppu.writeRegister` に届く（`writeNoTick`）
2. 何もつながっていないのでオープンバス（データバスに最後に載った値、`bus.openBus`）。根拠は `readMemory` の最後のコメントと、NESdev Wiki の Open bus behavior（「$4000-$4014 と $4018-$7FFF の読み出しはどの回路もデコードしない」）。`docs/spec/nes/memory-map.md` の「CPU のアドレス空間」にも同じことがある
3. 添字 0（`$3F00` と同じ）。`$3F10`・`$3F14`・`$3F18`・`$3F1C` はスプライトのパレットの 0 番の色で、BG の `$3F00`・`$3F04`・`$3F08`・`$3F0C` のミラーだから（`paletteIndex`、`docs/spec/nes/ppu.md` のパレット）

</details>

### 出典

- リポジトリ: `docs/spec/nes/memory-map.md`（「CPU のアドレス空間」「PPU のアドレス空間」「OAMDMA」）、`docs/spec/nes/ppu.md`（「パレット」）、`internal/domain/nes/bus.go`（`readNoTick`・`readMemory`・`writeNoTick`・`readPPU`・`writePPU`・`paletteIndex`）、`internal/domain/nes/bus_dma.go`、`internal/domain/nes/machine.go`（`newNES`）
- 仕様・外部: [CPU memory map](https://www.nesdev.org/wiki/CPU_memory_map)、[Open bus behavior](https://www.nesdev.org/wiki/Open_bus_behavior)（`$4000`〜`$4014` の読み出しはオープンバス）、[PPU memory map](https://www.nesdev.org/wiki/PPU_memory_map)、[PPU palettes](https://www.nesdev.org/wiki/PPU_palettes)、[DMA](https://www.nesdev.org/wiki/DMA)

## 段階 5-2. CPU と 1 サイクルの中の順番（目安 60 分）

**ねらい**: 命令がどう引かれて実行されるか、CPU の 1 サイクルのあいだに PPU と APU がどう進むかが分かる。

CPU（2A03 の 6502 部分）は、命令の 1 サイクルごとにバスを 1 回読むか書く。この実装はその性質を使い、**バスの読み書き 1 回を 1 サイクル** として、そのたびに PPU と APU を進める。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `docs/spec/nes/cpu.md` | レジスタ、フラグ、アドレッシングモード、割り込み |
| 2 | `internal/domain/nes/cpu.go` | `step`（リセット・止まっている・命令）、`execute`（割り込みの受け付けか命令の実行）、`read`・`write`・`endCycle` |
| 3 | `internal/domain/nes/cpu_opcodes.go` | `opcodes`（256 個の命令表。名前・アドレッシングモード・公式か・本体） |
| 4 | `internal/domain/nes/cpu_addressing.go` | `address`・`writeAddress`・`operandValue`。インデックスを足すサイクルのダミーの読み出し |
| 5 | `internal/domain/nes/cpu_op_*.go` | 命令の本体。種類ごと（`load`・`alu`・`modify`・`flow`・`stack`・`unofficial`） |
| 6 | `internal/domain/nes/bus.go` | `read`・`write` が `tick` → 読み書き → `tickEnd` の順に呼ぶ。メモリだけの読み書きは `skipCycle` で数えるだけにすることがあり、数えた分は `applySkippedCycles` がまとめて進める |
| 7 | `internal/domain/nes/machine.go` | `tick`（PPU 2 ドットと APU 1 サイクル）、`tickEnd`（PPU 1 ドット。数えるだけにしてよいサイクル数も決める）、`tickSkipped`（数えた分をまとめて進める）、`ppuDotsBeforeAccess`・`ppuDotsPerCPUCycle` |
| 8 | `internal/domain/nes/idle_loop.go` | `skipIdleLoop`（CPU が割り込みを待って同じ所を回っているだけなら、次の知らせの手前まで周回をまとめて進める）。結果は 1 命令ずつ進めるのと同じ |

### 図

```mermaid
sequenceDiagram
  participant c as cpu
  participant b as bus
  participant n as nes（tick・tickEnd）
  participant p as ppu
  participant a as apu
  c->>b: read(addr)（1 サイクル）
  Note over b: PPU・APU が CPU に何も知らせないあいだ、メモリの読み書きは<br/>サイクルを数えるだけにして、すぐ値を返す（quietCycles）
  b->>n: tickSkipped(数えたサイクル数)（数えていれば、まとめて進める）
  b->>b: serviceDMA（DMA があれば CPU を止めて先に行う）
  b->>n: tick()
  n->>p: advance(2)（計算は先送りすることがある）
  n->>a: advance()（計算は先送りすることがある）
  b->>b: cpuRead(addr)（ここで読む）
  b->>n: tickEnd()
  n->>p: advance(1)
  n->>b: quietCycles（数えるだけにしてよい残りのサイクル数）を決める
  b-->>c: 値
  c->>c: endCycle（NMI の線と IRQ を見る）
```

### 確認課題

1. （目標 3）段階 0 で取った実行ログの `8004  85 00  STA $00` を、命令表の行から本体まで追う。この命令は何サイクルか。それは実行ログのどこで確かめられるか
2. （目標 2）CPU の 1 サイクルで PPU は何ドット、APU は何サイクル進むか。それを決めている定数と関数はどこか
3. （目標 2）PPU のレジスタを読む位置を、サイクルの頭（PPU を進める前）に変えたら、何がずれるか
4. （目標 3）`LDA $1234,X` でページをまたぐと 1 サイクル増える。その余分なサイクルで何が起きているか

<details><summary>答え合わせ</summary>

1. `cpu_opcodes.go` の `0x85: {"STA", modeZeroPage, true, opSTA}` → `cpu_op_load.go` の `opSTA` → `store` → `writeAddress` → `cpu.write` → `bus.write`。オペコードの読み出し・オペランドの読み出し・書き込みの 3 サイクル。実行ログの次の行の `CYC` が 7 から 10 に増えている
2. PPU は 3 ドット（`docs/spec/nes/ppu.md` の「クロックとフレームの構成」）、APU は 1 サイクル。3 ドットのうち 2 ドットを読み書きの前、1 ドットを読み書きのあとに進めるのは、この実装の取り決め。実機では読み書きの位置が CPU と PPU の電源投入時の位置関係で少し変わるのを、1 通りに決めている（roadmap.md の「既知の課題」の CPU）。`internal/domain/nes/machine.go` の `ppuDotsBeforeAccess`・`ppuDotsPerCPUCycle` と `nes.tick`・`nes.tickEnd`
3. 読み書きの位置が 2 ドット早くなるので、VBlank フラグが立つドット（ライン 241 の dot 1）の前後で `$2002` を読んだときの結果や NMI が出るかどうかが変わる。AccuracyCoin の結果も変わりうる（roadmap.md の「既知の課題」の CPU と本体の節に、いまの位置と実機との差がある）
4. 下位バイトにインデックスを足した、上位を直す前のアドレスをダミーで読む（`cpu_addressing.go` の `dummyReadIfPageCrossed`）。読み出しなので、そのアドレスが PPU や APU のレジスタなら副作用も起きる

</details>

### 出典

- リポジトリ: `docs/spec/nes/cpu.md`（「サイクル数」「割り込み」「アドレッシングモード」）、`docs/spec/nes/ppu.md`（「クロックとフレームの構成」: CPU 1 サイクル = PPU 3 ドット）、`docs/development/roadmap.md`（「既知の課題」の CPU と本体: 読み書きの前に 2 ドット・あとに 1 ドットはこの実装の決め方）、`internal/domain/nes/cpu.go`、`internal/domain/nes/cpu_opcodes.go`、`internal/domain/nes/cpu_addressing.go`（`dummyReadIfPageCrossed`）、`internal/domain/nes/cpu_op_load.go`（`opSTA`・`store`）、`internal/domain/nes/bus.go`（`read`・`write`・`tick`・`tickEnd`）、`internal/domain/nes/machine.go`（`tick`・`tickEnd`・`ppuDotsBeforeAccess`・`ppuDotsPerCPUCycle`）
- 仕様・外部: [CPU addressing modes](https://www.nesdev.org/wiki/CPU_addressing_modes)、[Instruction reference](https://www.nesdev.org/wiki/Instruction_reference)、[Cycle reference chart](https://www.nesdev.org/wiki/Cycle_reference_chart)

## 段階 5-3. PPU とフレームの区切り・NMI（目安 60 分）

**ねらい**: PPU が 1 ドットごとに何をするか、どこで 1 フレームが終わるか、NMI が CPU に届く道が分かる。

PPU（2C02）は 1 ラインに 341 ドット、1 フレームに 262 ライン（0〜239 が描くライン、240 がポストレンダー、241〜260 が VBlank、261 がプリレンダー）進む。描くラインでは背景（BG）とスプライトを 1 ドットずつ取り出して画面に描く。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `docs/spec/nes/ppu.md` | クロックとフレームの構成、レジスタ、内部レジスタ v / t / x / w、VBlank と NMI、スプライト0ヒット |
| 2 | `internal/domain/nes/ppu.go` の先頭 | `screenWidth`・`screenHeight`・`ppuDotsPerLine`・`ppuPostRenderLine`・`ppuVBlankLine`・`ppuPreRenderLine` |
| 3 | `internal/domain/nes/ppu.go` | `step`（1 ドットの処理の並び）、`stepStatus`（VBlank の始まりとプリレンダーライン）、`nextDot`（奇数フレームのドット飛ばし）、`renderPixel` |
| 4 | `internal/domain/nes/ppu_run.go` | PPU を速く進める入口。`advance`（CPU から見えるところまで計算を先送りする）、`catchUp`（レジスタの読み書きなどの前に、先送りした分を計算する）、`run`（ポストレンダーラインに入ったら true）、`stepMany`（まとめて進められるところは `step` の代わりに 8 ドットずつなどで進める）。結果は `step` を 1 ドットずつ呼ぶのと同じ。画面を使わないフレーム（おもに倍速で、ウィンドウに出ないもの）は、省けるラインを `ppu_hidden.go` の `stepHiddenLine` で色を決めずに進める |
| 5 | `internal/domain/nes/ppu_background.go`・`ppu_sprite.go`・`ppu_scroll.go` | BG の取り出し、スプライトの評価と取り出し、スクロール |
| 6 | `internal/domain/nes/machine.go` | `runPPU` が `frameReady` を立て、`step` の終わりの `takeFrameReady` で `RunFrame` から返る |
| 7 | `internal/domain/nes/cpu.go` | `receiveNMI`・`sampleNMI`・`endCycle`・`execute`。PPU が出す NMI の線（PPUCTRL で NMI を有効にしていて VBlank のあいだ有効になる）を、CPU がサイクルの終わりに見る。実機の /NMI は low で有効（立ち下がりで検出）だが、コードの `nmiLevel` は有効を true で持つ |

### 図

```mermaid
sequenceDiagram
  participant p as ppu
  participant b as bus
  participant c as cpu
  participant n as nes
  Note over p: ライン 240 に入る
  p-->>n: advance が true
  n->>n: frameReady = true（いまの命令を終えたら RunFrame から返る）
  Note over p: ライン 241・dot 1（stepStatus）
  p->>p: status.vblank = true
  p->>b: sendNMI(PPUCTRL で NMI 有効 かつ VBlank フラグ)
  b->>c: receiveNMI(true)（nmiLevel）
  c->>c: サイクルの終わり（endCycle → sampleNMI）で上がったのを見つけて shouldNMI
  c->>c: 命令の最後から 2 番目のサイクルの判定 → 次の execute で interrupt(vectorNMI)
```

### 確認課題

1. （目標 4）`nes.RunFrame` が返るのは PPU がどこに来たときか。VBlank の始まりとどちらが先か
2. （目標 4）VBlank の始まりから CPU が NMI のベクタを読むまでを、関数の名前で並べる
3. （目標 4）描画が有効な奇数フレームで 1 ドット飛ばすのはどこか。描画を止めているときはどうなるか
4. （目標 4）命令の途中で画面を描き終えたら、`RunFrame` はその場で返るか

<details><summary>答え合わせ</summary>

1. ポストレンダーライン（ライン 240）に入ったとき（`ppu.run`）。VBlank の始まり（ライン 241 の dot 1）より 1 ライン早い。`RunFrame` が先に返り、VBlank の始まりと NMI は次の `RunFrame` の中で起きる
2. `ppu.stepStatus` → `ppu.sendNMI` → `bus.sendNMI` → `cpu.receiveNMI`（`nmiLevel`）→ `cpu.endCycle` → `cpu.sampleNMI`（`shouldNMI`）→ `pollCur`・`pollPrev` → 命令の終わりの `instructionPoll` で `pending` → 次の `execute` → `interrupt(vectorNMI)`
3. `ppu.nextDot` で、プリレンダーラインの dot 339 の次を dot 0（ライン 0）にする（`ppuDotOddFrameSkip`）。描画を止めているときは飛ばさず、1 フレームは 341 × 262 ドットのまま（`docs/spec/nes/ppu.md` の「クロックとフレームの構成」。実機がそうなっている理由は出典に無い）
4. 返らない。その命令を終えてから返る（`nes.step` の終わりの `takeFrameReady`。roadmap.md の「本体」）

</details>

### 出典

- リポジトリ: `docs/spec/nes/ppu.md`（「クロックとフレームの構成」「VBlank と NMI」）、`docs/spec/nes/cpu.md`（「割り込み」）、`docs/development/roadmap.md`（「本体」）、`internal/domain/nes/ppu_run.go`（`advance`・`catchUp`・`run`・`stepMany`）、`internal/domain/nes/ppu.go`（`step`・`stepStatus`・`nextDot`・`sendNMI`・`ppuDotOddFrameSkip`）、`internal/domain/nes/bus.go`（`sendNMI`）、`internal/domain/nes/cpu.go`（`receiveNMI`・`sampleNMI`・`endCycle`・`instructionPoll`・`execute`）、`internal/domain/nes/machine.go`（`runPPU`・`takeFrameReady`）
- 仕様・外部: [PPU frame timing](https://www.nesdev.org/wiki/PPU_frame_timing)（341 ドット × 262 ライン、奇数フレームで (339, 261) から (0, 0) へ飛ぶ）、[PPU rendering](https://www.nesdev.org/wiki/PPU_rendering)（ライン 240 は何もしない、ライン 241 の dot 1 で VBlank フラグと NMI）、[NMI](https://www.nesdev.org/wiki/NMI)（VBlank フラグと PPUCTRL の NMI 有効の両方で線が下がる）、[CPU interrupts](https://www.nesdev.org/wiki/CPU_interrupts)（命令の最後から 2 番目のサイクルの終わりの線の状態、分岐命令の例外）

## 段階 5-4. APU と音のサンプル（目安 45 分）

**ねらい**: APU のチャンネルが CPU のサイクルに合わせて進み、そのフレームの音のサンプルとして `Output` に乗るまでが分かる。

APU は矩形波 2 つ・三角波・ノイズ・DMC の 5 チャンネルを持ち、フレームカウンタが 1/4・1/2 フレームごとにエンベロープや長さカウンタを進める。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `docs/spec/nes/apu.md` | レジスタ、フレームカウンタ、各チャンネル、ミキサー |
| 2 | `internal/domain/nes/apu.go` | `step`（CPU 1 サイクルごと。フレームカウンタ・タイマー・サンプル）、`updateIRQ`、`takeAudio` |
| 3 | `internal/domain/nes/apu_run.go` | APU を速く進める入口。`advance`（CPU から見えるところまで計算を先送りする）、`catchUp`（レジスタの読み書きなどの前に、先送りした分を計算する）、`run`（出力が変わらないあいだを `skip` でまとめて進める）。結果は `step` を 1 サイクルずつ呼ぶのと同じ |
| 4 | `internal/domain/nes/apu_pulse.go`・`apu_triangle.go`・`apu_noise.go`・`apu_dmc.go` | チャンネルごとの `clockTimer`・`output` |
| 5 | `internal/domain/nes/apu_frame_counter.go` | 1/4・1/2 フレームの区切りとフレーム割り込み |
| 6 | `internal/domain/nes/apu_mixer.go` | `mixAPU`（近似の表で 5 チャンネルを混ぜる） |
| 7 | `internal/domain/nes/apu_sampler.go` | `apuSampler`。CPU サイクルごとの値を平均してサンプルレートに間引き、ハイパスとローパスを通す |
| 8 | `internal/domain/nes/machine.go` | `RunFrame` が `takeAudio` で左右同じ値の `StereoSample` にして返す |

### 図

```mermaid
flowchart LR
  tick["nes.tick → apu.advance（CPU 1 サイクル。計算は先送りする）"] -->|CPU に知らせる前・レジスタの読み書きの前| run[apu.run]
  run --> fc[フレームカウンタ]
  run --> ch[5 チャンネルのタイマー]
  ch --> mix[mixAPU]
  mix --> smp["apuSampler.add・addMany（平均・フィルタ）"]
  smp -->|RunFrame の終わり| out["Output.Audio（StereoSample）"]
  fc -->|フレーム割り込み| irq[updateIRQ → bus.sendIRQ]
```

### 確認課題

1. （目標 5）矩形波と三角波のタイマーは、それぞれ何 CPU サイクルごとに進むか。どこで分けているか
2. （目標 5）サンプルレートが 48000 Hz のとき、1 フレームの `Output.Audio` にはおよそ何サンプル入るか。計算に使う値はどこにあるか
3. （目標 5）`machine.Options.SampleRate` を 0 にすると音はどうなるか。それはどんなときに使われるか

<details><summary>答え合わせ</summary>

1. 三角波は CPU 1 サイクルごと、矩形波は APU サイクル（CPU 2 サイクル）ごと。`apu.step` の `a.cycles%2 == 1` のところ（まとめて進めるときは `apu.skip` の `pulseClocks`）
2. 48000 ÷ 60.0988 ≒ 799 サンプル。サンプルレートは `internal/infra/desktop/audio.go` の `SampleRate`、FPS は `internal/domain/nes/machine.go` の `fps`
3. `apuSampler` を作らないので `takeAudio` が nil を返し、音が出ない（`newNES` のコメント、`apu.takeAudio`）。ウィンドウ版の `-disable-sound`（フラグは `cmd/game-emulator/main.go`、効くのは `window.go` の `runWindow`）と、`-video-file` を付けない画面なしの実行（`cmd/game-emulator/headless.go`。動画を作るときだけ `VideoSampleRate` にする）

</details>

### 出典

- リポジトリ: `docs/spec/nes/apu.md`（「矩形波」「三角波」「フレームカウンタ」「ミキサー」）、`internal/domain/nes/apu.go`（`step`・`updateIRQ`・`takeAudio`）、`internal/domain/nes/apu_run.go`（`advance`・`run`・`skip`）、`internal/domain/nes/apu_mixer.go`（`mixAPU`）、`internal/domain/nes/apu_sampler.go`、`internal/domain/nes/machine.go`（`fps`・`newNES`・`takeAudio`）、`internal/infra/desktop/audio.go`（`SampleRate`）、`cmd/game-emulator/main.go`・`window.go`・`headless.go`（`-disable-sound`・`VideoSampleRate`）
- 仕様・外部: [APU](https://www.nesdev.org/wiki/APU)（三角波のタイマーは CPU サイクルごと、矩形波は CPU 2 サイクルごと。Wiki はノイズと DMC も 2 サイクルごととするが、`docs/spec/nes/apu.md` とこの実装は周期を CPU サイクルで表して毎サイクル数えるので、結果は同じ）、[APU Mixer](https://www.nesdev.org/wiki/APU_Mixer)、[APU Frame Counter](https://www.nesdev.org/wiki/APU_Frame_Counter)

## 段階 5-5. カートリッジとコントローラ（目安 30 分）

**ねらい**: iNES の ROM からカートリッジができるまでと、コントローラの読み方が分かる。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `docs/spec/nes/cartridge.md` | iNES 形式、マッパー0（NROM）・マッパー1（MMC1）、ミラーリング |
| 2 | `internal/domain/nes/cartridge.go` | `parseINESHeader`・`newCartridge`・`newMapper`（マッパー0・1 以外は断る）、`readPRG`・`readCHR`（`banks` でバンクの配置を引く）、`nametable`（ミラーリング）。マッパーごとの回路は `cartridge_nrom.go`・`cartridge_mmc1.go` |
| 3 | `docs/spec/nes/controller.md` | `$4016` / `$4017` の読み方、ストローブ |
| 4 | `internal/domain/nes/controller.go` | `controllerButtons` の順、`load`（フレームの頭で 1 回）、`read` |
| 5 | `internal/domain/nes/machine.go` | `step` の頭で `bus.pads[...].load` |

### 確認課題

1. （目標 1）マッパー2 の ROM を開くとどこで何のエラーになるか。ウィンドウ版ではどう見えるか
2. （目標 1）垂直ミラーリングのとき、PPU の `$2800` はどのネームテーブルの面になるか
3. （目標 1）フレームの途中でボタンの状態が変わらないのはなぜか。それは実機と同じか

<details><summary>答え合わせ</summary>

1. `newCartridge` の中の `newMapper` が `errUnsupportedMapper` で断り、`Factory.New` → `Catalog.Open` がエラーを返す。ウィンドウ版の引数で渡すとウィンドウを開く前に失敗して終わる（`cmd/game-emulator/window.go` の `runWindow`）。ドラッグ&ドロップやメニューから開くと、開けなかった理由がメニューの下に出る（`internal/domain/emulator/app.go` の `Drop` の `openErrorMessage` → `MenuView.Message`）
2. 面 0（`$2000` と同じ）。`cartridge.nametable` の `mirroringVertical` で `t &= 0x01`
3. ボタンの状態は `RunFrame` の頭で 1 回だけ `controller.load` で受け取るため。実機はストローブを下ろした瞬間にラッチするので、同じではない（roadmap.md の「バス・コントローラ」）

</details>

### 出典

- リポジトリ: `docs/spec/nes/cartridge.md`（「ネームテーブルのミラーリング」）、`docs/spec/nes/controller.md`、`internal/domain/nes/cartridge.go`（`newCartridge`・`nametable`・`errUnsupportedMapper`）、`internal/domain/nes/controller.go`、`internal/domain/nes/machine.go`（`step`）、`cmd/game-emulator/window.go`（`runWindow`）、`internal/domain/emulator/app.go`（`Drop`）、`docs/development/roadmap.md`（「バス・コントローラ」）
- 仕様・外部: [INES](https://www.nesdev.org/wiki/INES)、[NROM](https://www.nesdev.org/wiki/NROM)、[Mirroring](https://www.nesdev.org/wiki/Mirroring)（垂直ミラーリングは PPU の A10 を CIRAM の A10 につなぐ）、[Standard controller](https://www.nesdev.org/wiki/Standard_controller)（A, B, Select, Start, 上, 下, 左, 右 の順、8 回のあとは 1、ストローブが 1 のあいだは A）

## 段階 5-6. 状態（ステート）（目安 30 分）

**ねらい**: 部品ごとの状態がステートのファイルにどう入り、読み込みで何を確かめるかが分かる。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `docs/development/state-format.md` | 「方針」「外側」「NES」「状態を足すとき」 |
| 2 | `internal/domain/emulator/state.go` | 外側（`format`・`version`・`system`・`rom_sha256`）で包む |
| 3 | `internal/domain/nes/machine_state.go` | `nesState`（`nes`・`cpu`・`ppu`・`apu`・`bus`）、`stateVersion`、`SaveState`・`LoadState` |
| 4 | `internal/domain/nes/cpu_state.go`・`ppu_state.go`・`apu_state.go`・`bus_state.go` | 部品ごとの JSON のキーと範囲の確かめ |
| 5 | `internal/domain/nes/machine_state_test.go` | 保存して読み込むと同じフレームが同じ順で出るか |

### 確認課題

1. （目標 6）CPU の状態のうち、レジスタ以外にステートに入る値を 3 つ挙げ、それぞれが無いと読み込んだあと何が狂うかを言う
2. （目標 6）PPU に新しい内部の値を足したとき、ステートで何をしなければならないか。`stateVersion` を上げるのはどんなときか
3. （目標 6）ステートはいつ保存してよいか。命令の途中で保存しないのはなぜか

<details><summary>答え合わせ</summary>

1. `cpu_state.go` の `nmi_pending`（受け付けを待つ NMI が消える）、`irq_line`（IRQ の線の状態が消える）、`nmi_line`（NMI の線の前の状態。上がったことを二重に見つける・見落とす）、`interrupt_poll`（命令の終わりで判定した割り込みが消える）、`jammed`（止まった CPU が動き出す）など
2. `ppu_state.go` の `ppuState` にキーを足し、`state`・読み込みの両方で扱う。値の範囲を確かめ、`docs/development/state-format.md` の NES の表に足す。読み込みは電源投入の直後の値を初期値にして、JSON にあるキーだけ上書きするので、キーを足すだけなら版は上げない。キーの意味が変わり古い JSON を正しく読めなくなるときだけ上げる（`machine_state.go` の先頭のコメント、state-format.md の「状態を足すとき」）
3. `RunFrame` の合間（フレームを描き終えたところ）だけ。命令の途中の Go の関数の中の位置は JSON にできないため。`RunFrame` が返る位置を区切りにすると、読み込んだあとの次の `RunFrame` の入力から続きを再生できる（state-format.md の「いつ保存するか」）

</details>

### 出典

- リポジトリ: `docs/development/state-format.md`、`internal/domain/emulator/state.go`、`internal/domain/nes/machine_state.go`、`internal/domain/nes/cpu_state.go`・`ppu_state.go`・`apu_state.go`・`bus_state.go`、`internal/domain/nes/machine_state_test.go`

## 段階 7. 仕様要約・既知の課題・精度テスト（目安 45 分）

**ねらい**: 振る舞いを直すときに何を読み、実機とのずれと精度テストの結果をどう読むかが分かる。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `docs/spec/README.md` | 書き方のルール、Claude Code での使われ方 |
| 2 | `docs/spec/nes/README.md` | 部品ごとの要約と関係するコード、マッパー0 の市販 ROM で特に効く点 |
| 3 | `.claude/rules/spec-nes-*.md` | コードのパスと要約の結び付け（`paths`） |
| 4 | `docs/development/roadmap.md` | 「既知の課題」（部品ごと） |
| 5 | `test/roms/accuracycoin/expected.tsv` | 項目ごとの結果（`PASS`・`FAIL(エラーコード)` など） |
| 6 | `test/it/accuracycoin_test.go` | 結果の読み取りと `-update-accuracycoin` |

### 確認課題

1. （目標 7）PPU のスプライト0ヒットの振る舞いを直したい。読む仕様要約の節と、そこに無いときの出典は。Claude Code を使っていれば、どのファイルを開くと要約が示されるか
2. （目標 7）`expected.tsv` で PPU の項目（2 列目が `PPU` で始まるもの）を 1 つ選び、その振る舞いが書いてある仕様要約の節と、実装しているファイルを挙げる
3. （目標 7）直して AccuracyCoin の結果が変わったら、何を更新するか

<details><summary>答え合わせ</summary>

1. `docs/spec/nes/ppu.md` のスプライト0ヒットの節。無ければ NESdev Wiki（節ごとの出典）。`internal/domain/nes/ppu*.go` を開くと `.claude/rules/spec-nes-ppu.md` が読み込まれる
2. 例: `$2004 Stress Test`。`docs/spec/nes/ppu.md` のスプライト評価の節（描画中に `$2004` を読むとスプライトの回路が使っている値が見え、値は読み出しサイクルの終わりのもの）。実装は `internal/domain/nes/ppu_sprite.go`（評価・取得）と `ppu.go` の `readRegister`・`latchOAMData`、読み出しの終わりに取り直すのは `bus.go` の `read`。いまは 147 項目すべて合格なので、`FAIL` の行は無い（直して不合格が出たら、roadmap.md の「既知の課題」に書く）
3. `go test ./test/it/ -run TestAccuracyCoin -update-accuracycoin` で `expected.tsv` を書き直し、差分を PR に書く。合格の数が変わったら README の「対応状況」、画像（`docs/images/accuracycoin.png`）、roadmap.md の「既知の課題」も直す（testing.md の「テスト用 ROM」）。CPU のサイクル数が変わる修正なら、手元で市販 ROM の自動操作スクリプトがずれないかも確かめる（roadmap.md の「既知の課題」の頭）

</details>

### 出典

- リポジトリ: `docs/spec/README.md`、`docs/spec/nes/README.md`、`docs/spec/nes/ppu.md`（「スプライト0ヒット」）、`.claude/rules/spec-nes-ppu.md`、`docs/development/roadmap.md`（「既知の課題」）、`docs/development/testing.md`（「テスト用 ROM」）、`test/roms/accuracycoin/expected.tsv`、`test/it/accuracycoin_test.go`
- 仕様・外部: [PPU OAM](https://www.nesdev.org/wiki/PPU_OAM)、[PPU registers](https://www.nesdev.org/wiki/PPU_registers)

## 段階 8. NES のテスト（目安 30 分）

**ねらい**: NES の部品のテストと、精度テスト ROM のテストの書き方が分かる。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `docs/development/testing.md` | テーブル駆動、ケース名の形、テスト用 ROM |
| 2 | `internal/domain/nes/cpu_test.go` | 命令のテストと実行ログの形のテスト |
| 3 | `internal/domain/nes/ppu_test.go`・`ppu_sprite_test.go` | PPU の内部の値を直接置いて 1 ドットずつ確かめる |
| 4 | `internal/domain/nes/bus_test.go` | アドレスごとの振り分け |
| 5 | `test/it/state_test.go` | AccuracyCoin の実行中に保存・読み込みしても同じ画面と状態になるか |

### 確認課題

1. （目標 7）`go test ./internal/domain/nes/ -run TestPPU -v` を動かし、ケース名を 3 つ読んで、どの振り分け（条件と期待）を確かめているかを言う
2. （目標 7）NES の部品のテストが同じパッケージ（`package nes`）にあるのはなぜか。`test/it/` のテストとの違いは

<details><summary>答え合わせ</summary>

1. `when <条件>, <期待する結果>` の形のケース名が並ぶ。条件は PPU の内部の位置や値、期待はフラグや読み出し値
2. 非公開の部品（`ppu`・`cpu`・`bus`）の内部の値を直接置いて確かめるため（testing.md の「テストの種類と置き場所」）。`test/it/` は公開している `nes.Factory` だけを使い、ROM を通しで動かす

</details>

### 出典

- リポジトリ: `docs/development/testing.md`、`internal/domain/nes/cpu_test.go`・`ppu_test.go`・`ppu_sprite_test.go`・`bus_test.go`、`test/it/state_test.go`

## 段階 9. 最初の一歩（目安 45 分）

**ねらい**: 既知の課題から小さなものを 1 つ選び、変えるファイル・テスト・ドキュメントを書き出す。

### 読むもの

| 順 | ファイル・ドキュメント | 何を見るか |
|---|---|---|
| 1 | `docs/development/roadmap.md` | 「既知の課題」。1 行で書かれ、関係する部品が 1 つのもの |
| 2 | `docs/development/review.md` | PR を出すときのルール |

### 確認課題

1. （目標 9）既知の課題の「スプライト0ヒットは X = 0（dot 1）でも立つ（実機は dot 2 から）」を直すとする。読む仕様要約、変える関数、足すテスト、確かめること、更新するドキュメント、PR のタイトルを書き出す。実際に PR まで進めるかは任意

<details><summary>答え合わせ</summary>

1. 仕様要約は `docs/spec/nes/ppu.md` のスプライト0ヒット（節の出典の NESdev Wiki の PPU registers・PPU OAM）。変えるのは `internal/domain/nes/ppu.go` の `renderPixel` の、スプライト0ヒットを立てる条件。テストは `internal/domain/nes/ppu_test.go` か `ppu_sprite_test.go` に、X = 0 で立たず X = 1 で立つケースをテーブルで足す。確かめるのは `make check`・`make test`、AccuracyCoin の結果（変わったら `expected.tsv` を書き直す）、手元で市販 ROM の自動操作スクリプト。ドキュメントは roadmap.md の既知の課題からその行を消す。タイトルは「バグ修正：スプライト0ヒットを X = 0 では立てない」のような形

</details>

### 出典

- リポジトリ: `docs/development/roadmap.md`（「PPU」のスプライト0ヒットの行）、`docs/spec/nes/ppu.md`（「スプライト0ヒット」）、`internal/domain/nes/ppu.go`（`renderPixel`）、`docs/development/review.md`、`docs/development/testing.md`
- 仕様・外部: [PPU rendering](https://www.nesdev.org/wiki/PPU_rendering)（スプライト0ヒットは早くても cycle 2 で立つ）、[PPU OAM](https://www.nesdev.org/wiki/PPU_OAM)

## 到達目標のチェックリスト

- [ ] 1: 段階 5-1 の課題 1〜3、段階 5-5 の課題 1〜3
- [ ] 2: 段階 5-2 の課題 2・3
- [ ] 3: 段階 5-2 の課題 1・4
- [ ] 4: 段階 5-3 の課題 1〜4
- [ ] 5: 段階 5-4 の課題 1〜3
- [ ] 6: 段階 5-6 の課題 1〜3
- [ ] 7: 段階 7 の課題 1〜3、段階 8 の課題 1・2
- [ ] 8: 段階 0 の課題 1〜3
- [ ] 9: 段階 9 の課題 1

## 最近変わったところ

作った時点の直近の変更のうち、読んだ内容に関わるもの。このあたりは資料が古くなりやすい。

- CPU のバスの読み書きごとに PPU・APU を進めるようにし、サイクルの中の順番を実機に合わせた（[#32](https://github.com/canpok1/game-emulator/pull/32)・[#34](https://github.com/canpok1/game-emulator/pull/34)）。段階 5-2
- 割り込みの判定と DMA を CPU のサイクル単位にした（[#33](https://github.com/canpok1/game-emulator/pull/33)）。段階 5-2・5-3
- PPU のスプライト評価・スプライトと BG の取得をドット単位にし、`step` を処理ごとの関数に分けた（[#36](https://github.com/canpok1/game-emulator/pull/36)〜[#38](https://github.com/canpok1/game-emulator/pull/38)・[#45](https://github.com/canpok1/game-emulator/pull/45)）。段階 5-3
- CPU の命令の本体を種類ごとのファイル（`cpu_op_*.go`）にまとめ、命令表のサイクル数をなくした（[#41](https://github.com/canpok1/game-emulator/pull/41)・[#42](https://github.com/canpok1/game-emulator/pull/42)）。段階 5-2
- NES の状態を版 2 にし、nes-go の状態のファイルを読む仕組みをやめた（[#44](https://github.com/canpok1/game-emulator/pull/44)）。段階 5-6
- 実行ログに、指定の範囲のアドレスの読み書きを書けるようにした（[#40](https://github.com/canpok1/game-emulator/pull/40)）。段階 0
