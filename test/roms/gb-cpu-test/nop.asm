; NOP（gbz80(7) の NOP）を確かめる。
; NOP はどのレジスタもフラグも変えない（gbz80(7)、Pan Docs の CPU Instruction Set）。
; フラグをすべて 1 にした場合と、すべて 0 にした場合のそれぞれで、NOP のあとの
; A・F・B・C・D・E・H・L・SP が、NOP の前に入れた値のままかを確かめる。

INCLUDE "common.inc"

    header

; スタックの一番上
DEF STACK_TOP EQU $E000             ; WRAM の終わりの次。スタックはここから下に積む

SECTION "regs", WRAM0
; PUSH rr は SP を減らしながら上位・下位の順に書くので、SP を Regs + 8 にして HL・DE・BC・AF の順に積むと、
; Regs には下のアドレスから F・A・C・B・E・D・L・H の順に並ぶ
Regs:   ds 8                        ; NOP のあとの F・A・C・B・E・D・L・H
RegsSP: ds 2                        ; NOP のあとの SP（下位・上位）

; AF に \1 を、BC・DE・HL に決まった値を入れて NOP を実行し、そのあとのレジスタを Regs・RegsSP に書き出す。
; 書き出しにはフラグを変えない命令（LD・PUSH）だけを使う。
MACRO run_nop
    ld bc, \1
    push bc
    pop af
    ld bc, $5678
    ld de, $9ABC
    ld hl, $DEF0

    nop

    ld [RegsSP], sp
    ld sp, Regs + 8
    push hl
    push de
    push bc
    push af
    ld sp, STACK_TOP
ENDM

SECTION "main", ROM0[$0150]
Main:
    ld sp, STACK_TOP

    ; フラグをすべて 1（F = $F0）
    run_nop $12F0
    ld hl, Expected1
    call CompareRegs

    ; フラグをすべて 0（F = $00）
    run_nop $3400
    ld hl, Expected2
    call CompareRegs

    test_pass

; Regs・RegsSP（10 バイト）を HL が指す期待値と比べる。違えば不合格で止まる。
CompareRegs:
    ld de, Regs
    ld c, 10
.loop
    ld a, [de]
    cp a, [hl]
    jr nz, .fail
    inc de
    inc hl
    dec c
    jr nz, .loop
    ret
.fail
    test_fail

; 期待値。並びは Regs・RegsSP と同じ（F・A・C・B・E・D・L・H・SP の下位・SP の上位）。
; A・F は run_nop の引数、B〜L は run_nop の中で入れる値と合わせる
Expected1:
    db $F0, $12, $78, $56, $BC, $9A, $F0, $DE, LOW(STACK_TOP), HIGH(STACK_TOP)
Expected2:
    db $00, $34, $78, $56, $BC, $9A, $F0, $DE, LOW(STACK_TOP), HIGH(STACK_TOP)
