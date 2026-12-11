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
	// Items は画面に収まるぶんの項目の文言。
	Items []string
	// Selectable は Items の各項目を選べるか（選べない項目は説明の文で、薄く描く）。
	Selectable []bool
	// Cursor は Items の中のカーソルの位置。
	Cursor int
	// More は Items の下にまだ項目があるか。
	More bool
	// Less は Items の上にまだ項目があるか。
	Less bool
	// Message はメニューの下に出す知らせ（開けなかった理由など）。空なら出さない。
	Message string
}

// menuItem はメニューの項目 1 つ。action が nil なら選べない（説明の文）。
type menuItem struct {
	label  string
	action func()
}

// menuPage はメニューの 1 ページ。開くたびと項目を選んだあとに build で項目を作り直す（いまの状態を表示に映すため）。
type menuPage struct {
	title  string
	build  func(p *menuPage)
	items  []menuItem
	cursor int
	top    int // 画面のいちばん上に出している項目
}

func (p *menuPage) add(label string, action func()) {
	p.items = append(p.items, menuItem{label: label, action: action})
}

func (p *menuPage) rebuild() {
	p.items = p.items[:0]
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

// view は rows 行に収まるぶんの MenuView を作る。カーソルが見えるように top をずらす。
func (p *menuPage) view(rows int) MenuView {
	rows = max(1, rows)
	if p.cursor < p.top {
		p.top = p.cursor
	}
	if p.cursor >= p.top+rows {
		p.top = p.cursor - rows + 1
	}
	p.top = max(0, min(p.top, len(p.items)-rows))
	end := min(len(p.items), p.top+rows)
	v := MenuView{Title: p.title, Cursor: p.cursor - p.top, Less: p.top > 0, More: end < len(p.items)}
	for _, it := range p.items[p.top:end] {
		v.Items = append(v.Items, it.label)
		v.Selectable = append(v.Selectable, it.action != nil)
	}
	return v
}

// menu はページを重ねたもの。空ならメニューは閉じている。
type menu struct {
	pages []*menuPage
	rows  int // 最後に View で描いた行数（ページ送りの幅）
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
	page := max(1, m.rows-1)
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

// view は rows 行に収まるぶんのいまのページを返す。閉じていれば空。
// contents はいまのページの見出しと、すべての項目の文言を返す。view と違い、描く行数やスクロールの位置を変えない
// （外から様子を見るときに、人が見ているメニューを動かさないため）。閉じていれば空。
func (m *menu) contents() (title string, items []string) {
	if !m.visible() {
		return "", nil
	}
	p := m.top()
	for _, it := range p.items {
		items = append(items, it.label)
	}
	return p.title, items
}

func (m *menu) view(rows int) MenuView {
	if !m.visible() {
		return MenuView{}
	}
	m.rows = rows
	return m.top().view(rows)
}
