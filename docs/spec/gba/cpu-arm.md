# ARM 命令

32 ビットの命令。bit 31〜28 は条件（[cpu.md](./cpu.md#条件)）。レジスタの切り替え・例外・ずれたアドレス・サイクル数は [cpu.md](./cpu.md) にある。

## 見分け方

上から順に当てはめる（`x` はどちらでもよい）。

| bit 27〜20 | bit 7〜4 | 命令 |
|---|---|---|
| `00010010`（bit 19〜8 は `$FFF`） | `0001` | `BX` |
| `000000xx` | `1001` | `MUL`・`MLA` |
| `00001xxx` | `1001` | `UMULL`・`UMLAL`・`SMULL`・`SMLAL` |
| `00010x00` | `1001` | `SWP`・`SWPB` |
| `000xxxxx` | `1xx1`（bit 6〜5 が 00 以外） | `LDRH`・`STRH`・`LDRSB`・`LDRSH` |
| `00010x00` | `0000` | `MRS` |
| `00x10x10` | `0000`（即値の形では見ない） | `MSR` |
| `00xxxxxx` | - | 演算 |
| `011xxxxx` | `xxx1` | 未定義命令 |
| `01xxxxxx` | - | `LDR`・`STR` |
| `100xxxxx` | - | `LDM`・`STM` |
| `101xxxxx` | - | `B`・`BL` |
| `110xxxxx`・`1110xxxx` | - | コプロセッサの命令。GBA にコプロセッサは無い |
| `1111xxxx` | - | `SWI` |

出典: [ARM Instruction Summary](https://problemkaputt.de/gbatek.htm#arminstructionsummary)

## 演算

bit 25：2 つ目の値が 0 = レジスタ、1 = 即値。bit 24〜21：演算。bit 20（S）：フラグを変える。bit 19〜16：Rn。bit 15〜12：Rd。

| 値 | 命令 | 結果 | 値 | 命令 | 結果 |
|---|---|---|---|---|---|
| 0 | AND | Rn & Op2 | 8 | TST | Rn & Op2（フラグだけ） |
| 1 | EOR | Rn ^ Op2 | 9 | TEQ | Rn ^ Op2（フラグだけ） |
| 2 | SUB | Rn − Op2 | A | CMP | Rn − Op2（フラグだけ） |
| 3 | RSB | Op2 − Rn | B | CMN | Rn + Op2（フラグだけ） |
| 4 | ADD | Rn + Op2 | C | ORR | Rn \| Op2 |
| 5 | ADC | Rn + Op2 + C | D | MOV | Op2 |
| 6 | SBC | Rn − Op2 + C − 1 | E | BIC | Rn & ~Op2 |
| 7 | RSC | Op2 − Rn + C − 1 | F | MVN | ~Op2 |

- 8〜B で S = 0 の形は `MRS`・`MSR`・`BX` などに使われている
- 足し算・引き算は N・Z・C・V を変える。論理演算（AND・EOR・TST・TEQ・ORR・MOV・BIC・MVN）は N・Z を変え、C はシフトで外へ出たビット、V はそのまま
- **S = 1 で Rd が R15** のとき、フラグを結果で変えずに、CPSR に今のモードの SPSR を写す（例外から戻るのに使う）。User・System モードでは SPSR が無いので、ふつうにフラグを結果で変える（GBATEK に無く、SingleStepTests/ARM7TDMI の期待値に合わせる）

### 2 つ目の値（Op2）

- 即値：bit 7〜0 の値を、bit 11〜8 の 2 倍だけ右に回す。回す量が 0 でなければ C は結果の bit 31、0 なら C はそのまま
- レジスタ：Rm（bit 3〜0）を、bit 6〜5 の種類（0 = LSL、1 = LSR、2 = ASR、3 = ROR）でシフトする。量は bit 4 が 0 なら bit 11〜7 の即値、1 なら Rs（bit 11〜8）の下位 8 ビット

即値の量が 0 のときは特別な意味になる。

| 書き方 | 意味 | C |
|---|---|---|
| LSL #0 | シフトしない | そのまま |
| LSR #0 | LSR #32（結果は 0） | Rm の bit 31 |
| ASR #0 | ASR #32（全ビットが Rm の bit 31） | Rm の bit 31 |
| ROR #0 | RRX（C を上から入れて 1 ビット右に回す） | Rm の bit 0 |

量がレジスタで 0 のときは、どの種類でもシフトせず C もそのまま。32 以上のとき：

| 種類 | 32 | 33 以上 |
|---|---|---|
| LSL | 結果 0、C = bit 0 | 結果 0、C = 0 |
| LSR | 結果 0、C = bit 31 | 結果 0、C = 0 |
| ASR | 全ビットが bit 31、C = bit 31 | 32 と同じ |
| ROR | 結果は元のまま、C = bit 31 | 量を 32 で割った余りで回す（余り 0 は 32 と同じ） |

32 以上のときの値は GBATEK に書かれていない。テストデータの [SingleStepTests/ARM7TDMI](https://github.com/SingleStepTests/ARM7TDMI) の期待値に合わせる。

量をレジスタで指定する形では、Rn・Rm に R15 を使うと「実行中の命令 + 12」になる。

出典: [ARM Opcodes: Data Processing](https://problemkaputt.de/gbatek.htm#armopcodesdataprocessingalu)

## MRS・MSR

- `MRS`：Rd に CPSR（bit 22 = 0）か、今のモードの SPSR（bit 22 = 1）を入れる
- `MSR`：CPSR か SPSR に、Rm か即値（演算と同じ回し方）を書く。bit 19〜16 で書くバイトを選ぶ（bit 19：31〜24、bit 18：23〜16、bit 17：15〜8、bit 16：7〜0）
- User モードで CPSR に書けるのはフラグ（bit 31〜24）だけ。User・System モードに SPSR は無い
- `MSR` で T を変えてはいけない（変えたときの動きは GBATEK に無い）
- モードの bit 4 は、0 を書いても 1 のまま（GBATEK に無く、SingleStepTests/ARM7TDMI の期待値に合わせる）

出典: [ARM Opcodes: PSR Transfer](https://problemkaputt.de/gbatek.htm#armopcodespsrtransfermrsmsr)

## 掛け算

Rd（RdHi）は bit 19〜16、Rn（RdLo）は bit 15〜12、Rs は bit 11〜8、Rm は bit 3〜0。

| bit 24〜21 | 命令 | 結果 |
|---|---|---|
| 0 | `MUL` | Rd = Rm × Rs（下位 32 ビット） |
| 1 | `MLA` | Rd = Rm × Rs + Rn |
| 4 | `UMULL` | RdHi:RdLo = Rm × Rs（符号なし） |
| 5 | `UMLAL` | RdHi:RdLo += Rm × Rs（符号なし） |
| 6 | `SMULL` | RdHi:RdLo = Rm × Rs（符号付き） |
| 7 | `SMLAL` | RdHi:RdLo += Rm × Rs（符号付き） |

S = 1 なら N・Z を結果（64 ビットの形では 64 ビット全体）で変える。C は壊れる（決まった値にならない）。V は、`MUL`・`MLA` では変わらない。64 ビットの形では、壊れるかもしれないと書かれている。

出典: [ARM Opcodes: Multiply](https://problemkaputt.de/gbatek.htm#armopcodesmultiplyandmultiplyaccumulatemulmla)

## 分岐

- `B`・`BL`：PC = 命令 + 8 + 符号付き 24 ビット × 4。`BL`（bit 24 = 1）は R14 に次の命令のアドレスを入れる
- `BX Rn`：PC = Rn、T = Rn の bit 0

出典: [ARM Opcodes: Branch and Branch with Link](https://problemkaputt.de/gbatek.htm#armopcodesbranchandbranchwithlinkbblbxblxswibkpt)

## LDR・STR

| bit | 内容 |
|---|---|
| 25 | ずらす量が 0 = 12 ビットの即値、1 = Rm を即値の量でシフトした値（量 0 の意味は演算と同じ） |
| 24（P） | 1 = 足してから読み書き（プリインデックス、以下「プリ」）、0 = 読み書きしてから足す（ポストインデックス、以下「ポスト」） |
| 23（U） | 1 = 足す、0 = 引く |
| 22（B） | 1 = 8 ビット、0 = 32 ビット |
| 21（W） | プリのとき、1 で Rn に書き戻す。ポストではいつも書き戻し、W = 1 は User モードとしての読み書き |
| 20（L） | 1 = 読む、0 = 書く |

- 8 ビットの読み出しは上位を 0 で埋める
- 読む先（Rd）と Rn が同じときは、読んだ値が残る（GBATEK に無く、SingleStepTests/ARM7TDMI の期待値に合わせる）
- `LDR PC` は T を変えない

出典: [ARM Opcodes: Memory: Single Data Transfer](https://problemkaputt.de/gbatek.htm#armopcodesmemorysingledatatransferldrstrpld)

## LDRH・STRH・LDRSB・LDRSH

P・U・W・L は `LDR` と同じ位置。bit 22：1 = 即値（bit 11〜8 と bit 3〜0 をつないだ 8 ビット）、0 = Rm。

| bit 6〜5 | L = 0 | L = 1 |
|---|---|---|
| 1 | `STRH` | `LDRH`（上位を 0 で埋める） |
| 2 | （ARMv5 から） | `LDRSB`（8 ビットを符号拡張） |
| 3 | （ARMv5 から） | `LDRSH`（16 ビットを符号拡張） |

出典: [ARM Opcodes: Memory: Halfword, Doubleword, and Signed Data Transfer](https://problemkaputt.de/gbatek.htm#armopcodesmemoryhalfworddoublewordandsigneddatatransfer)

## LDM・STM

bit 24：P、bit 23：U、bit 22：S、bit 21：W、bit 20：L、bit 19〜16：Rn、bit 15〜0：レジスタの一覧。

- 番号の小さいレジスタほど小さいアドレスに対応する。減らす向き（U = 0）でも、いちばん小さいアドレスを先に計算し、アドレスの小さい順に読み書きする
- 先頭のアドレス（n は個数）：IA（P0 U1）は Rn、IB（P1 U1）は Rn + 4、DA（P0 U0）は Rn − 4n + 4、DB（P1 U0）は Rn − 4n。書き戻す値は Rn ± 4n
- S = 1 のとき：`LDM` で一覧に R15 があれば、CPSR に SPSR を写す。それ以外は、今のモードではなく User の実体のレジスタを読み書きする
- `LDM` で R15 を読んでも T は変わらない（S = 1 で SPSR から戻るときを除く）
- 書き戻しがあって Rn が一覧にあるとき：`STM` は、Rn が一覧のいちばん小さい番号なら元の値を、それ以外なら書き戻したあとの値を書く。`LDM` は読んだ値が残る
- 一覧が空のとき：R15 だけを読み書きし、Rn は `$40` 増える（減る）

出典: [ARM Opcodes: Memory: Block Data Transfer](https://problemkaputt.de/gbatek.htm#armopcodesmemoryblockdatatransferldmstm)

## SWP

Rd に [Rn] を読み、[Rn] に Rm を書く。bit 22 が 1 なら 8 ビット。Rm と Rn が同じでも正しく動く。

出典: [ARM Opcodes: Memory: Single Data Swap](https://problemkaputt.de/gbatek.htm#armopcodesmemorysingledataswapswp)
