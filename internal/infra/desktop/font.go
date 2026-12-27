package desktop

import (
	"bytes"
	_ "embed"
	"fmt"
	"strings"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// menuFontTTF はメニューの文字に使う日本語のフォント（M PLUS 1p Regular、SIL Open Font License 1.1）。
// 入手元とライセンスは fonts/mplus1p/README.md と fonts/mplus1p/OFL.txt。
//
//go:embed fonts/mplus1p/MPLUS1p-Regular.ttf
var menuFontTTF []byte

// newMenuFace はメニューの文字を描くフォントを読み込む。大きさは描くときにウィンドウの大きさに合わせて決める。
func newMenuFace() (*text.GoTextFace, error) {
	src, err := text.NewGoTextFaceSource(bytes.NewReader(menuFontTTF))
	if err != nil {
		return nil, fmt.Errorf("failed to load menu font: %w", err)
	}
	return &text.GoTextFace{Source: src}, nil
}

// printable は制御文字（タブ・改行など）と、行や段落を区切る文字（U+2028・U+2029）を「?」にする。
// text.Draw はこれらで行を変えるので、そのまま描くと次の行に重なるため（ファイル名には入りうる）。
func printable(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp) {
			b.WriteByte('?')
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// ellipsis は長すぎて切った文字列の末尾に付ける印。
const ellipsis = "…"

// wrapText は s を、face で描いた幅が width に収まるように文字ごとに折り返し、最大 maxLines 行にする。
// 収まらなかったぶんは、最後の行の末尾を「…」にして切る。s が空なら行を返さない。
func wrapText(s string, width float64, face text.Face, maxLines int) []string {
	var lines []string
	rs := []rune(s)
	for len(rs) > 0 && len(lines) < maxLines {
		if len(lines) == maxLines-1 {
			lines = append(lines, truncateRight(string(rs), width, face))
			break
		}
		// 1 行に入るだけの文字を取る（1 文字も入らなくても、1 文字は取って先へ進む）
		n := 1
		for n < len(rs) && textWidth(string(rs[:n+1]), face) <= width {
			n++
		}
		lines = append(lines, string(rs[:n]))
		rs = rs[n:]
	}
	return lines
}

// truncateRight は、face で描いた幅が width を超えたら、末尾を「…」にして収める。
func truncateRight(s string, width float64, face text.Face) string {
	if textWidth(s, face) <= width {
		return s
	}
	rs := []rune(s)
	for n := len(rs) - 1; n > 0; n-- {
		if t := string(rs[:n]) + ellipsis; textWidth(t, face) <= width {
			return t
		}
	}
	return ellipsis
}

// truncateLeft は、face で描いた幅が width を超えたら、先頭を「…」にして末尾を残す。
func truncateLeft(s string, width float64, face text.Face) string {
	if textWidth(s, face) <= width {
		return s
	}
	rs := []rune(s)
	for n := 1; n < len(rs); n++ {
		if t := ellipsis + string(rs[n:]); textWidth(t, face) <= width {
			return t
		}
	}
	return ellipsis
}

// textWidth は s を face で 1 行に描いたときの幅を返す。
func textWidth(s string, face text.Face) float64 {
	w, _ := text.Measure(s, face, 0)
	return w
}

// textTop は、上端が y で高さ h の行の上下の真ん中に、face の文字を描くときの上端（drawText に渡す y）を返す。
// フォントは文字の上下に空きを持つので、文字の大きさではなくフォントの高さで決める。
// face の大きさ（Size）は、描く大きさにしてから渡す。
func textTop(y, h float64, face text.Face) float64 {
	m := face.Metrics()
	return y + (h-m.HAscent-m.HDescent)/2
}

// breadcrumbs は、上の階層のページの名前 parents を「メニュー › 設定 ›」のように並べる。
// 末尾の「›」は、続きが下の見出し（いまのページ）であることを表す。
// face で描いた幅が width に入らなければ、いまのページに近い名前を残し、上から順に「…」に替える。
func breadcrumbs(parents []string, width float64, face text.Face) string {
	const sep = " ›"
	var s string
	for i := range parents {
		names := parents[i:]
		if i > 0 {
			names = append([]string{ellipsis}, names...)
		}
		s = printable(strings.Join(names, sep+" ")) + sep
		if textWidth(s, face) <= width {
			return s
		}
	}
	return truncateRight(s, width, face)
}

// titleSize は、ページの見出し s を描く文字の大きさを返す。項目の文字の大きさ base の menuTitleRatio 倍にし、
// 幅 width に入らなければ入る大きさまで小さくする（ファイル名の入る見出しが切れにくいように）。base より小さくはしない。
func titleSize(s string, width, base float64, face *text.GoTextFace) float64 {
	size := base * menuTitleRatio
	for size > base && textWidth(s, &text.GoTextFace{Source: face.Source, Size: size}) > width {
		// 文字の幅は大きさにきっちり比例しないので、入るまで少しずつ小さくする
		size *= 0.98
	}
	return max(base, size)
}
