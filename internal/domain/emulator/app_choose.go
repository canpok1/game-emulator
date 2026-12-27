package emulator

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"time"
)

// ROMChooser は OS 標準のファイルを選ぶ画面で ROM を選ばせる（ポート）。インフラ層が実装する（internal/infra/dialog）。
type ROMChooser interface {
	// ChooseROM は dir を開いた状態で選ぶ画面を出し、人が選ぶまで待って、選んだファイルのパスを返す。
	// exts は選べるファイルの拡張子（「.nes」のように点から）。ctx が終わったら画面を閉じる。
	// 選ばずに閉じたら ErrChooseCanceled、この環境で画面を出せなければ ErrChooserUnavailable を包んで返す。
	ChooseROM(ctx context.Context, dir string, exts []string) (string, error)
}

var (
	// ErrChooseCanceled は、ファイルを選ぶ画面で何も選ばずに閉じたときのエラー。
	ErrChooseCanceled = errors.New("file selection canceled")
	// ErrChooserUnavailable は、ファイルを選ぶ画面を出すためのもの（Linux の zenity など）が無いときのエラー。
	ErrChooserUnavailable = errors.New("file chooser is not available")
)

// choosing は、出しているファイルを選ぶ画面。
type choosing struct {
	cancel context.CancelFunc
	result chan chosenROM // 選び終えたら 1 つだけ入る（受け取らなくても送る側が止まらないよう、容量は 1）
}

// chosenROM はファイルを選ぶ画面の結果。
type chosenROM struct {
	path string
	err  error
}

// chooseROMAction は OS 標準のファイルを選ぶ画面を出す。人が選ぶのを待つあいだもウィンドウが固まらないように、別の goroutine で待ち、
// 結果は CollectChosenROM で受け取る。出しているあいだは人の操作を受け付けない（ChoosingROM）ので、
// メニューからもう一度呼ばれて 2 つ目が出ることはない。
func (a *App) chooseROMAction() {
	a.message = ""
	ctx, cancel := context.WithCancel(context.Background())
	c := &choosing{cancel: cancel, result: make(chan chosenROM, 1)}
	a.choosing = c
	chooser, dir, exts := a.opts.ROMChooser, a.chooseStart(), a.catalog.Extensions()
	go func() {
		path, err := chooser.ChooseROM(ctx, dir, exts)
		c.result <- chosenROM{path: path, err: err}
	}()
}

// CollectChosenROM は、ファイルを選ぶ画面で ROM を選び終えていれば、それを開く。開けなければメニューに理由を出す。
// インフラ層が毎ティック、Session の変化を見る前に呼ぶ（ROM を開くと Session が替わるため）。
func (a *App) CollectChosenROM() {
	if a.choosing == nil {
		return
	}
	var r chosenROM
	select {
	case r = <-a.choosing.result:
	default:
		return
	}
	a.cancelChoosing() // 画面はもう閉じている。ctx を片付けて、次の画面を出せるようにする
	a.message = ""
	switch {
	case r.err == nil:
		a.openByPerson(r.path)
	case errors.Is(r.err, ErrChooseCanceled):
	case errors.Is(r.err, ErrChooserUnavailable):
		a.message = "zenity を入れて起動し直すと選べます"
		a.addErr(fmt.Errorf("failed to take chosen rom: %w", r.err))
	default:
		a.message = "ROM を選ぶ画面を開けませんでした"
		a.addErr(fmt.Errorf("failed to take chosen rom: %w", r.err))
	}
}

// cancelChoosing は、ファイルを選ぶ画面を出していれば閉じ、結果も受け取らないようにする。閉じ終わるのは待たない。
func (a *App) cancelChoosing() {
	if a.choosing != nil {
		a.choosing.cancel()
		a.choosing = nil
	}
}

// ChoosingROM は、ファイルを選ぶ画面を出しているかを返す。出しているあいだは、そちらを閉じるまで人の操作（メニュー・
// ショートカットキー・ドラッグ&ドロップ）を受け付けない。例外は、選ぶのをやめる MenuKeyBack（Press）と、
// アプリを終えること。選ぶ画面がほかのウィンドウに隠れたり応答しなくなったりしても、操作できないままにならないようにする。
// AI（MCP）の操作は止めない。AI が ROM を開いたら、選ぶ画面は閉じる（switchSession）。
func (a *App) ChoosingROM() bool {
	return a.choosing != nil
}

// menuMessage はメニューの下に出す知らせを返す。ファイルを選ぶ画面を出しているあいだは、操作を受け付けない理由と閉じ方を出し続ける
// （録画の保存が終わったなどの、ほかの知らせに替わらないように）。
func (a *App) menuMessage() string {
	if a.choosing == nil {
		return a.message
	}
	if a.opts.Keys.CloseChooser == "" {
		return "ROM を選んでいます"
	}
	return "ROM を選んでいます（やめるには " + a.opts.Keys.CloseChooser + "）"
}

// closeChooserTimeout は、アプリを終えるときに、ファイルを選ぶ画面が閉じるのを待つ長さの上限。
const closeChooserTimeout = time.Second

// closeChooser は、ファイルを選ぶ画面を出していれば閉じ、閉じ終わるまで待つ（アプリを終えるとき）。
// 画面は別のプロセスのことがあり、待たずに終わると画面だけが残るため。閉じないときは closeChooserTimeout であきらめる。
func (a *App) closeChooser() {
	c := a.choosing
	if c == nil {
		return
	}
	a.cancelChoosing()
	select {
	case <-c.result:
	case <-time.After(closeChooserTimeout):
	}
}

// chooseStart はファイルを選ぶ画面で最初に開くフォルダ。開いている ROM・ROM のフォルダ・前回の ROM の順に見て、
// 今もあるフォルダを使う。どれも無ければホームにする。
func (a *App) chooseStart() string {
	c := a.config()
	var dirs []string
	if a.romPath != "" {
		dirs = append(dirs, filepath.Dir(a.romPath))
	}
	if c.ROMDir != "" {
		dirs = append(dirs, c.ROMDir)
	}
	if len(c.RecentROMs) > 0 {
		dirs = append(dirs, filepath.Dir(c.RecentROMs[0]))
	}
	for _, dir := range dirs {
		if isDir, err := a.st.IsDir(dir); err == nil && isDir {
			return dir
		}
	}
	return a.opts.HomeDir
}
