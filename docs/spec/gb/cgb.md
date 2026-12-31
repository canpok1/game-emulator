# GBC（ゲームボーイカラー）で増えるもの

GBC（CGB）は、白黒の GB（DMG）と同じ CPU に、メモリのバンク・カラーパレット・VRAM への DMA・倍速モードを足したもの。ここには DMG との違いだけを書く。DMG と同じところは部品ごとの要約（[README.md](./README.md#部品ごとの要約)）を読む。

出典: [GBC Enhancements](https://gbdev.io/pandocs/CGB_Registers.html)

## CGB モードと互換モード

GBC はカートリッジのヘッダの `$0143`（[cartridge.md](./cartridge.md#gbc-のフラグ0143)）を見て、2 つのモードのどちらかで動く。

| モード | 入る条件 | 動き |
|---|---|---|
| CGB モード | `$0143` の bit 7 が 1（`$80`・`$C0`） | この要約の機能をすべて使える |
| 互換モード（Non-CGB モード） | それ以外（白黒の GB 用） | DMG と同じように動く。GBC のレジスタはほとんど読むと `$FF` で書けない。起動 ROM がタイトルから選んだ色（互換パレット）を付ける |

- 実際には、起動 ROM が `$0143` を見て `$FF4C`（SYS）に書くことでモードが決まる。起動 ROM が外れると変えられない
- CGB モードのソフトは、電源投入時の A レジスタが `$11` かどうかで GBC で動いているかを見分ける（下の「電源投入」）
- 互換モードでも DMG と細かく違うところがある（Pan Docs の Spurious STAT interrupts など）

出典: [GBC Enhancements](https://gbdev.io/pandocs/CGB_Registers.html#unlocking-enhancements--compatibility-mode)、[The Cartridge Header](https://gbdev.io/pandocs/The_Cartridge_Header.html#0143--cgb-flag)、[Power Up Sequence](https://gbdev.io/pandocs/Power_Up_Sequence.html#behavior)

## 増える I/O レジスタ

| アドレス | 名前（昔の名前） | 要約 | 互換モードで読むと |
|---|---|---|---|
| `$FF4C` | SYS（KEY0） | 起動 ROM だけが書く。bit 2 = 1 で互換モード | — |
| `$FF4D` | SPD（KEY1） | 下の「倍速モード」 | `$FF` |
| `$FF4F` | VBK | 下の「VRAM のバンク」 | `$FE` |
| `$FF51`〜`$FF55` | VDMA_SRC_HIGH/LOW・VDMA_DEST_HIGH/LOW・VDMA_LEN（HDMA1〜5） | 下の「VRAM への DMA」 | `$FF` |
| `$FF56` | RP | 下の「赤外線」 | `$FF` |
| `$FF68`〜`$FF6B` | BGPI・BGPD・OBPI・OBPD（BCPS・BCPD・OCPS・OCPD） | 下の「カラーパレット」 | （下の節） |
| `$FF6C` | OPRI | 下の「スプライトの重なりの優先」 | `$FF` |
| `$FF70` | WBK（SVBK） | 下の「WRAM のバンク」 | `$FF` |
| `$FF72`〜`$FF75` | 名前なし | 下の「用途の分からないレジスタ」 | （下の節） |
| `$FF76`〜`$FF77` | PCM12・PCM34 | 下の「音の出力を読むレジスタ」 | 出典に記述が無い |

出典: [Memory Map](https://gbdev.io/pandocs/Memory_Map.html#io-ranges)、[Hardware Registers](https://gbdev.io/pandocs/Hardware_Reg_List.html)

## WRAM のバンク（WBK `$FF70`）

CGB モードの WRAM は 32KB で、4KB ずつ 8 つのバンクに分かれる。

- `$C000`〜`$CFFF` はいつもバンク 0
- `$D000`〜`$DFFF` は WBK の bit 0〜2 で選んだバンク（1〜7）。**0 を書くとバンク 1** になる
- WBK は読み書きできる（bit 0〜2。使われていないビットは 1 で読める）
- エコー RAM（`$E000`〜`$FDFF`）は `$C000`〜`$DDFF` と同じものが見えるので、`$F000` 以降は選んだバンクが見える

出典: [GBC Enhancements](https://gbdev.io/pandocs/CGB_Registers.html#ff70--wbk-cgb-mode-only-wram-bank)、[Memory Map](https://gbdev.io/pandocs/Memory_Map.html)

## VRAM のバンク（VBK `$FF4F`）

CGB モードの VRAM は 16KB で、8KB ずつ 2 つのバンクに分かれる。CPU から `$8000`〜`$9FFF` に見えるのは VBK の bit 0 で選んだバンク。

- VBK は bit 0 だけが意味を持ち、ほかのビットは書いても無視され 1 で読める（バンク 0 なら `$FE`、バンク 1 なら `$FF`）
- **バンク 1 の `$8000`〜`$97FF` もタイルデータ**で、バンク 0 と同じ形。背景とスプライトは、属性のビットでどちらのバンクのタイルを使うか選ぶ
- **バンク 1 の `$9800`〜`$9FFF` は背景マップの属性**（下の節）。バンク 0 の同じ位置のタイル番号 1 つに属性 1 バイトが対応する
- 画面はバンクの選択と関係なく、両方のバンクを同時に読む
- VRAM を読み書きできる時間は DMG と同じ（モード 3 のあいだは読めず書けない。[memory-map.md](./memory-map.md#vram-と-oam-を読み書きできる時間)）

出典: [GBC Enhancements](https://gbdev.io/pandocs/CGB_Registers.html#vram-banks)、[Tile Maps](https://gbdev.io/pandocs/Tile_Maps.html#bg-map-attributes-cgb-mode-only)

## 背景マップの属性

VRAM バンク 1 の `$9800`〜`$9FFF`。ウィンドウにも同じく効く。

| ビット | 意味 |
|---|---|
| bit 7 | 優先。1 なら、この背景の色番号 1〜3 はスプライトより手前に出る（下の「背景とスプライトの優先」） |
| bit 6 | 上下反転 |
| bit 5 | 左右反転 |
| bit 4 | 使われない（読み書きはできる） |
| bit 3 | タイルのバンク（0 = VRAM バンク 0、1 = VRAM バンク 1） |
| bit 0〜2 | 背景のカラーパレットの番号（0〜7） |

出典: [Tile Maps](https://gbdev.io/pandocs/Tile_Maps.html#bg-map-attributes-cgb-mode-only)

## スプライトの属性（OAM の 4 バイト目）

CGB モードでは、OAM の属性のうち DMG のパレットのビットが使われず、下の 4 ビットに意味が付く。

| ビット | CGB モード | DMG・互換モード |
|---|---|---|
| bit 7 | 背景が手前（DMG と同じ） | 同じ |
| bit 6・5 | 上下・左右反転 | 同じ |
| bit 4 | 使われない | OBP0 か OBP1 か |
| bit 3 | タイルのバンク（0 = VRAM バンク 0、1 = VRAM バンク 1） | 使われない |
| bit 0〜2 | スプライトのカラーパレットの番号（0〜7） | 使われない |

出典: [Object Attribute Memory](https://gbdev.io/pandocs/OAM.html#byte-3--attributesflags)

## スプライトの重なりの優先（OPRI `$FF6C`）

2 つのスプライトの不透明なドットが重なったとき、どちらを出すかの決め方。

- **DMG・互換モード**: X 座標の小さいほうが手前。X が同じなら OAM で前にあるほうが手前（[ppu.md](./ppu.md#重なったときの優先)）
- **CGB モード**: **OAM で前にあるほうが手前**。X 座標は見ない
- OPRI の bit 0 が、この 2 つのどちらを使うかを表す（0 = CGB の決め方、1 = DMG の決め方）。起動 ROM が互換モードのときに 1 を書く。起動 ROM が外れたあとに書いたときは、少なくともすぐには効かない（それ以上は出典でも確かめ中）
- 1 ラインに出すスプライトの選び方（OAM の前から 10 個）は DMG と同じ

スプライトどうしの優先を決めてから、選ばれたスプライトのドットについて背景との優先を見る（背景が手前の属性はスプライトどうしの優先に使わない）。

出典: [Object Attribute Memory](https://gbdev.io/pandocs/OAM.html#drawing-priority)、[GBC Enhancements](https://gbdev.io/pandocs/CGB_Registers.html#ff6c--opri-cgb-mode-only-object-priority-mode)

## 背景とスプライトの優先

CGB モードでは LCDC の bit 0 の意味が変わる。

- **DMG・互換モード**: LCDC bit 0 = 0 で背景とウィンドウを出さない（白）（[ppu.md](./ppu.md#lcdcff40)）
- **CGB モード**: LCDC bit 0 は**背景の優先を効かせるか**。0 にしても背景とウィンドウは出たままで、スプライトがいつも手前に出る

CGB モードで、スプライトの不透明なドットと背景のドットが重なったとき：

1. 背景の色番号が 0 なら、スプライトが手前
2. そうでなく LCDC bit 0 が 0 なら、スプライトが手前
3. そうでなく背景の属性の bit 7 とスプライトの属性の bit 7 がどちらも 0 なら、スプライトが手前
4. それ以外は背景が手前

LCDC bit 1（スプライトを出す）は DMG と同じく効く。

出典: [Tile Maps](https://gbdev.io/pandocs/Tile_Maps.html#bg-to-obj-priority-in-cgb-mode)、[LCDC](https://gbdev.io/pandocs/LCDC.html#lcdc0--bg-and-window-enablepriority)、[Pixel FIFO](https://gbdev.io/pandocs/pixel_fifo.html#pixel-rendering)

## カラーパレット（BGPI `$FF68`・BGPD `$FF69`・OBPI `$FF6A`・OBPD `$FF6B`）

CGB モードの色は、背景用 8 パレットとスプライト用 8 パレットで、1 パレットは 4 色。色は BGP・OBP0・OBP1 ではなくこのパレットから取る。

- 1 色は 2 バイト（リトルエンディアン）の 15 ビット：bit 0〜4 = 赤、bit 5〜9 = 緑、bit 10〜14 = 青。bit 15 は無視される
- パレットのメモリ（CRAM）は背景用 64 バイト・スプライト用 64 バイトで、アドレスの空間には出てこない。番地のレジスタ（BGPI・OBPI）とデータのレジスタ（BGPD・OBPD）を通して読み書きする
  - パレット `p` の色 `c` は、番地 `p × 8 + c × 2`（下位バイト）と `+1`（上位バイト）
- 番地のレジスタ：bit 0〜5 = 番地（0〜63）、bit 7 = 自動加算。bit 6 は使われない。番地のレジスタはいつでも読み書きできる
- **自動加算**：bit 7 が 1 のとき、データのレジスタに**書く**たびに番地が 1 増える（63 の次は 0）。書き込みがモード 3 で無視されたときも増える。**読んでも増えない**
- データのレジスタは、**モード 3 のあいだ書いても無視され、読むと `$FF`**
- スプライトのパレットの色 0 は使われない（いつも透明）
- 互換モードでは、データのレジスタは普通に読み書きできるが自動加算は効かない
- 起動 ROM のあと（CGB モード）、背景のパレットはすべて白にされている。スプライトのパレットは決まっていない

GBC の液晶は、同じ RGB 値でも PC の画面と色の見え方が違う（明るい色が白っぽく、色が混ざる）。どう変換して出すかは決まっていない。

出典: [Palettes](https://gbdev.io/pandocs/Palettes.html#lcd-color-palettes-cgb-only)、[Accessing VRAM and OAM](https://gbdev.io/pandocs/Accessing_VRAM_and_OAM.html#accessing-vram-or-gbc-palettes)、[Power Up Sequence](https://gbdev.io/pandocs/Power_Up_Sequence.html#behavior)

## VRAM への DMA（`$FF51`〜`$FF55`）

ROM・外部 RAM・WRAM から VRAM へ、16 バイト単位で CPU より速く写す。まとめて写す **GDMA** と、HBlank ごとに 16 バイトずつ写す **HDMA** がある。

- 写し元（`$FF51` 上位・`$FF52` 下位）と写し先（`$FF53` 上位・`$FF54` 下位）は書くだけのレジスタ。どちらも下位 4 ビットは 0 として扱う
  - 写し元は `$0000`〜`$7FF0` か `$A000`〜`$DFF0`。VRAM を写し元にするとでたらめな値が写る。バンクのある範囲は、写すときに選ばれているバンクから読む。`$E000` 以上を写し元にしたときは Pan Docs に記述が無い。SameBoy は `$F000` 以上とみなし、VRAM と同じく読まずに直前のバスの値を写す（実機の個体によって違うとしている）
  - 写し先は VRAM の中（`$8000`〜`$9FF0`）。写すときに VBK で選ばれているバンクへ書く。上位 4 ビットは転送のあいだ無視されるが数え続け、あふれると転送が止まる（そのときのレジスタの状態は出典でも調べ中）
  - 内部の写し元・写し先の番地は、転送しながら進み、転送が終わってもそのまま残る（次の転送で書き直さなくてよい）
- VDMA_LEN（`$FF55`）に**書くと転送が始まる**
  - 書くとき：bit 7 = 0 で GDMA、1 で HDMA。bit 0〜6 = 長さ（16 バイトの数 − 1。`$00` で 16 バイト、`$7F` で 2048 バイト）
  - 読むとき：HDMA が進んでいるあいだは bit 7 = 0 と残りの長さ（16 バイトの数 − 1）。終わると `$FF`
- **GDMA**：すべてを一度に写す。そのあいだ CPU は止まる。CPU と同じく VRAM の制限を受けるので、LCD が切れているときか VBlank のあいだに使う
- **HDMA**：ライン 0〜143 の HBlank の始まりごとに 16 バイト写し、そのあいだ CPU は止まる。VBlank では写さない。全部写すと自然に終わる
  - HBlank のあいだに始めると、すぐ最初の 16 バイトを写す
  - LCD が切れているときに始めると、すぐ 16 バイト写し、LCD を入れ直すまで次を写さない
  - CPU が HALT で止まっているあいだは写さず、CPU が動き出してから続ける。速さを切り替えたあと CPU が止まっているあいだも同じ（出典に記述が無く、SameBoy に合わせた。SameBoy の `sm83_cpu.c` の `stop()` がこのあいだを HALT として扱い、`memory.c` の `GB_hdma_run` が HALT 中は写さない）
  - HDMA が進んでいるあいだに VDMA_LEN へ bit 7 = 0 の値を書くと、止まる。そのあと読むと bit 7 = 1。下位 7 ビットは、Pan Docs は残りの長さと書くが、実機で確かめたテストの SameSuite `dma/hdma_lcd_off` は書いた値を期待する
- **時間**：16 バイトあたり 8 µs で、CPU の速さによらない。通常の速さで 8 M サイクル、倍速モードで 16 M サイクル

出典: [VRAM DMA Transfer](https://gbdev.io/pandocs/VDMA.html)、[SameSuite の dma/hdma_lcd_off.asm](https://github.com/LIJI32/SameSuite/blob/master/dma/hdma_lcd_off.asm)、[SameBoy の Core/memory.c](https://github.com/LIJI32/SameBoy/blob/master/Core/memory.c)（`GB_hdma_run`）

## 倍速モード（SPD `$FF4D`）

CGB モードでは、CPU を倍の速さ（約 2.1 MHz）で動かせる。電源投入時は通常の速さ。

- SPD：bit 7 = 今の速さ（0 = 通常、1 = 倍速。読むだけ）、bit 0 = 切り替えの準備（読み書き）。使われていないビットは 1 で読める
- 切り替え方：SPD の bit 0 に 1 を書いてから `STOP` を実行する。速さが入れ替わり、bit 0 は自動で 0 に戻る。ソフトはふつう、IE を `$00`、JOYP を `$30`（ボタンを選ばない）にしてから行う
- `STOP` での切り替えでは DIV が 0 になる。切り替えのあと、割り込みが待っていなければ、CPU は **2050 M サイクル（8200 T サイクル）止まる**。そのあいだ DIV は進まない。出典の `STOP` の図では、止まっているのは HALT で、割り込みが待つようになるとそこで動き出す。割り込みが待っていれば止まらず、`STOP` は 1 バイトの命令になる
  - 止まる長さは出典の節で違う。GBC のレジスタの節は 2050 M サイクル、`STOP` の図は「およそ `$20000` T サイクル」（SameBoy も図と同じ桁）
- 止まっているあいだ、PPU が VRAM・OAM を使えるかは、止まり始めたときのモードのまま固まる。モード 0・1 で始まると VRAM も OAM も使えず黒を出す。モード 2 だと背景は出るがスプライトは出ない。モード 3 だと影響が無い（このあいだ割り込みが起きるかは出典でも調べ中）
- GBC で（速さを切り替えずに）`STOP` で止まったときは、画面は止まらない。LCD が入っていると黒い画面になる。モード 3 で止まったときだけ、そのまま描き続ける（白黒の GB は画面も止まる）
- 選んでいるボタンが押されていると、速さは切り替わらない（`STOP` は白黒の GB と同じく HALT か何もしない命令になる。[cpu.md](./cpu.md#stop)）。上の手順（ボタンを選ばない・IE を 0）なら速さが切り替わる

| 倍速モードで倍になるもの | 速さが変わらないもの |
|---|---|
| CPU | 画面（PPU） |
| タイマーと DIV（DIV は 32768 Hz で増える） | VRAM への DMA（HDMA・GDMA） |
| シリアル転送（内部クロック） | 音のタイミングと周波数 |
| OAM DMA（どちらも 160 M サイクル。通常は 640 ドット、倍速は 320 ドット） | |

- 画面のドットは速さによらない。CPU の 1 M サイクルは、通常で 4 ドット、倍速で 2 ドット
- DIV-APU は、通常は DIV の bit 4、倍速では bit 5 が 1 から 0 になるたびに進む。どちらでも 512 Hz（[timer.md](./timer.md#div-と音div-apu)）

出典: [GBC Enhancements](https://gbdev.io/pandocs/CGB_Registers.html#ff4d--spd-cgb-mode-only-prepare-speed-switch)、[Reducing Power Consumption](https://gbdev.io/pandocs/Reducing_Power_Consumption.html#using-the-stop-instruction)（`STOP` の動きの図）、[Timer and Divider Registers](https://gbdev.io/pandocs/Timer_and_Divider_Registers.html#ff04--div-divider-register)、[Rendering](https://gbdev.io/pandocs/Rendering.html)、[OAM DMA Transfer](https://gbdev.io/pandocs/OAM_DMA_Transfer.html)、[Audio Details](https://gbdev.io/pandocs/Audio_details.html#div-apu)

## シリアル転送の速さ

CGB モードでは SC（`$FF02`）の bit 1 で内部クロックを速くできる。互換モードではこのビットはいつも 1 で読める。

| SC の bit 1 | 通常の速さ | 倍速モード |
|---|---|---|
| 0 | 8192 Hz | 16384 Hz |
| 1 | 262144 Hz | 524288 Hz |

速いクロックを作るシステムカウンタのビットと、遅いクロックと内部クロックの高低を分けるかは出典に無い。この実装では周波数が合うビット（M サイクルで数えて bit 0）を使い、内部クロックの高低は遅いクロックと共に使う（推測）。通信ケーブルでつないでいるあいだは、2 台の時刻をそろえるために速いクロックの転送を実機より遅くしている（[既知の課題](../../development/roadmap.md#通信ケーブル)）。

出典: [Serial Data Transfer](https://gbdev.io/pandocs/Serial_Data_Transfer_(Link_Cable).html)

## 赤外線（RP `$FF56`）

赤外線の送受信のポート。相手がいなければ、受け取るビットは「受け取っていない」のまま。

- bit 0：LED を点ける（読み書き）
- bit 1：受け取っている信号（読むだけ。0 = 受け取っている、1 = 受け取っていない）。bit 6〜7 が 3 でないときは 1 で読める
- bit 6〜7：受け取りを有効にする（読み書き。3 = 有効）

出典: [GBC Enhancements](https://gbdev.io/pandocs/CGB_Registers.html#ff56--rp-cgb-mode-only-infrared-communications-port)

## 用途の分からないレジスタ（`$FF72`〜`$FF75`）

| アドレス | 読み書き | 初期値 |
|---|---|---|
| `$FF72`・`$FF73` | 全ビット（互換モードでも） | `$00` |
| `$FF74` | 全ビット。互換モードでは `$FF` で読め書けない | `$00` |
| `$FF75` | bit 4〜6 だけ（互換モードでも） | 0 |

出典: [GBC Enhancements](https://gbdev.io/pandocs/CGB_Registers.html#undocumented-registers)

## 音の出力を読むレジスタ（PCM12 `$FF76`・PCM34 `$FF77`）

読むだけ。各チャンネルの今のデジタル出力（0〜15）が読める。

- PCM12：下位 4 ビット = CH1、上位 4 ビット = CH2
- PCM34：下位 4 ビット = CH3、上位 4 ビット = CH4

音の動きのほかの違い（長さのタイマーの細かい動きなど、GBC の版による違い）は Pan Docs の Audio Details の Obscure Behavior にある。

出典: [Audio Details](https://gbdev.io/pandocs/Audio_details.html#pcm-registers)

## 電源投入（起動 ROM のあと、CGB モード）

CPU のレジスタ：

| A | F | B | C | D | E | H | L | SP | PC |
|---|---|---|---|---|---|---|---|---|---|
| `$11` | Z=1, N=0, H=0, C=0 | `$00` | `$00` | `$FF` | `$56` | `$00` | `$0D` | `$FFFE` | `$0100` |

I/O レジスタで DMG（[memory-map.md](./memory-map.md#電源投入時の-io-レジスタ)）と違う値：

| アドレス | 名前 | 値 |
|---|---|---|
| `$FF00` | JOYP | `$C7` か `$CF` |
| `$FF02` | SC | `$7F` |
| `$FF04` | DIV | 決まっていない（起動 ROM の長さがヘッダで変わるため） |
| `$FF41` | STAT | 決まっていない（同上） |
| `$FF44` | LY | 決まっていない（同上） |
| `$FF46` | DMA | `$00` |
| `$FF4D` | SPD | `$7E` |
| `$FF4F` | VBK | `$FE` |
| `$FF51`〜`$FF55` | VDMA | `$FF` |
| `$FF56` | RP | `$3E` |
| `$FF70` | WBK | `$F8` |

- 起動 ROM は、背景のパレットをすべて白にしてから終わる
- WRAM・HRAM の中身は決まっていない
- 起動 ROM が最後に `$FF50` に書いて外れる仕組みは DMG と同じ（書く値は `$11`）

出典: [Power Up Sequence](https://gbdev.io/pandocs/Power_Up_Sequence.html#console-state-after-boot-rom-hand-off)
