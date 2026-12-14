# CPU（SM83）

GB の CPU は SM83。8080 や Z80 に近い 8 ビット CPU で、命令の長さは 1〜3 バイト。マスタークロックは 4.194304 MHz（2^22 Hz）で、CPU はその 1/4 の **M サイクル**（1.048576 MHz）単位で動く。1 M サイクル = 4 ドット（PPU の 1 ドット = マスタークロック 1 回）。

出典: [Specifications](https://gbdev.io/pandocs/Specifications.html)、[CPU Instruction Set](https://gbdev.io/pandocs/CPU_Instruction_Set.html)、[Rendering](https://gbdev.io/pandocs/Rendering.html)

## レジスタ

| 16 ビット | 上位 | 下位 | 内容 |
|---|---|---|---|
| AF | A | F | アキュムレータとフラグ |
| BC | B | C | |
| DE | D | E | |
| HL | H | L | メモリを指すのによく使う |
| SP | - | - | スタックポインタ |
| PC | - | - | プログラムカウンタ |

ほとんどのレジスタは、16 ビット 1 つとしても、8 ビット 2 つとしても使える。

出典: [CPU Registers and Flags](https://gbdev.io/pandocs/CPU_Registers_and_Flags.html)

## フラグ（F）

```
7  bit  0
ZNHC 0000
```

| bit | 名前 | 内容 |
|---|---|---|
| 7 | Z | 結果が 0 のとき 1 |
| 6 | N | 直前の命令が引き算のとき 1（DAA が使う） |
| 5 | H | 下位 4 ビットからの桁上がり（引き算では bit 4 からの借り）（DAA が使う） |
| 4 | C | 8 ビットの足し算で `$FF` を、16 ビットで `$FFFF` を超えたとき。引き算・比較で 0 を下回ったとき（6502 と逆で、借りがあると 1）。ローテート・シフトで外へ出たビット |

- F の下位 4 ビットは常に 0。`POP AF` は取り出した下位バイトの bit 7〜4 だけを Z・N・H・C に入れる（[gbz80(7)](https://rgbds.gbdev.io/docs/gbz80.7) の POP AF）
- 命令ごとのフラグの変わり方は、下の表と [gbz80(7)](https://rgbds.gbdev.io/docs/gbz80.7)・[opcode の表](https://gbdev.io/gb-opcodes/optables/) を見る。まちがえやすいもの:
  - `INC r8` / `DEC r8` は C を変えない。`INC r16` / `DEC r16` はフラグを変えない
  - `ADD HL,r16`：Z は変えない。N = 0、H は bit 11 からの桁上がり、C は bit 15 からの桁上がり
  - `ADD SP,e8` と `LD HL,SP+e8`：Z = 0、N = 0。H と C は **下位バイトどうしを符号なしで足したときの** bit 3・bit 7 からの桁上がり（e8 は符号付きだが、フラグは符号なしの 8 ビットの足し算で決まる）
  - `RLCA`・`RRCA`・`RLA`・`RRA` は Z = 0。CB の `RLC r8` などは Z を結果で決める
  - `SCF`：N = 0、H = 0、C = 1。`CCF`：N = 0、H = 0、C を反転
  - `CPL`：N = 1、H = 1
  - `DAA`：調整値を 0 から作り、A に一度だけ足す / 引く。条件は **調整する前の A** で見る
    - N = 1：H があれば `$06`、C があれば `$60` を調整値に足し、A から引く。C は変えない
    - N = 0：H があるか `A & $F > 9` なら `$06`、C があるか `A > $99` なら `$60` を調整値に足し（`$60` を足したときは C = 1）、A に足す。`$60` を足さないときも C は 0 にしない
    - Z は結果、H = 0、N は変えない
  - `BIT b3,r8`：Z = 指定のビットが 0 のとき 1、N = 0、H = 1、C は変えない

出典: [CPU Registers and Flags](https://gbdev.io/pandocs/CPU_Registers_and_Flags.html)、[gbz80(7)](https://rgbds.gbdev.io/docs/gbz80.7)

## 命令の形

命令は最初のバイト（オペコード）の上位 2 ビットで 4 つのブロックに分かれる。`$CB` は次のバイトで命令を決める前置バイト。

- ブロック 0（`00xxxxxx`）：16 ビットの即値ロード、`[BC]`・`[DE]`・`[HL+]`・`[HL-]` と A の読み書き、`INC`/`DEC`、8 ビットの即値ロード、A のローテート、`DAA`・`CPL`・`SCF`・`CCF`、`JR`、`STOP`、`LD [a16],SP`
- ブロック 1（`01dddsss`）：8 ビットのレジスタ間の `LD`。`LD [HL],[HL]` にあたる `$76` は `HALT`
- ブロック 2（`10ooosss`）：A と 8 ビットの演算（`ADD`・`ADC`・`SUB`・`SBC`・`AND`・`XOR`・`OR`・`CP`）
- ブロック 3（`11xxxxxx`）：即値との演算、`RET`・`RETI`・`JP`・`CALL`・`RST`、`PUSH`/`POP`、`LDH`（`$FF00` + 即値 / C）、`LD [a16],A`・`LD A,[a16]`、`ADD SP,e8`・`LD HL,SP+e8`・`LD SP,HL`、`DI`・`EI`
- `$CB` 前置：`RLC`・`RRC`・`RL`・`RR`・`SLA`・`SRA`・`SWAP`・`SRL`・`BIT`・`RES`・`SET`
- 8 ビットのオペランドの番号は 0〜7 が B・C・D・E・H・L・`[HL]`・A。16 ビットは BC・DE・HL・SP（`PUSH`/`POP` では SP の代わりに AF）
- `$D3`・`$DB`・`$DD`・`$E3`・`$E4`・`$EB`・`$EC`・`$ED`・`$F4`・`$FC`・`$FD` は無効な命令で、実行すると電源を切るまで CPU が止まる
- 16 ビットの値はリトルエンディアン（下位バイトが先）

出典: [CPU Instruction Set](https://gbdev.io/pandocs/CPU_Instruction_Set.html)

## サイクル数（M サイクル）

メモリの読み書き 1 回が 1 M サイクル。命令の取り出しも含む。

| 命令 | M サイクル |
|---|---|
| `NOP`、`LD r8,r8`、A とレジスタの演算、`INC`/`DEC r8`、A のローテート、`DAA`・`CPL`・`SCF`・`CCF`、`JP HL`、`DI`・`EI` | 1 |
| `LD r8,n8`、`LD r8,[HL]`・`LD [HL],r8`、`[BC]`/`[DE]`/`[HL±]` と A の読み書き、A と `[HL]`・即値の演算、`INC`/`DEC r16`、`ADD HL,r16`、`LD SP,HL`、`LDH` の `[C]` | 2 |
| `LD r16,n16`、`LD [HL],n8`、`INC`/`DEC [HL]`、`LDH` の即値、`POP`、`JR e8`、`LD HL,SP+e8` | 3 |
| `LD [a16],A`・`LD A,[a16]`、`JP a16`、`PUSH`、`RET`・`RETI`、`RST`、`ADD SP,e8` | 4 |
| `LD [a16],SP` | 5 |
| `CALL a16` | 6 |
| `$CB` 前置のレジスタ相手 | 2 |
| `$CB` 前置の `BIT b,[HL]` | 3 |
| `$CB` 前置の `[HL]` 相手（`BIT` 以外） | 4 |

条件付きの命令は、条件が成り立つときと成り立たないときで違う。

| 命令 | 成り立つ | 成り立たない |
|---|---|---|
| `JR cc,e8` | 3 | 2 |
| `JP cc,a16` | 4 | 3 |
| `CALL cc,a16` | 6 | 3 |
| `RET cc` | 5 | 2 |

出典: [opcode の表](https://gbdev.io/gb-opcodes/optables/)（データは [gb-opcodes の Opcodes.json](https://github.com/gbdev/gb-opcodes)）、[gbz80(7)](https://rgbds.gbdev.io/docs/gbz80.7)

## 割り込み

### IME・IE・IF

- **IME**（割り込みのマスター許可）は CPU の中のフラグで、読めない。`EI` で 1、`DI` で 0、`RETI` で 1、割り込みを受け付けると 0 になる。ゲームの開始時（`$0100`）は 0
- `EI` の効果は 1 命令遅れる。`RETI` は遅れず、実行し終えた時点で IME = 1 になる（[gbz80(7)](https://rgbds.gbdev.io/docs/gbz80.7) の RETI）。`EI` の直後の命令が終わるまで割り込みは受け付けない（`EI` の直後に `DI` を置くと、あいだで割り込みは起きない）
- `$FFFF`（IE）と `$FF0F`（IF）は、bit 0〜4 が VBlank・STAT（LCD）・タイマー・シリアル・ジョイパッド
- 割り込みの要求の線が 0 から 1 に変わると、IF の対応するビットが 1 になる。IF はプログラムから書いて要求を立てたり消したりもできる
- IME = 1 で、IE と IF の同じビットが両方 1 のとき割り込みを受け付ける。同時に複数あれば bit 0（VBlank）がいちばん優先
- IF の bit 5〜7 は読むと 1（使われていないビットは 1 で読める。[memory-map.md](./memory-map.md#io-レジスタ)）

出典: [Interrupts](https://gbdev.io/pandocs/Interrupts.html)

### 受け付けの流れ（5 M サイクル）

1. IME を 0 にする（IF の対応するビットも 0 にする。どのビットかが決まる時点は下の細かい点）
2. 2 M サイクル何もしない
3. PC をスタックに積む（2 M サイクル）
4. PC を割り込みのアドレスにする（1 M サイクル）

Pan Docs に無い細かい点は、mooneye-test-suite（白黒の GB の実機で確かめてある）の結果に合わせる。

- 割り込みを受け付けるかは、次の命令を取り出す M サイクルで決まる。その M サイクルの途中で立った要求も間に合う。受け付けるときは取り出したバイトを捨て、その M サイクルを上の 2 の 1 M サイクル目に数える（`acceptance/timer/rapid_toggle`。命令を取り出す前に決めると、TAC への書き込みで起きたタイマーの割り込みが 1 命令遅れる）
- どの割り込みに飛ぶか（どの IF のビットを 0 にするか）は、PC の上位バイトを積んだあとで決める。上位バイトを積む先が IE（`$FFFF`）で、書いた値で受け付ける割り込みが無くなったときは、IF は変わらず、PC は `$0000` になる（`acceptance/interrupts/ie_push`）

出典: [mooneye-test-suite](https://github.com/Gekkio/mooneye-test-suite)

| 割り込み | アドレス | 要求が立つとき |
|---|---|---|
| VBlank | `$0040` | LY が 144 になって VBlank（モード 1）に入ったとき（[ppu.md](./ppu.md)） |
| STAT | `$0048` | STAT の割り込みの線が 0 から 1 になったとき（[ppu.md](./ppu.md#stat-割り込み)） |
| タイマー | `$0050` | TIMA があふれたとき（[timer.md](./timer.md)） |
| シリアル | `$0058` | シリアル転送が終わったとき（[memory-map.md](./memory-map.md#シリアル転送)） |
| ジョイパッド | `$0060` | JOYP の bit 0〜3 のどれかが 1 から 0 になったとき（[joypad.md](./joypad.md)） |

出典: [Interrupts](https://gbdev.io/pandocs/Interrupts.html)、[Interrupt Sources](https://gbdev.io/pandocs/Interrupt_Sources.html)

## HALT

`HALT` は CPU を止め、`IE & IF` が 0 でなくなる（割り込みの要求が来る）と起きる。

- IME = 1：起きたら、`HALT` の次の命令の前に割り込みを受け付ける
- IME = 0 で、`HALT` を実行したときに要求が無い：要求が来たら起きて、割り込みは受け付けずに次の命令へ進む
- IME = 0 で、`HALT` を実行したときに要求がある（**HALT のバグ**）：`HALT` はすぐ終わるが、PC が進まない。次のバイトが 2 回読まれる（1 バイトの命令なら 2 回実行される）
  - `EI` の直後の `HALT` でこれが起きると、割り込みを受け付けたあと `HALT` に戻ってくるので、もう一度 `HALT` を実行して次の割り込みを待つ
  - `HALT` の次が `RST` だと、`RST` が積む戻り先が `RST` 自身を指す
  - `EI` の直後で、かつ次が `RST` のときは、`EI` の直後のほうの動きになる

出典: [HALT](https://gbdev.io/pandocs/halt.html)、[gbz80(7)](https://rgbds.gbdev.io/docs/gbz80.7) の HALT

## STOP

`STOP`（`$10`）は CPU と画面を止めて電力を下げる命令（GBC では画面は止まらず、LCD が入っていれば黒くなる。[cgb.md](./cgb.md#倍速モードspd-ff4d)）。ふつうは 2 バイト（2 バイト目は無視）として扱われるが、状態によって動きが変わる。JOYP の bit 0〜3 のどれかが 0 になると抜ける。DIV は STOP のあいだ 0 のまま止まる（[timer.md](./timer.md)）。白黒の GB 用の市販ソフトは使わない（GBC の速度切り替えでだけ使われる。[cgb.md](./cgb.md#倍速モードspd-ff4d)）。

`STOP` を実行したときの動きは、JOYP で選んでいるボタンが押されているかと、割り込みが待っているか（IE & IF ≠ 0）で決まる。

| ボタン | 割り込み | 命令の長さ | 動き | DIV |
|---|---|---|---|---|
| 押されている | 待っていない | 2 バイト | HALT になる | そのまま |
| 押されている | 待っている | 1 バイト | 何もしない | そのまま |
| 押されていない | 待っていない | 2 バイト | STOP で止まる | 0 にする |
| 押されていない | 待っている | 1 バイト（止まり、抜けてから 2 バイト目を実行する） | STOP で止まる | 0 にする |

GBC で速さの切り替えを準備していたときは、ボタンが押されていなければ STOP で止まる代わりに速さを切り替える（[cgb.md](./cgb.md#倍速モードspd-ff4d)）。出典の図には、IME が 1 で割り込みが待っているときに、CPU が決まらない動きをする場合もある。

出典: [Reducing Power Consumption](https://gbdev.io/pandocs/Reducing_Power_Consumption.html#using-the-stop-instruction)（`STOP` の動きの図）、[Timer and Divider Registers](https://gbdev.io/pandocs/Timer_and_Divider_Registers.html)

## 電源投入（起動 ROM のあと）

実機は本体の起動 ROM がロゴを出し、ヘッダのロゴとチェックサムを確かめてから、`$FF50` に書いて起動 ROM を外し `$0100` から始める。起動 ROM が終わった直後（DMG）のレジスタは次のとおり。

| A | F | B | C | D | E | H | L | SP | PC |
|---|---|---|---|---|---|---|---|---|---|
| `$01` | Z=1, N=0。H と C はヘッダのチェックサム（`$014D`）が `$00` なら 0、それ以外なら 1 | `$00` | `$13` | `$00` | `$D8` | `$01` | `$4D` | `$FFFE` | `$0100` |

I/O レジスタの値は [memory-map.md](./memory-map.md#電源投入時の-io-レジスタ) にある。

出典: [Power Up Sequence](https://gbdev.io/pandocs/Power_Up_Sequence.html)
