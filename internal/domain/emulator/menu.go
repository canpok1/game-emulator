package emulator

// MenuKey はメニューを動かす操作。キーボード・ゲームパッド・マウスの操作を、インフラ層がこれに直す。
type MenuKey int

// メニューの操作。
const (
	// MenuKeyUp はカーソルを 1 つ上へ動かす。
	MenuKeyUp MenuKey = iota
	// MenuKeyDown はカーソルを 1 つ下へ動かす。
	MenuKeyDown
	// MenuKeyPageUp はカーソルを 1 画面ぶん上へ動かす。
	MenuKeyPageUp
	// MenuKeyPageDown はカーソルを 1 画面ぶん下へ動かす。
	MenuKeyPageDown
	// MenuKeyEnter はカーソルの項目を選ぶ。
	MenuKeyEnter
	// MenuKeyBack は前のページへ戻る。最初のページならメニューを閉じる。
	MenuKeyBack
)

// MenuView はメニューを描くのに要るもの。インフラ層はこれだけを見て描く。
type MenuView struct {
	// Title はいまのページの見出し。
	Title string
	// Parents はいまのページまでにたどった上の階層のページの名前（最初のページから順に）。最初のページなら空。見出しの上に小さく描く。
	Parents []string
	// Items は画面に収まるぶんの項目の文言。設定の値は含まない（Values に分ける）。
	Items []string
	// Selectable は Items の各項目を選べるか（選べない項目は説明の文で、薄く描く）。
	Selectable []bool
	// Notes は Items と同じ添字で、各項目が補足の説明か。項目より小さく描く。
	Notes []bool
	// Values は Items と同じ添字で、各項目の設定の値（「オン」「2 倍」など）。無ければ空。項目の右端に色を付けて描く。
	Values []string
	// Keys は Items と同じ添字で、各項目と同じことをするショートカットキーの表記（F9 など）。無ければ空。項目の右端
	// （Values があるときは項目の文言のすぐ右）に小さく薄く描く。
	Keys []string
	// Separated は Items と同じ添字で、各項目の上に区切りの線を引くか。線は MenuSeparatorHeight 行の高さを取る。
	// 画面のいちばん上に出した項目（Items[0]）の上には引かないので、Separated[0] は常に false。
	Separated []bool
	// Cursor は Items の中のカーソルの位置。
	Cursor int
	// More は Items の下にまだ項目があるか。
	More bool
	// Less は Items の上にまだ項目があるか。
	Less bool
	// Message はメニューの下に出す知らせ（開けなかった理由など）。空なら出さない。
	Message string
}

// MenuSeparatorHeight は区切りの線が取る高さ（1 行を 1 としたとき）。
const MenuSeparatorHeight = 0.5

// menuItem はメニューの項目 1 つ。action が nil なら選べない（説明の文）。
type menuItem struct {
	label     string
	value     string // 設定の値。無ければ空
	note      bool   // 補足の説明か（項目より小さく描く）
	key       string // 同じことをするショートカットキーの表記。無ければ空
	separated bool   // 上に区切りの線を引くか
	action    func()
}

// menuPage はメニューの 1 ページ。開くたびと項目を選んだあとに build で項目を作り直す（いまの状態を表示に映すため）。
type menuPage struct {
	title  string
	crumb  string // 下の階層のページで、上の階層として出す短い名前。空なら title
	build  func(p *menuPage)
	items  []menuItem
	cursor int
	top    int // 画面のいちばん上に出している項目
	// separate は次に足す項目の上に区切りの線を引くか（sep で立て、add で使う）
	separate bool
	shown    int // 最後に view で画面に出した項目の数（ページ送りの幅）
}

func (p *menuPage) add(label string, action func()) {
	p.addKey(label, "", action)
}

// addValue は、設定の値 value を持つ項目を足す。key は同じことをするショートカットキーの表記（無ければ空）。
func (p *menuPage) addValue(label, value, key string, action func()) {
	p.addKey(label, key, action)
	p.items[len(p.items)-1].value = value
}

// addNote は、補足の説明の行（選べない）を足す。
func (p *menuPage) addNote(label string) {
	p.add(label, nil)
	p.items[len(p.items)-1].note = true
}

// addKey は、同じことをするショートカットキー key の表記を右端に添えた項目を足す。
func (p *menuPage) addKey(label, key string, action func()) {
	p.items = append(p.items, menuItem{label: label, key: key, separated: p.separate && len(p.items) > 0, action: action})
	p.separate = false
}

// sep は次に足す項目との間に区切りの線を引く（項目のまとまりを分ける）。続けて呼んでも線は 1 本だけ。
// まだ項目が無いとき（ページの先頭）に呼んでも線は引かない。
func (p *menuPage) sep() {
	p.separate = true
}

func (p *menuPage) rebuild() {
	p.items = p.items[:0]
	p.separate = false
	p.build(p)
	p.cursor = max(0, min(p.cursor, len(p.items)-1))
	if len(p.items) > 0 && p.items[p.cursor].action == nil {
		// カーソルは選べる項目に置く
		if i := p.nextSelectable(p.cursor, 1); i >= 0 {
			p.cursor = i
		}
	}
}

// nextSelectable は from から d の向き（1 か -1）に、最初の選べる項目を探す。from 自身も含む。無ければ -1。
func (p *menuPage) nextSelectable(from, d int) int {
	for i := from; i >= 0 && i < len(p.items); i += d {
		if p.items[i].action != nil {
			return i
		}
	}
	return -1
}

// move はカーソルを d だけ動かす。選べない項目は飛ばし、端を越えたら端の選べる項目で止める。
func (p *menuPage) move(d int) {
	if len(p.items) == 0 {
		return
	}
	step := 1
	if d < 0 {
		step = -1
	}
	target := max(0, min(p.cursor+d, len(p.items)-1))
	if i := p.nextSelectable(target, step); i >= 0 {
		p.cursor = i
		return
	}
	if i := p.nextSelectable(target, -step); i >= 0 {
		p.cursor = i
	}
}

// fits は top から end の手前までの項目を画面に出したときに rows 行に収まるかを返す。区切りの線も MenuSeparatorHeight 行の
// 高さを取るが、いちばん上に出す項目（top）の線は描かないので数えない。描く側（インフラ層）も同じ高さで並べる。
func (p *menuPage) fits(top, end, rows int) bool {
	h := 0.0
	for i := top; i < end; i++ {
		h++
		if i > top && p.items[i].separated {
			h += MenuSeparatorHeight
		}
	}
	return h <= float64(rows)
}

// view は rows 行に収まるぶんの MenuView を作る。カーソルが見えるように top をずらし、出した項目の数を shown に覚える
// （ページ送りの幅に使う）。
func (p *menuPage) view(rows int) MenuView {
	rows = max(1, rows)
	p.top = max(0, min(p.top, len(p.items)-1))
	if p.cursor < p.top {
		p.top = p.cursor
	}
	for p.top < p.cursor && !p.fits(p.top, p.cursor+1, rows) {
		p.top++
	}
	// 上の項目を 1 つ足しても末尾まで収まるなら、足す（項目が減ったり行が増えたりして、下に空きができたときに埋める）
	for p.top > 0 && p.fits(p.top-1, len(p.items), rows) {
		p.top--
	}
	end := p.top
	for end < len(p.items) && p.fits(p.top, end+1, rows) {
		end++
	}
	p.shown = end - p.top
	v := MenuView{Title: p.title, Cursor: p.cursor - p.top, Less: p.top > 0, More: end < len(p.items)}
	for i, it := range p.items[p.top:end] {
		v.Items = append(v.Items, it.label)
		v.Selectable = append(v.Selectable, it.action != nil)
		v.Notes = append(v.Notes, it.note)
		v.Values = append(v.Values, it.value)
		v.Keys = append(v.Keys, it.key)
		v.Separated = append(v.Separated, i > 0 && it.separated)
	}
	return v
}

// menu はページを重ねたもの。空ならメニューは閉じている。
type menu struct {
	pages []*menuPage
	rows  int // 最後に View で描いた行数（ページをまだ描いていない（shown が 0 の）ときのページ送りの幅）
	// closable はメニューを閉じてよいかを返す。nil なら常に閉じてよい。閉じてはいけないとき（ROM を開いていない）は、
	// 最初のページで戻っても閉じない
	closable func() bool
}

func (m *menu) open(p *menuPage) {
	m.pages = []*menuPage{p}
	p.rebuild()
}

func (m *menu) close() {
	if m.closable != nil && !m.closable() {
		// 閉じられないときは最初のページに戻す
		if len(m.pages) > 1 {
			m.pages = m.pages[:1]
			m.top().rebuild()
		}
		return
	}
	m.pages = nil
}

func (m *menu) visible() bool {
	return len(m.pages) > 0
}

func (m *menu) top() *menuPage {
	return m.pages[len(m.pages)-1]
}

// push は p を開いて重ねる。
func (m *menu) push(p *menuPage) {
	m.pages = append(m.pages, p)
	p.rebuild()
}

// replace はいまのページを p に替える（フォルダをたどるとき。戻ると、たどる前のページへ戻る）。
func (m *menu) replace(p *menuPage) {
	m.pages[len(m.pages)-1] = p
	p.rebuild()
}

// back は 1 つ前のページへ戻る。最初のページならメニューを閉じる（閉じられなければ何もしない）。
func (m *menu) back() {
	if len(m.pages) == 1 {
		m.close()
		return
	}
	m.pages = m.pages[:len(m.pages)-1]
	m.top().rebuild()
}

// press は操作 k を行う。メニューが閉じていれば何もしない。
func (m *menu) press(k MenuKey) {
	if !m.visible() {
		return
	}
	p := m.top()
	// いま出している項目の数（区切りの線があると rows より少ない）から 1 引いた数だけ送る。送った先の画面は線の数で
	// 出せる項目の数が変わるので、重なりが無くなることもある。まだ描いていなければ rows から決める
	page := max(1, m.rows-1)
	if p.shown > 0 {
		page = max(1, p.shown-1)
	}
	switch k {
	case MenuKeyUp:
		p.move(-1)
	case MenuKeyDown:
		p.move(1)
	case MenuKeyPageUp:
		p.move(-page)
	case MenuKeyPageDown:
		p.move(page)
	case MenuKeyEnter:
		m.choose(p, p.cursor)
	case MenuKeyBack:
		m.back()
	}
}

// choose は p の i 番目の項目を選ぶ。選んだあとも p が開いていれば、項目を作り直す。
func (m *menu) choose(p *menuPage, i int) {
	if i < 0 || i >= len(p.items) || p.items[i].action == nil {
		return
	}
	p.cursor = i
	p.items[i].action()
	if m.visible() && m.top() == p {
		p.rebuild()
	}
}

// point は画面の row 行目（View の Items の位置）にカーソルを合わせる（マウスを重ねたとき）。選べない項目なら動かさない。
func (m *menu) point(row int) {
	if !m.visible() {
		return
	}
	p := m.top()
	if i := p.top + row; row >= 0 && i < len(p.items) && p.items[i].action != nil {
		p.cursor = i
	}
}

// click は画面の row 行目の項目を選ぶ（マウスで押したとき）。
func (m *menu) click(row int) {
	if !m.visible() || row < 0 {
		return
	}
	p := m.top()
	m.choose(p, p.top+row)
}

// contents はいまのページの見出しと、すべての項目の文言（設定の値があれば「文言: 値」）を返す。view と違い、描く行数やスクロールの位置を変えない
// （外から様子を見るときに、人が見ているメニューを動かさないため）。閉じていれば空。
func (m *menu) contents() (title string, items []string) {
	if !m.visible() {
		return "", nil
	}
	p := m.top()
	for _, it := range p.items {
		s := it.label
		if it.value != "" {
			s += ": " + it.value
		}
		items = append(items, s)
	}
	return p.title, items
}

// view は rows 行に収まるぶんのいまのページを返す。閉じていれば空。
func (m *menu) view(rows int) MenuView {
	if !m.visible() {
		return MenuView{}
	}
	m.rows = rows
	v := m.top().view(rows)
	for _, p := range m.pages[:len(m.pages)-1] {
		name := p.crumb
		if name == "" {
			name = p.title
		}
		v.Parents = append(v.Parents, name)
	}
	return v
}
