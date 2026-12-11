package emulator

import (
	"fmt"
	"path/filepath"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// App はウィンドウ版のエミュレータの機能（ROM を開いて回す・メニュー・終了）をまとめる。ebiten を使わないので、
// 偽の Machine と Storage でテストできる。インフラ層（internal/infra/desktop）は、毎ティック入力を App に渡し、
// Running のあいだだけ Session を進め、MenuView を描く。
type App struct {
	catalog *Catalog
	st      Storage
	opts    machine.Options

	romPath string   // 開いている ROM のパス。空なら開いていない
	rom     []byte   // 開いている ROM の中身（電源を入れ直すときに使う）
	session *Session // 開いている ROM を回す Session。nil なら開いていない

	controls []string // 操作方法のページに出す行。割り当てを持つインフラ層が決める

	menu menu
	quit bool
	err  error // メニューの操作で起きたエラー。TakeError で取り出す
}

// NewApp は App を作る。opts はハードを作るときに渡す（サンプルレートなど）。
// controls はメニューの「操作方法」に出す行（キーとボタンの割り当て）。「■」で始まる行は見出しとして使う。
func NewApp(catalog *Catalog, st Storage, opts machine.Options, controls []string) *App {
	return &App{catalog: catalog, st: st, opts: opts, controls: controls}
}

// TakeError はメニューの操作で起きたエラー（電源の入れ直しに失敗したなど）を返し、忘れる。無ければ nil。
// インフラ層が毎ティック呼んでログに出す。
func (a *App) TakeError() error {
	err := a.err
	a.err = nil
	return err
}

// Open は romPath の ROM を読み、ハードを判定して電源を入れる。メニューは閉じる。失敗したときは前の状態のまま。
func (a *App) Open(romPath string) error {
	rom, err := a.st.ReadFile(romPath)
	if err != nil {
		return fmt.Errorf("failed to read rom for app: %w", err)
	}
	s, err := a.newSession(filepath.Base(romPath), rom)
	if err != nil {
		return err
	}
	a.romPath, a.rom, a.session = romPath, rom, s
	a.menu.close()
	return nil
}

func (a *App) newSession(name string, rom []byte) (*Session, error) {
	m, _, err := a.catalog.Open(name, rom, a.opts)
	if err != nil {
		return nil, fmt.Errorf("failed to start machine: %w", err)
	}
	return NewSession(m, rom), nil
}

// PowerCycle は開いている ROM の電源を入れ直す（ハードを作り直す）。メニューは閉じる。
func (a *App) PowerCycle() error {
	if a.session == nil {
		return nil
	}
	s, err := a.newSession(filepath.Base(a.romPath), a.rom)
	if err != nil {
		return err
	}
	a.session = s
	a.menu.close()
	return nil
}

// Session は開いている ROM を回す Session を返す。開いていなければ nil。
func (a *App) Session() *Session {
	return a.session
}

// ROMPath は開いている ROM のパスを返す。開いていなければ空。
func (a *App) ROMPath() string {
	return a.romPath
}

// Running はゲームを進めるか（ROM を開いていて、メニューを閉じている）を返す。
func (a *App) Running() bool {
	return a.session != nil && !a.menu.visible()
}

// MenuVisible はメニューを開いているかを返す。
func (a *App) MenuVisible() bool {
	return a.menu.visible()
}

// OpenMenu はメニューを開く（ゲームは止まる）。開いていれば何もしない。
func (a *App) OpenMenu() {
	if !a.menu.visible() {
		a.menu.open(a.mainPage())
	}
}

// ToggleMenu は閉じていればメニューを開き、開いていれば閉じる（ゲームパッドのホームボタンなど）。
func (a *App) ToggleMenu() {
	if a.menu.visible() {
		a.menu.close()
		return
	}
	a.OpenMenu()
}

// Press はメニューの操作 k を行う。メニューが閉じていれば何もしない。
func (a *App) Press(k MenuKey) {
	a.menu.press(k)
}

// Point は画面の row 行目（MenuView の Items の位置）にカーソルを合わせる。
func (a *App) Point(row int) {
	a.menu.point(row)
}

// Click は画面の row 行目の項目を選ぶ。
func (a *App) Click(row int) {
	a.menu.click(row)
}

// MenuView は rows 行に収まるぶんのメニューを返す。閉じていれば空。
func (a *App) MenuView(rows int) MenuView {
	return a.menu.view(rows)
}

// QuitRequested はメニューで「終了する」を選んだかを返す。
func (a *App) QuitRequested() bool {
	return a.quit
}

// mainPage はゲーム中に開くメニューの最初のページ。
func (a *App) mainPage() *menuPage {
	return &menuPage{title: "メニュー", build: func(p *menuPage) {
		if a.session != nil {
			p.add("ゲームに戻る", a.menu.close)
			p.add("電源を入れ直す", func() {
				if err := a.PowerCycle(); err != nil {
					a.err = fmt.Errorf("failed to power cycle from menu: %w", err)
				}
			})
		}
		p.add("操作方法", func() { a.menu.push(a.controlsPage()) })
		p.add("終了する", func() { a.quit = true })
	}}
}

// controlsPage はキーボードとゲームパッドの割り当てを見せるページ。
func (a *App) controlsPage() *menuPage {
	return &menuPage{title: "操作方法", build: func(p *menuPage) {
		for _, line := range a.controls {
			p.add(line, nil)
		}
		p.add("戻る", a.menu.back)
	}}
}
