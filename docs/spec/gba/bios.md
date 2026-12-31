# BIOS

`$00000000` からの 16KB。例外のベクタ、起動の処理、ゲームが `SWI` で呼ぶ関数が入っている。

## SWI

番号は、Thumb では命令の下位 8 ビット、ARM では bit 23〜16。引数は R0〜R3 で渡し、戻り値は R0・R1・R3 に入る。

| 番号 | 関数 | 番号 | 関数 |
|---|---|---|---|
| `$00` | SoftReset | `$0D` | GetBiosChecksum |
| `$01` | RegisterRamReset | `$0E`・`$0F` | BgAffineSet・ObjAffineSet |
| `$02`・`$03` | Halt・Stop | `$10` | BitUnPack |
| `$04`・`$05` | IntrWait・VBlankIntrWait | `$11`・`$12` | LZ77UnComp（8 ビット・16 ビットで書く） |
| `$06`・`$07` | Div・DivArm | `$13` | HuffUnComp |
| `$08` | Sqrt | `$14`・`$15` | RLUnComp（8・16 ビット） |
| `$09`・`$0A` | ArcTan・ArcTan2 | `$16`〜`$18` | Diff8bitUnFilter（8・16 ビット）・Diff16bitUnFilter |
| `$0B`・`$0C` | CpuSet・CpuFastSet | `$19`〜`$2A` | 音・MultiBoot・HardReset・CustomHalt など |

出典: [BIOS Functions](https://problemkaputt.de/gbatek.htm#biosfunctions)、[BIOS Function Summary](https://problemkaputt.de/gbatek.htm#biosfunctionsummary)

## カートリッジへ飛んだときの状態

BIOS は起動の処理を終えると、`$08000000` へ ARM 状態・System モードで飛ぶ。SoftReset は次の状態にする（起動のあとのスタックも同じ値）。

| レジスタ | 値 |
|---|---|
| SP_usr（System と共通） | `$03007F00` |
| SP_irq | `$03007FA0` |
| SP_svc | `$03007FE0` |
| R0〜R12・LR_svc・SPSR_svc・LR_irq・SPSR_irq | 0 |

- `$03007E00`〜`$03007FFF` は 0 で埋まる
- POSTFLG（`$04000300`）は 1
- 背景の PA・PD（`$04000020`・`$04000026`・`$04000030`・`$04000036`）は `$0100`（等倍）。GBATEK に無いが、[jsmolka/gba-tests](../../../test/roms/gba-tests/README.md) は設定しないでビットマップを出す

出典: [BIOS Reset Functions](https://problemkaputt.de/gbatek.htm#biosresetfunctions)、[GBA Interrupt Control](https://problemkaputt.de/gbatek.htm#gbainterruptcontrol)、[GBA Cartridge Header](https://problemkaputt.de/gbatek.htm#gbacartridgeheader)、[GBA System Control](https://problemkaputt.de/gbatek.htm#gbasystemcontrol)

## 読み出しの保護

BIOS を読めるのは、BIOS の中の命令だけ。外から読むと、**最後に読み込んだ BIOS の命令** の値が返る。実機の BIOS では次の番地の命令になる（+ 8 は、CPU が 2 つ先の命令まで読んでいるため。[cpu.md](./cpu.md#先読みと-r15)）。

| いつ | 番地 |
|---|---|
| 起動・SoftReset のあと | `$00DC` + 8 |
| 割り込みの処理の中 | `$0134` + 8 |
| 割り込みのあと | `$013C` + 8 |
| SWI のあと | `$0188` + 8 |

出典: [GBA Unpredictable Things](https://problemkaputt.de/gbatek.htm#gbaunpredictablethings)（Reading from BIOS Memory）
