; GB の自作テスト ROM で共通に使うもの。
; 合否は mooneye-test-suite と同じ形で知らせる（docs/development/testing.md）:
;   合格: B・C・D・E・H・L を 3・5・8・13・21・34 にして LD B,B を実行する
;   不合格: B・C・D・E・H・L をすべて $42 にして LD B,B を実行する
; LD B,B のあとは同じ場所で止まる（JR で自分に飛び続ける）。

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

; $0000〜$00FF（RST と割り込みの飛び先）と、カートリッジのヘッダ（$0100〜$014F）。
; 使うソースは本体を SECTION "main", ROM0[$0150] に置く（飛び先の領域に本体が入らないようにする）。
; $0000〜$00FF は $FF（RST $38）で埋め、$0038 に不合格を置く。CPU の誤りでここに飛ぶと、
; $FF のところに入れば RST $38 で $0038 に飛び、不合格で止まる。
; ヘッダはエントリポイントから Main へ飛ぶ。ロゴ・タイトル・チェックサムなどは rgbfix が書き込む。
MACRO header
SECTION "vectors", ROM0[$0000]
    ds $0038 - @, $FF
Unexpected:
    test_fail
    ds $0100 - @, $FF
SECTION "header", ROM0[$0100]
    nop
    jp Main
    ds $0150 - @, 0
ENDM
