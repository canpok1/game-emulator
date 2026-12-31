# Thumb 命令

16 ビットの命令。ふつうに使えるのは R0〜R7。形ごとに番号（THUMB.1〜19）が付いている。R15 を読んだときの値・ずれたアドレス・サイクル数は [cpu.md](./cpu.md) にある。

## 見分け方

上から順に当てはめる（`x` はどちらでもよい）。

| bit 15〜8 | 形 | 命令 |
|---|---|---|
| `00011xxx` | 2 | `ADD`・`SUB`（3 つのレジスタか、3 ビットの即値） |
| `000xxxxx` | 1 | 即値の量のシフト |
| `001xxxxx` | 3 | 8 ビットの即値の `MOV`・`CMP`・`ADD`・`SUB` |
| `010000xx` | 4 | 演算 |
| `010001xx` | 5 | R8〜R15 も使う `ADD`・`CMP`・`MOV`、`BX` |
| `01001xxx` | 6 | `LDR Rd,[PC,#nn]` |
| `0101xx0x` | 7 | `STR`・`STRB`・`LDR`・`LDRB`（レジスタでずらす） |
| `0101xx1x` | 8 | `STRH`・`LDSB`・`LDRH`・`LDSH`（レジスタでずらす） |
| `011xxxxx` | 9 | `STR`・`LDR`・`STRB`・`LDRB`（即値でずらす） |
| `1000xxxx` | 10 | `STRH`・`LDRH`（即値でずらす） |
| `1001xxxx` | 11 | `STR`・`LDR`（SP から） |
| `1010xxxx` | 12 | `ADD Rd,PC,#nn`・`ADD Rd,SP,#nn` |
| `10110000` | 13 | `ADD SP,#±nn` |
| `1011x10x` | 14 | `PUSH`・`POP` |
| `1100xxxx` | 15 | `STMIA`・`LDMIA` |
| `11011111` | 17 | `SWI` |
| `1101xxxx` | 16 | 条件付きの分岐（条件 E は未定義） |
| `11100xxx` | 18 | `B` |
| `1111xxxx` | 19 | `BL`（2 命令で 1 組） |

出典: [THUMB Instruction Summary](https://problemkaputt.de/gbatek.htm#thumbinstructionsummary)

## 演算（THUMB.1〜5）

| 形 | ビットの割り当て | 動き |
|---|---|---|
| 1 | 12〜11：0 = LSL、1 = LSR、2 = ASR。10〜6：量。5〜3：Rs。2〜0：Rd | Rd = Rs をシフト。N・Z・C を変える。量 0 の意味は ARM と同じ（[cpu-arm.md](./cpu-arm.md#2-つ目の値op2)） |
| 2 | 10〜9：0 = ADD Rn、1 = SUB Rn、2 = ADD 即値、3 = SUB 即値。8〜6：Rn か即値。5〜3：Rs。2〜0：Rd | N・Z・C・V を変える |
| 3 | 12〜11：0 = MOV、1 = CMP、2 = ADD、3 = SUB。10〜8：Rd。7〜0：即値 | N・Z・C・V を変える（MOV は N・Z だけ） |
| 5 | 9〜8：0 = ADD、1 = CMP、2 = MOV、3 = BX。Rd は bit 7 を最上位、bit 2〜0 を下位にした 4 ビット（0〜15）。Rs は bit 6 を最上位、bit 5〜3 を下位にした 4 ビット（0〜15） | フラグを変えるのは CMP だけ。Rd が R15 なら飛ぶ（Thumb のまま） |

形 4 は bit 9〜6 で演算を選ぶ（bit 5〜3：Rs、bit 2〜0：Rd）。

| 値 | 命令 | 値 | 命令 | 値 | 命令 | 値 | 命令 |
|---|---|---|---|---|---|---|---|
| 0 | AND | 4 | ASR | 8 | TST | C | ORR |
| 1 | EOR | 5 | ADC | 9 | NEG（0 − Rs） | D | MUL |
| 2 | LSL | 6 | SBC | A | CMP | E | BIC |
| 3 | LSR | 7 | ROR | B | CMN | F | MVN（~Rs） |

- LSL・LSR・ASR・ROR の量は Rs の下位 8 ビット。0 なら C はそのまま。32 以上の扱いは ARM と同じ
- ADC・SBC・NEG・CMP・CMN は N・Z・C・V、シフトは N・Z・C、ほかは N・Z を変える。MUL は C が壊れる
- 形 5 の `BX`：Rs の bit 0 が 0 なら ARM に移る。`BX PC` は、(命令 + 4) の bit 1 を 0 にしたアドレスから ARM で続ける

出典: [THUMB Opcodes: Register Operations](https://problemkaputt.de/gbatek.htm#thumbopcodesregisteroperationsalubx)

## 読み書き（THUMB.6〜11）

| 形 | ビットの割り当て | アドレス |
|---|---|---|
| 6 | 10〜8：Rd。7〜0：nn | ((命令 + 4) & ~2) + nn × 4（32 ビットの読み出し） |
| 7 | 11〜10：0 = STR、1 = STRB、2 = LDR、3 = LDRB | Rb（5〜3）+ Ro（8〜6）。Rd は 2〜0 |
| 8 | 11〜10：0 = STRH、1 = LDSB、2 = LDRH、3 = LDSH | 形 7 と同じ |
| 9 | 12〜11：0 = STR、1 = LDR、2 = STRB、3 = LDRB。10〜6：nn | Rb + nn（32 ビットは nn × 4） |
| 10 | 11：0 = STRH、1 = LDRH。10〜6：nn | Rb + nn × 2 |
| 11 | 11：0 = STR、1 = LDR。10〜8：Rd。7〜0：nn | SP + nn × 4 |

出典: [THUMB Opcodes: Memory Load/Store](https://problemkaputt.de/gbatek.htm#thumbopcodesmemoryloadstoreldrstr)

## アドレスの計算（THUMB.12・13）

- 形 12：bit 11 が 0 なら Rd = ((命令 + 4) & ~2) + nn × 4、1 なら Rd = SP + nn × 4。フラグは変えない
- 形 13：bit 7 が 0 なら SP += nn × 4、1 なら SP −= nn × 4（nn は bit 6〜0）。フラグは変えない

出典: [THUMB Opcodes: Memory Addressing](https://problemkaputt.de/gbatek.htm#thumbopcodesmemoryaddressingaddpcsp)

## まとめて読み書き（THUMB.14・15）

- `PUSH`（bit 11 = 0）は ARM の `STMDB SP!`、`POP`（1）は `LDMIA SP!` と同じ。bit 8 が 1 なら `PUSH` に LR、`POP` に PC を加える。`POP {PC}` は Thumb のまま（bit 0 は無視）
- `STMIA Rb!`・`LDMIA Rb!`：Rb は bit 10〜8。一覧に Rb があるときの動きは、`STMIA` は ARM と同じ、`LDMIA` は書き戻さない（読んだ値が残る）
- 一覧が空のとき：R15 を読み書きし、Rb は `$40` 増える

出典: [THUMB Opcodes: Memory Multiple Load/Store](https://problemkaputt.de/gbatek.htm#thumbopcodesmemorymultipleloadstorepushpopandldmstm)

## 分岐（THUMB.16〜19）

- 形 16：条件は bit 11〜8（[cpu.md](./cpu.md#条件)）。飛び先は 命令 + 4 + 符号付き 8 ビット × 2
- 形 17：`SWI`。R14_svc は次の命令（命令 + 2）
- 形 18：飛び先は 命令 + 4 + 符号付き 11 ビット × 2
- 形 19：2 つの命令で 1 組
  1. `11110`：LR = 命令 + 4 + (符号付き 11 ビット << 12)
  2. `11111`：PC = LR + (11 ビット << 1)、LR = (次の命令のアドレス) | 1
  - 2 つ目だけを単独で使うゲームもある

出典: [THUMB Opcodes: Jumps and Calls](https://problemkaputt.de/gbatek.htm#thumbopcodesjumpsandcalls)
