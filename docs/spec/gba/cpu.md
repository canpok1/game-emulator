# CPU（ARM7TDMI）

32 ビットの CPU。クロックは 16.78 MHz（2^24 Hz）。32 ビットの命令の **ARM** 状態（[cpu-arm.md](./cpu-arm.md)）と、16 ビットの命令の **Thumb** 状態（[cpu-thumb.md](./cpu-thumb.md)）がある。バイトの並びはリトルエンディアン。

出典: [ARM CPU Overview](https://problemkaputt.de/gbatek.htm#armcpuoverview)、[GBA Memory Map](https://problemkaputt.de/gbatek.htm#gbamemorymap)

## 動作モードとレジスタ

見えるレジスタは R0〜R15 と CPSR。R13 は SP、R14 は LR、R15 は PC として使う。モードが変わると、次のレジスタが別の実体（バンク）に入れ替わる。

| モード | CPSR bit 4〜0 | 別の実体になるレジスタ | SPSR |
|---|---|---|---|
| User | `$10` | なし（ふつうの実体） | なし |
| FIQ | `$11` | R8〜R14 | SPSR_fiq |
| IRQ | `$12` | R13・R14 | SPSR_irq |
| Supervisor（SWI） | `$13` | R13・R14 | SPSR_svc |
| Abort | `$17` | R13・R14 | SPSR_abt |
| Undefined | `$1B` | R13・R14 | SPSR_und |
| System | `$1F` | なし（User と同じ実体） | なし |

- GBA では FIQ は起きない（信号がつながっていない）。CPSR に書いて FIQ モードへ移ることはできる
- 表に無いモードの値を書くのは禁止されている

出典: [ARM CPU Register Set](https://problemkaputt.de/gbatek.htm#armcpuregisterset)、[ARM CPU Flags & Condition Field](https://problemkaputt.de/gbatek.htm#armcpuflagsconditionfieldcond)、[GBA Interrupt Control](https://problemkaputt.de/gbatek.htm#gbainterruptcontrol)

## CPSR

| bit | 名前 | 内容 |
|---|---|---|
| 31 | N | 結果の bit 31 |
| 30 | Z | 結果が 0 |
| 29 | C | 足し算の桁上がり。引き算では **借りが無いとき 1**。シフトで外へ出たビット |
| 28 | V | 符号付きのあふれ |
| 7 | I | 1 で IRQ を受け付けない |
| 6 | F | 1 で FIQ を受け付けない |
| 5 | T | 0 = ARM、1 = Thumb |
| 4〜0 | M | モード（上の表） |

- 例外に入ると、そのときの CPSR が移った先のモードの SPSR に入る
- User モードの MSR で変えられるのは、フラグ（bit 31〜24）だけ

出典: [ARM CPU Flags & Condition Field](https://problemkaputt.de/gbatek.htm#armcpuflagsconditionfieldcond)、[ARM Opcodes: PSR Transfer](https://problemkaputt.de/gbatek.htm#armopcodespsrtransfermrsmsr)

## 条件

ARM 命令は bit 31〜28 の条件が成り立つときだけ実行する。Thumb で条件が付くのは分岐だけ。成り立たないときは 1S で次へ進む。

| 値 | 名前 | 成り立つとき | 値 | 名前 | 成り立つとき |
|---|---|---|---|---|---|
| 0 | EQ | Z = 1 | 8 | HI | C = 1 かつ Z = 0 |
| 1 | NE | Z = 0 | 9 | LS | C = 0 または Z = 1 |
| 2 | CS | C = 1 | A | GE | N = V |
| 3 | CC | C = 0 | B | LT | N ≠ V |
| 4 | MI | N = 1 | C | GT | Z = 0 かつ N = V |
| 5 | PL | N = 0 | D | LE | Z = 1 または N ≠ V |
| 6 | VS | V = 1 | E | AL | いつも |
| 7 | VC | V = 0 | F | NV | 成り立たない（ARMv3 以降は予約） |

出典: [ARM CPU Flags & Condition Field](https://problemkaputt.de/gbatek.htm#armcpuflagsconditionfieldcond)

## 先読みと R15

CPU は命令を 2 つ先まで読んでいる（パイプライン）。そのため R15 を読むと、実行中の命令のアドレスより先の値になる。

- ARM：実行中の命令 + 8。シフト量をレジスタで指定する演算と、`STR`・`STM` などで R15 を書き出すときは + 12
- Thumb：実行中の命令 + 4。`LDR Rd,[PC,#nn]` と `ADD Rd,PC,#nn` では、さらに bit 1 を 0 にした値
- R15 に書くと、先読みを捨てて新しいアドレスから読み直す。ARM では下位 2 ビット、Thumb では最下位ビットが 0 にそろう

出典: [ARM CPU Register Set](https://problemkaputt.de/gbatek.htm#armcpuregisterset)、[ARM Opcodes: Data Processing](https://problemkaputt.de/gbatek.htm#armopcodesdataprocessingalu)、[ARM Opcodes: Memory: Single Data Transfer](https://problemkaputt.de/gbatek.htm#armopcodesmemorysingledatatransferldrstrpld)、[THUMB Opcodes: Register Operations](https://problemkaputt.de/gbatek.htm#thumbopcodesregisteroperationsalubx)、[ARM CPU Memory Alignments](https://problemkaputt.de/gbatek.htm#armcpumemoryalignments)

## 例外

例外に入るときは、次の順に行う。**どの状態から入っても ARM 状態になる。**

1. 移る先のモードの R14 に戻り先を入れる
2. そのモードの SPSR に CPSR を写す
3. CPSR の T を 0、I を 1、モードを移る先にする（Reset と FIQ は F も 1）
4. PC をベクタにする

| ベクタ | 例外 | モード | R14 に入る値 | 戻り方 |
|---|---|---|---|---|
| `$00` | Reset | Supervisor | - | - |
| `$04` | 未定義命令 | Undefined | 次の命令 | `MOVS PC,R14` |
| `$08` | SWI | Supervisor | 次の命令 | `MOVS PC,R14` |
| `$0C` | プリフェッチアボート | Abort | - | GBA では起きない |
| `$10` | データアボート | Abort | - | GBA では起きない |
| `$18` | IRQ | IRQ | 次に実行するはずだった命令 + 4 | `SUBS PC,R14,#4` |
| `$1C` | FIQ | FIQ | - | GBA では起きない |

- IRQ の戻り先は、Thumb から入ったときも「次に実行するはずだった命令 + 4」で、同じ命令で戻れる
- IRQ を受け付けるのは、CPSR の I が 0 で、割り込みの要求があるとき（[interrupt.md](./interrupt.md)）。命令と命令のあいだで受け付ける

出典: [ARM CPU Exceptions](https://problemkaputt.de/gbatek.htm#armcpuexceptions)、[ARM Opcodes: Branch and Branch with Link](https://problemkaputt.de/gbatek.htm#armopcodesbranchandbranchwithlinkbblbxblxswibkpt)、[THUMB Opcodes: Jumps and Calls](https://problemkaputt.de/gbatek.htm#thumbopcodesjumpsandcalls)

## アドレスのずれ

32 ビットの読み書きは 4 の倍数、16 ビットは 2 の倍数のアドレスで行う。ずれたアドレスを渡すと次のようになる。

| 命令 | 動き |
|---|---|
| `STR`・`STRH`・`STM`・`LDM`・`PUSH`・`POP` | 下位ビットを無視して、そろえたアドレスに読み書きする |
| `LDR`・`SWP` の読み出し | そろえたアドレスから読み、`(アドレス & 3) × 8` ビット右に回す（`SWP` の書き込みは回さない） |
| `LDRH` で奇数 | 1 つ前の偶数のアドレスから読み、8 ビット右に回す（結果の bit 0〜7 に読んだ 16 ビットの上位バイト、bit 24〜31 に下位バイトが入り、あいだは 0） |
| `LDRSH` で奇数 | そのアドレスの 1 バイトを符号拡張する（`LDRSB` と同じ） |

`LDM`・`STM` で書き戻すベースの値は、そろえる前のアドレスから計算する（GBATEK に無く、SingleStepTests/ARM7TDMI の期待値に合わせる）。

出典: [ARM CPU Memory Alignments](https://problemkaputt.de/gbatek.htm#armcpumemoryalignments)

## サイクル数

サイクルには 3 種類ある。

- **N**（連続しない読み書き）：前の読み書きと関係の無いアドレス
- **S**（連続する読み書き）：前の読み書きのすぐ次のアドレス
- **I**（内部）：メモリを使わない。いつも 1 サイクル

N と S にかかるサイクル数は、読み書きする場所と幅で決まる（[memory-map.md](./memory-map.md#バスの幅とサイクル数)）。

| 命令 | サイクル | 追加 |
|---|---|---|
| 演算・MRS・MSR | 1S | R15 に書くと + 1S + 1N、シフト量がレジスタなら + 1I |
| `B`・`BL`（ARM）・`BX` | 2S + 1N | |
| `BL`（Thumb、2 命令ぶん） | 3S + 1N | |
| `SWI`・IRQ | 2S + 1N | |
| 未定義命令 | 2S + 1I + 1N | |
| `LDR` の仲間 | 1S + 1N + 1I | R15 に読むと + 1S + 1N |
| `STR` の仲間 | 2N | |
| `LDM`（n 個） | nS + 1N + 1I | R15 に読むと + 1S + 1N |
| `STM`（n 個） | (n − 1)S + 2N | |
| `SWP` | 1S + 2N + 1I | |
| `MUL` | 1S + mI | `MLA` は + 1I |
| `UMULL`・`SMULL` | 1S + (m + 1)I | `UMLAL`・`SMLAL` は + 1I |
| 条件が成り立たない | 1S | |

- 命令の読み出しは命令のある場所の、データの読み書きはデータのある場所のサイクル数で数える。`LDR` の 1N、`STR` の 1N、`LDM` の (n − 1)S + 1N、`STM` の (n − 1)S + 1N、`SWP` の 2N がデータで、残りが命令。飛んだときの命令のサイクルは、飛んだ先の場所で数える（Thumb の `BL` の最初の 1S は元の場所）
- m は掛ける数（Rs。Thumb の `MUL` では Rd の元の値）の上位ビットで決まる。bit 31〜8 がすべて 0 かすべて 1 なら 1、bit 31〜16 なら 2、bit 31〜24 なら 3、それ以外は 4。`UMULL`・`UMLAL` では「すべて 0」のときだけ小さくなる

出典: [ARM CPU Instruction Cycle Times](https://problemkaputt.de/gbatek.htm#armcpuinstructioncycletimes)、[ARM Opcodes: Multiply](https://problemkaputt.de/gbatek.htm#armopcodesmultiplyandmultiplyaccumulatemulmla)
