; GB の自作テスト ROM で共通に使うもの。
; 合否は mooneye-test-suite と同じ形で知らせる（docs/development/testing.md）:
;   合格: B・C・D・E・H・L を 3・5・8・13・21・34 にして LD B,B を実行する
;   不合格: B・C・D・E・H・L をすべて $42 にして LD B,B を実行する
; LD B,B のあとは同じ場所で止まる（JR で自分に飛び続ける）。

; カートリッジのヘッダ（$0100〜$014F）。エントリポイントから Main へ飛ぶ。
; ロゴ・タイトル・チェックサムなどは rgbfix が書き込む。
MACRO header
SECTION "header", ROM0[$0100]
    nop
    jp Main
    ds $0150 - @, 0
ENDM

; 合格を知らせて止まる
MACRO test_pass
    ld b, 3
    ld c, 5
    ld d, 8
    ld e, 13
    ld h, 21
    ld l, 34
    ld b, b
.pass_loop\@
    jr .pass_loop\@
ENDM

; 不合格を知らせて止まる
MACRO test_fail
    ld b, $42
    ld c, b
    ld d, b
    ld e, b
    ld h, b
    ld l, b
    ld b, b
.fail_loop\@
    jr .fail_loop\@
ENDM
