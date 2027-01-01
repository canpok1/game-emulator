package emulator

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// errNoROMInFolder は開いたフォルダに ROM が無いときのエラー。
var errNoROMInFolder = errors.New("no rom in folder")

// AppOptions は App の作り方。
type AppOptions struct {
	// Machine はハードを作るときに渡す（サンプルレートなど）。
	Machine machine.Options
	// Controls はメニューの「操作方法」に出す行を、いまの割り当てから作る関数。「■」で始まる行は見出しとして使う。
	// nil なら操作方法のページには「戻る」だけを出す。
	Controls func(Bindings) []string
	// DefaultBindings は設定のファイルに割り当てを書いていないときの、人の入力の割り当て（インフラ層が決める）。
	DefaultBindings Bindings
	// InputNames は割り当ての入力の名前をそろえるもの（インフラ層が決める）。
	InputNames InputNames
	// ConfigPath は設定のファイルのパス。空なら設定を読み書きしない（最近使った ROM・ROM のフォルダを覚えない）。
	ConfigPath string
	// HomeDir は「ROM を選ぶ...」で、ほかに手がかりが無いときに最初に開くフォルダ。
	HomeDir string
	// ROMChooser は OS 標準のファイルを選ぶ画面を出すもの。nil なら「ROM を選ぶ...」の項目を出さない。
	ROMChooser ROMChooser
	// Clock はステートと録画のファイル名に付ける日時を取る時計。nil ならステートを保存せず、録画もしない（項目を出さない）。
	Clock Clock
	// Video は録画の動画を書くもの。nil なら録画しない（項目を出さない）。ファイル名に日時を付けるので、録画には Clock も要る。
	Video VideoEncoder
	// Keys はメニューの項目の右端に添える、同じことをするショートカットキーの表記。
	Keys ShortcutKeys
	// Display は設定のファイルの表示の設定を、この起動のあいだだけ上書きする値（起動オプションで指定したもの）。
	// 上書きした値は設定のファイルに書かない（設定のページで「保存する」を選んだときだけ書く）。
	Display DisplayOverride
	// InfoPanelAlways は、情報パネルを設定（Display の InfoPanel）に関わらず出しているか（MCP のサーバーを立てるとき）。設定のページの項目を選べなくする。
	InfoPanelAlways bool
	// AlwaysRecordDir は常時録画の動画を置くフォルダ。空なら常時録画しない（設定のページに項目を出さない）。
	AlwaysRecordDir string
	// AlwaysRecord は設定のファイルの常時録画の設定を、この起動のあいだだけ上書きする値（起動オプションで指定したもの）。
	AlwaysRecord AlwaysRecordOverride
	// Folders は常時録画の保存先をファイルマネージャで開くもの。nil なら設定のページに「保存先のフォルダを開く」を出さない。
	Folders FolderOpener
	// Cables は通信ケーブルで別のエミュレータとつなぐもの。nil なら通信ケーブルの項目を出さない。
	Cables CableNetwork
	// LoadScriptProgram は Lua の自動操作スクリプト（.lua）を読み込むもの（internal/infra/lua）。nil なら .lua を再生しない。
	LoadScriptProgram ScriptProgramLoader
}

// ShortcutKeys はメニューと同じことをするショートカットキーの表記（F9 など）。空ならその項目には添えない。
type ShortcutKeys struct {
	// Fullscreen はフルスクリーンを切り替えるキー。
	Fullscreen string
	// Record は録画を始める・止めるキー。
	Record string
	// Speed はゲームの速さを切り替えるキー。
	Speed string
	// Back は「入力を確かめる」のページで前のページへ戻るキーの表記（そのページの「戻る」に添える。ほかのページでは戻るキーが多いので添えない）。
	Back string
	// CloseChooser は、OS 標準のファイルを選ぶ画面を閉じるキーの表記（画面を出しているあいだの案内に添える）。
	CloseChooser string
}

// App はウィンドウ版のエミュレータの機能（ROM を選んで開く・回す・メニュー・終了）をまとめる。ebiten を使わないので、
// 偽の Machine と Storage でテストできる。インフラ層（internal/infra/desktop）は、毎ティック入力を App に渡し、
// Running のあいだだけ Session を進め、MenuView を描く。
//
// ROM を開いていないあいだは、メニュー（ROM を選ぶ画面）を開いたままにする。
type App struct {
	catalog *Catalog
	st      Storage
	opts    AppOptions

	romPath string   // 開いている ROM のパス。空なら開いていない
	rom     []byte   // 開いている ROM の中身（電源を入れ直すときに使う）
	session *Session // 開いている ROM を回す Session。nil なら開いていない

	menu    menu
	message string // メニューの下に出す知らせ（開けなかった理由など）。次の操作で消す
	// menuByPerson は、開いているメニューを人が開いたか、人が操作したか（キーボード・ゲームパッド・マウス・ドラッグ&ドロップ・OS 標準のファイルを選ぶ画面）。
	// メニューを開いているときだけ意味を持つ。false なら AI（MCP）が開いて、人はまだ触っていない。AI は人のメニューを閉じられない（checkNotPersonMenu）
	menuByPerson bool
	// remotePausedAt は、AI（MCP）がメニューを開かずにゲームを止めた時刻（pauseByRemote）。止めていなければゼロ。
	// ゼロに戻すのは、ゲームを進める操作（Resume・playScript・LoadState・switchSession）と、OpenMenu。メニューを開いたあとは
	// メニューで止める（メニューを閉じればゲームに戻る）ので、メニューと同時には使わない
	remotePausedAt time.Time
	// scriptByRemote は、再生している自動操作スクリプトを外から（AI が MCP で）始めたか。再生しているときだけ意味を持つ。
	// AI が始めた再生では、画面の下に「再生中」の案内を出さない（AI の様子は帯に出す。PlayingRemoteScript）。人が始める再生（playScript）は false に、
	// AI が始める再生（Remote の PlayScript・PlayScriptText・LoadState）は始めたあとで true にする
	scriptByRemote bool
	// remoteScriptName は、AI が始めた再生の自動操作スクリプトのファイル名（帯に出すため）。文字列で渡されたときは空。
	// scriptByRemote が true のときだけ意味を持つ
	remoteScriptName string
	// pauseAfterScript は、再生している自動操作スクリプトが終わったら、ゲームを止めるか（PlayScriptOptions.PauseAfter）。
	// 再生を始めるたびに startScript が決め直すので、再生しているときだけ意味を持つ
	pauseAfterScript bool
	// remoteRecordEnd は、AI が始めた録画が StopRecording のほかで終わったときの、その理由（AI が次に止めようとしたときに伝える）。無ければ nil
	remoteRecordEnd error
	// steppedRemote は、最後の Step で AI（MCP）が入れたボタン（外から押したボタンと、AI が始めたスクリプトのボタン。StepRemoteButtons）
	steppedRemote machine.Buttons
	// scriptLogs は、再生している（最後に再生した）自動操作スクリプトが記録に残した文（Lua の log）。新しいものが後ろ
	scriptLogs []string
	// reportedEnd は、もう扱った（知らせた・知らせないと決めた）自動操作スクリプトの終わった理由（handleScriptEnd）
	reportedEnd  *ScriptEnd
	quit         bool
	err          error   // メニューの操作で起きた、ログに出すエラー。TakeError で取り出す
	display      Display // いま効いている表示の設定。起動時に設定から読んで起動オプションで上書きし、設定のページで変える
	speed        int     // ゲームの速さ（実機の何倍か）。speeds のどれか
	savedDisplay Display // 設定のファイルにある表示の設定。display と違えば、保存していない変更がある

	always         AlwaysRecord   // いま効いている常時録画の設定。display と同じく起動オプションで上書きし、設定のページで変える
	savedAlways    AlwaysRecord   // 設定のファイルにある常時録画の設定
	alwaysSeg      *alwaysSegment // 常時録画で撮っている途中の区切り。nil なら撮っていない
	alwaysFailed   bool           // 常時録画を始められなかった。オンにし直すか別の ROM を開くまで試さない
	maxWindowScale int            // モニタに収まる倍率の上限。0 なら決めていない（MaxWindowScale）

	bindings      Bindings    // いま効いている人の入力の割り当て。起動時に設定から読み、設定のページで変える
	savedBindings Bindings    // 設定のファイルにある割り当て。bindings と違えば、保存していない変更がある
	capture       *capture    // 割り当てる入力を待っているところ。nil なら待っていない
	inputCheck    *menuPage   // 最後に開いた「入力を確かめる」のページ（閉じても残す。出しているかは CheckingInputs で見る）。nil なら開いたことがない
	inputStatus   InputStatus // 「入力を確かめる」のページに出す、人の入力の様子

	battery     batteryFile // 開いている ROM の電池付き RAM と .sav
	batteryLock FileLock    // 開いている ROM の .sav を守るロック。nil ならロックしていない

	remote *Remote // 外（MCP など）から操作する窓口

	cable *cable // 差している（つなごうとしている）通信ケーブル。nil なら差していない

	choosing *choosing // 出しているファイルを選ぶ画面。nil なら出していない

	rec        *recording     // 録画している途中の動画。nil なら録画していない
	saving     []*savingVideo // 止めたあと、保存している途中の動画
	videoPanel VideoPanel     // 録画の画面の下に足す帯を作るもの。nil なら足さない
	notice     string         // ゲームの画面に出す知らせ。TakeNotice で取り出す

	// configErr は最後に設定を読めなかったときのエラーの文。メニューを作り直すたびに同じエラーをログに出さないように使う
	configErr string
}

// NewApp は App を作る。ROM を開いていないので、メニュー（ROM を選ぶ画面）を開いた状態で始まる。
func NewApp(catalog *Catalog, st Storage, opts AppOptions) *App {
	a := &App{catalog: catalog, st: st, opts: opts, speed: speeds[0]}
	a.remote = newRemote(a)
	a.menu.closable = func() bool { return a.session != nil }
	c := a.config()
	a.savedDisplay = displayFromConfig(c)
	a.display = opts.Display.apply(a.savedDisplay)
	a.savedAlways = alwaysRecordFromConfig(c)
	a.always = opts.AlwaysRecord.apply(a.savedAlways)
	a.savedBindings = a.bindingsFromConfig(c)
	a.bindings = a.savedBindings
	if a.always.On {
		// 前に起動したときの区切りのうち、多すぎるぶんを消す（オフで起動したときは消さない）
		a.pruneAlwaysRecord()
	}
	a.OpenMenu()
	return a
}

// addErr はログに出すエラーを足す。TakeError で取り出すまでに起きたエラーは、すべてまとめて返す。
func (a *App) addErr(err error) {
	a.err = errors.Join(a.err, err)
}

// TakeError はメニューの操作で起きたエラー（設定を保存できなかった・電源の入れ直しに失敗したなど）を返し、忘れる。
// 無ければ nil。インフラ層が毎ティック呼んでログに出す。
func (a *App) TakeError() error {
	err := a.err
	a.err = nil
	return err
}

// OpenPath は path が ROM のファイルならそれを開き、フォルダならフォルダで起動する（OpenFolder）。
// コマンドの引数と、ウィンドウへのドラッグ&ドロップで使う。
func (a *App) OpenPath(path string) error {
	isDir, err := a.st.IsDir(path)
	if err != nil {
		return fmt.Errorf("failed to open path: %w", err)
	}
	if isDir {
		return a.OpenFolder(path)
	}
	return a.Open(path)
}

// OpenFolder はフォルダで起動する。ROM が無ければエラーを返す。ROM があればフォルダを ROM のフォルダとして覚え、
// 1 つならすぐ開き、2 つ以上ならその一覧をメニューに出す（「1 フォルダ＝1 ゲーム」で置けばフォルダを渡すだけで遊べる）。
func (a *App) OpenFolder(dir string) error {
	roms, err := a.romsIn(dir)
	if err != nil {
		return err
	}
	switch len(roms) {
	case 0:
		return fmt.Errorf("failed to open folder; dir: %v: %w", dir, errNoROMInFolder)
	case 1:
		// 開けたときだけ ROM のフォルダとして覚える
		if err := a.Open(filepath.Join(dir, roms[0].name)); err != nil {
			return err
		}
		a.setROMDir(dir)
		return nil
	default:
		a.setROMDir(dir)
		a.OpenMenu()
		a.menu.push(a.folderPage(dir))
		return nil
	}
}

// Open は romPath の ROM を読み、ハードを判定して電源を入れる。最近使った ROM に覚え、メニューは閉じる。
// 電池付き RAM の .sav をほかの game-emulator が使っていれば、ErrFileLocked を返して開かない。
// 失敗したときは前の状態のまま。
func (a *App) Open(romPath string) error {
	rom, err := a.st.ReadFile(romPath)
	if err != nil {
		return fmt.Errorf("failed to read rom for app: %w", err)
	}
	s, err := a.newSession(filepath.Base(romPath), rom)
	if err != nil {
		return err
	}
	lock, err := a.lockBattery(romPath, s)
	if err != nil {
		return err
	}
	a.switchSession(romPath, rom, s, lock)
	a.menu.close()
	a.message = ""
	a.updateConfig(func(c *Config) { c.AddRecentROM(romPath) })
	return nil
}

func (a *App) newSession(name string, rom []byte) (*Session, error) {
	m, _, err := a.catalog.Open(name, rom, a.opts.Machine)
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
	a.switchSession(a.romPath, a.rom, s, a.batteryLock)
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

// Running はゲームを進めるか（ROM を開いていて、メニューを閉じていて、AI が止めていない）を返す。
func (a *App) Running() bool {
	return a.session != nil && !a.menu.visible() && a.remotePausedAt.IsZero()
}

// MenuVisible はメニューを開いているかを返す。
func (a *App) MenuVisible() bool {
	return a.menu.visible()
}

// OpenMenu はメニューを開く（ゲームは止まる）。開いていれば何もしない。
// AI が止めているあいだに開いたときは、メニューで止めていることに替える（人がメニューを閉じれば、ゲームに戻れるように）。
func (a *App) OpenMenu() {
	if !a.menu.visible() {
		a.remotePausedAt = time.Time{}
		a.message = ""
		a.menu.open(a.mainPage())
		// 人のメニューとして開く。AI が開いたとき（Remote.OpenPath）は、呼んだ側が開いたあとで false にする
		a.menuByPerson = true
	}
}

// remotePauseShownAfter は、AI がゲームを止めてから、止めていることを画面に出すまでの長さ。AI が短いスクリプトを
// PauseAfter で続けて再生すると、1 つ終わるごとに少しだけ止まる。そのたびに出したり消したりして、ちらつかないようにする。
const remotePauseShownAfter = time.Second

// pauseByRemote は、AI の操作として、メニューを開かずにゲームを止める（ゲームの画面は出したまま）。
// もう止めているときと、メニューを開いているときは何もしない（人が開いたメニューは、人のメニューのままにする）。
// Remote.Resume のほか、電源の入れ直し・ROM を開く・スクリプトの再生・ステートの読み込みで、またゲームを進める。
func (a *App) pauseByRemote() {
	if a.Running() {
		a.remotePausedAt = a.remote.now()
	}
}

// ShowsRemotePause は、AI がゲームを止めていることを画面に出すか（止めてから remotePauseShownAfter が過ぎたか）を返す。
func (a *App) ShowsRemotePause() bool {
	return !a.remotePausedAt.IsZero() && a.remote.now().Sub(a.remotePausedAt) >= remotePauseShownAfter
}

// ToggleMenu は閉じていればメニューを開き、開いていれば閉じる（ゲームパッドのホームボタンなど）。
// ROM を開いていなければ閉じない。ファイルを選ぶ画面を出しているあいだは何もしない（ChoosingROM）。
func (a *App) ToggleMenu() {
	if a.ChoosingROM() {
		return
	}
	a.menuByPerson = true
	if a.menu.visible() {
		a.message = ""
		a.menu.close()
		return
	}
	a.OpenMenu()
}

// Press はメニューの操作 k を行う。メニューが閉じていれば何もしない。
// 人が操作するので、AI が開いたメニューでも人のメニューにする（人が設定などをしているあいだに AI が閉じないため）。
// ファイルを選ぶ画面を出しているあいだは、MenuKeyBack でその画面を閉じるだけで、ほかの操作は受け付けない。
func (a *App) Press(k MenuKey) {
	if a.ChoosingROM() {
		if k == MenuKeyBack {
			a.cancelChoosing()
		}
		return
	}
	if a.menu.visible() {
		a.message = ""
		a.menuByPerson = true
	}
	a.menu.press(k)
}

// Point は画面の row 行目（MenuView の Items の位置）にカーソルを合わせる。ファイルを選ぶ画面を出しているあいだは何もしない。
func (a *App) Point(row int) {
	if a.ChoosingROM() {
		return
	}
	a.menu.point(row)
}

// Click は画面の row 行目の項目を選ぶ。Press と同じく、人のメニューにする。ファイルを選ぶ画面を出しているあいだは何もしない。
func (a *App) Click(row int) {
	if a.ChoosingROM() {
		return
	}
	if a.menu.visible() {
		a.message = ""
		a.menuByPerson = true
	}
	a.menu.click(row)
}

// Drop はウィンドウへドラッグ&ドロップされたパスを開く（最初の 1 つだけ）。開けなければメニューに理由を出す。
// ファイルを選ぶ画面を出しているあいだは何もしない。
func (a *App) Drop(paths []string) {
	if len(paths) == 0 || a.ChoosingROM() {
		return
	}
	a.openByPerson(paths[0])
}

// openByPerson は人が選んだ path（ドラッグ&ドロップ・ファイルを選ぶ画面）を開く。開けなければメニューに理由を出す。
func (a *App) openByPerson(path string) {
	// 開いた結果メニューを出したとき（フォルダの ROM の一覧・開けなかった理由）は、人のメニューにする
	defer func() { a.menuByPerson = true }()
	if err := a.OpenPath(path); err != nil {
		a.OpenMenu()
		a.message = openErrorMessage(filepath.Base(path), err)
		a.addErr(fmt.Errorf("failed to open path chosen by person; path: %v: %w", path, err))
	}
}

// MenuView は rows 行に収まるぶんのメニューを返す。閉じていれば空。
func (a *App) MenuView(rows int) MenuView {
	v := a.menu.view(rows)
	if a.menu.visible() {
		v.Message = a.menuMessage()
	}
	return v
}

// QuitRequested はメニューで「終了する」を選んだかを返す。
func (a *App) QuitRequested() bool {
	return a.quit
}

// config は設定を読む。読めなければ空の設定にして、エラーをログ用に残す。
func (a *App) config() *Config {
	if a.opts.ConfigPath == "" {
		return &Config{}
	}
	c, err := LoadConfig(a.st, a.opts.ConfigPath)
	switch {
	case err == nil:
		a.configErr = ""
	case err.Error() != a.configErr:
		a.configErr = err.Error()
		a.addErr(err)
	}
	return c
}

// updateConfig は設定を書き換えて保存する。失敗したらエラーをログ用に残す（遊ぶのは続けられる）。
func (a *App) updateConfig(update func(c *Config)) {
	if a.opts.ConfigPath == "" {
		return
	}
	if err := UpdateConfig(a.st, a.opts.ConfigPath, update); err != nil {
		a.addErr(err)
	}
}

func (a *App) setROMDir(dir string) {
	a.updateConfig(func(c *Config) { c.ROMDir = dir })
}

// openAction は path の ROM を開く項目の動作。開けなければメニューに理由を出す。
func (a *App) openAction(path string) func() {
	return func() {
		if err := a.Open(path); err != nil {
			a.message = openErrorMessage(filepath.Base(path), err)
			a.addErr(fmt.Errorf("failed to open rom from menu; path: %v: %w", path, err))
		}
	}
}

// mainPage はメニューの最初のページ。ROM を開いていればゲーム中のメニュー、開いていなければ ROM を選ぶ画面になる。
func (a *App) mainPage() *menuPage {
	// 見出しには ROM の名前などが入って長いので、下の階層では短い名前で出す
	return &menuPage{crumb: "メニュー", build: func(p *menuPage) {
		if a.session != nil {
			a.buildGameMenu(p)
		} else {
			a.buildROMSelect(p)
		}
		p.sep()
		p.add("設定...", func() { a.menu.push(a.settingsPage()) })
		p.add("操作方法...", func() { a.menu.push(a.controlsPage()) })
		p.add("終了する", func() { a.quit = true })
	}}
}

// buildGameMenu はゲーム中のメニューの項目（設定から下を除く）を足す。よく使う順に、まとまりごとに区切る。
// ROM を替える項目は「別の ROM を開く...」の中にまとめる（ゲーム中に替えることは少ないので）。
func (a *App) buildGameMenu(p *menuPage) {
	p.title = "メニュー - " + filepath.Base(a.romPath)
	p.add("ゲームに戻る", a.menu.close)
	if a.session.Playing() {
		p.add("自動操作を止める", func() {
			a.session.StopScript()
			a.menu.close()
		})
	}
	p.sep()
	if a.opts.Clock != nil {
		p.add("ステートを保存する", a.saveStateAction)
	}
	p.add("ステートを読み込む...", func() { a.menu.push(a.statesPage()) })
	p.sep()
	p.add("自動操作スクリプトを再生...", func() { a.menu.push(a.scriptsPage()) })
	if a.CanRecord() {
		label := "録画を始める"
		if a.rec != nil {
			label = "録画を止めて保存する"
		}
		p.addKey(label, a.opts.Keys.Record, a.recordAction)
	}
	speed := "等速"
	if a.speed > 1 {
		speed = fmt.Sprintf("%d 倍", a.speed)
	}
	p.addValue("速さ", speed, a.opts.Keys.Speed, a.CycleSpeed)
	if a.canPlugCable() {
		if s := a.Cable(); s == CableUnplugged {
			p.add("通信ケーブルを差す", a.plugCableAction)
		} else {
			p.addValue("通信ケーブルを抜く", s.label(), "", a.unplugCableAction)
		}
	}
	p.sep()
	// 電源の入れ直しは進み具合が消えるので、押し間違えにくい下のほうに置く
	p.add("電源を入れ直す", func() {
		if err := a.PowerCycle(); err != nil {
			a.addErr(fmt.Errorf("failed to power cycle from menu: %w", err))
		}
	})
	p.add("別の ROM を開く...", func() { a.menu.push(a.openOtherPage()) })
}

// buildROMSelect は ROM を開いていないときの、ROM を選ぶ画面の項目（設定から下を除く）を足す。
func (a *App) buildROMSelect(p *menuPage) {
	c := a.config()
	p.title = "game-emulator"
	if len(c.RecentROMs) > 0 {
		// 2 回目以降は Enter 1 回で前回の ROM を開けるように、先頭に置く（カーソルは最初の選べる項目に合う）
		p.add("前回の ROM: "+filepath.Base(c.RecentROMs[0]), a.openAction(c.RecentROMs[0]))
	}
	a.addROMChoices(p, c)
}

// addROMChoices は ROM を選ぶ項目（OS 標準のファイルを選ぶ画面・最近使った ROM・ROM のフォルダ）を足す。
func (a *App) addROMChoices(p *menuPage, c *Config) {
	if a.opts.ROMChooser != nil {
		p.add("ROM を選ぶ...", a.chooseROMAction)
	}
	if len(c.RecentROMs) > 0 {
		p.add("最近使った ROM...", func() { a.menu.push(a.recentPage()) })
	}
	if c.ROMDir != "" {
		dir := c.ROMDir
		p.add("ROM のフォルダ: "+dir, func() { a.menu.push(a.folderPage(dir)) })
	}
}

// openOtherPage はゲーム中に別の ROM を選ぶページ。
func (a *App) openOtherPage() *menuPage {
	return &menuPage{title: "別の ROM を開く", build: func(p *menuPage) {
		a.addROMChoices(p, a.config())
		p.add("戻る", a.menu.back)
	}}
}

// recentPage は最近使った ROM の一覧。
func (a *App) recentPage() *menuPage {
	return &menuPage{title: "最近使った ROM", build: func(p *menuPage) {
		for _, path := range a.config().RecentROMs {
			p.add(filepath.Base(path)+"（"+filepath.Dir(path)+"）", a.openAction(path))
		}
		p.add("戻る", a.menu.back)
	}}
}

// romEntry はフォルダの中の ROM 1 つと、開けるかを確かめた結果。
type romEntry struct {
	name   string
	system machine.System
	err    error // 開けないときの理由
}

// romsIn は dir の中の ROM（登録したハードの拡張子のファイル）を名前の順に返す。開けるかも確かめる。
func (a *App) romsIn(dir string) ([]romEntry, error) {
	entries, err := a.st.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to list roms; dir: %v: %w", dir, err)
	}
	var roms []romEntry
	for _, e := range entries {
		if e.IsDir || !a.catalog.IsROMName(e.Name) {
			continue
		}
		r := romEntry{name: e.Name}
		rom, err := a.st.ReadFile(filepath.Join(dir, e.Name))
		if err != nil {
			r.err = err
		} else {
			r.system, r.err = a.catalog.Check(e.Name, rom)
		}
		roms = append(roms, r)
	}
	return roms, nil
}

// addROMs は roms を項目にする。ハード名を付け、開けない ROM は理由を添えて選べない項目にする。
func (a *App) addROMs(p *menuPage, dir string, roms []romEntry) {
	for _, r := range roms {
		if r.err != nil {
			p.add(r.name+"（開けません: "+romErrorReason(r.err)+"）", nil)
			continue
		}
		p.add("["+strings.ToUpper(string(r.system))+"] "+r.name, a.openAction(filepath.Join(dir, r.name)))
	}
}

// cachedROMs は romsIn の結果を、最初に呼んだときに 1 度だけ作って覚える関数を返す。ページの項目は選ぶたびに
// 作り直すので、そのたびに ROM を全部読み直さないように、ページごとに使う。
func (a *App) cachedROMs(dir string) func() ([]romEntry, error) {
	var (
		roms   []romEntry
		err    error
		loaded bool
	)
	return func() ([]romEntry, error) {
		if !loaded {
			roms, err = a.romsIn(dir)
			loaded = true
		}
		return roms, err
	}
}

// folderPage は dir の中の ROM の一覧。
func (a *App) folderPage(dir string) *menuPage {
	list := a.cachedROMs(dir)
	return &menuPage{title: dir, build: func(p *menuPage) {
		roms, err := list()
		switch {
		case err != nil:
			p.add("フォルダを開けません", nil)
		case len(roms) == 0:
			p.add("ROM がありません", nil)
		default:
			a.addROMs(p, dir, roms)
		}
		p.add("戻る", a.menu.back)
	}}
}

// controlsPage はキーボードとゲームパッドの割り当てを見せるページ。
func (a *App) controlsPage() *menuPage {
	return &menuPage{title: "操作方法", build: func(p *menuPage) {
		if a.opts.Controls != nil {
			for _, line := range a.opts.Controls(a.bindings) {
				p.add(line, nil)
			}
		}
		p.add("戻る", a.menu.back)
	}}
}

// romErrorReason は ROM を開けない理由を、画面に出す文にする。
func romErrorReason(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "ファイルがありません"
	case errors.Is(err, fs.ErrPermission):
		return "読む権限がありません"
	case errors.Is(err, ErrFileLocked):
		return "ほかの game-emulator で開いています"
	case IsUnknownROM(err):
		return "どのハードの ROM か分かりません"
	default:
		return "対応していない形式です"
	}
}

// openErrorMessage はファイルやフォルダを開けなかったときに、メニューに出す知らせを作る。
func openErrorMessage(name string, err error) string {
	if errors.Is(err, errNoROMInFolder) {
		return name + " に ROM がありません"
	}
	return name + " を開けません: " + romErrorReason(err)
}
