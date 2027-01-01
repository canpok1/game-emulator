package emulator

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// stateExt はステートのファイルの拡張子。
const stateExt = ".state"

// stateTimeLayout はステートのファイル名に付ける日時の形（ROM名-20261211-120304.state）。名前の順が日時の順になる。
const stateTimeLayout = "20060102-150405"

// statePrefix は romPath の ROM のステートのファイル名の、日時の前まで（ROM名-）。
func statePrefix(romPath string) string {
	base := filepath.Base(romPath)
	return strings.TrimSuffix(base, filepath.Ext(base)) + "-"
}

// SaveState はいまの状態を、ROM と同じフォルダの「ROM名-日時.state」に保存し、そのパスを返す。
// 同じ名前のファイルがあれば「ROM名-日時-2.state」のように番号を付けて、上書きしない。
// ROM を開いていないか、時計が無ければ何もしない（空のパスを返す）。
func (a *App) SaveState() (string, error) {
	if a.session == nil || a.opts.Clock == nil {
		return "", nil
	}
	if a.Cable() == CableConnected {
		return "", fmt.Errorf("failed to save state from app: %w", errStateLinked)
	}
	a.finishFrame()
	data, err := a.session.SaveState()
	if err != nil {
		return "", fmt.Errorf("failed to save state from app: %w", err)
	}
	path, err := a.newDatedPath(stateExt)
	if err != nil {
		return "", err
	}
	if err := a.st.WriteFile(path, data); err != nil {
		return "", fmt.Errorf("failed to write state file; path: %v: %w", path, err)
	}
	return path, nil
}

// finishFrame は、通信の相手を待って途中で返ったフレームが残っていれば、終わりまで進める（ステートはフレームの合間のものだけを扱うため）。
// 通信ケーブルを抜いたあとに呼ぶ（相手がいないので、待たずに終わる）。
func (a *App) finishFrame() {
	if a.session.waiting {
		a.Step(0)
	}
}

// maxDatedNumber は同じ日時のファイルに付ける番号の上限。
const maxDatedNumber = 100

// errDatedNameTaken は同じ日時のファイルが多すぎて、ファイル名を決められないときのエラー。
var errDatedNameTaken = errors.New("too many files of same time")

// newDatedPath は ROM と同じフォルダの、まだ無いファイルのパス（ROM名-日時<ext>、あれば ROM名-日時-番号<ext>）を返す。
// ステートと .sav の控えに使う。ファイルがあるかを確かめられないとき（権限が無い・名前が長すぎるなど）は、
// 上書きしないようにエラーを返す。
func (a *App) newDatedPath(ext string) (string, error) {
	return a.newDatedPathIn(filepath.Dir(a.romPath), ext)
}

// newDatedPathIn は newDatedPath と同じ名前の付け方で、dir の中のまだ無いファイルのパスを返す（常時録画の区切りに使う）。
// 撮っている途中や保存している途中の動画のパスも避ける（動画は保存し終えたときに初めてファイルになるため、同じ秒に
// 次の動画を始めると、同じ名前になって後から保存したほうが上書きしてしまう）。
func (a *App) newDatedPathIn(dir, ext string) (string, error) {
	base := filepath.Join(dir, statePrefix(a.romPath)+a.opts.Clock.Now().Format(stateTimeLayout))
	for n := 1; n <= maxDatedNumber; n++ {
		path := base + ext
		if n > 1 {
			path = base + "-" + strconv.Itoa(n) + ext
		}
		if a.videoPathInUse(path) {
			continue
		}
		_, err := a.st.IsDir(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return path, nil
		case err != nil:
			return "", fmt.Errorf("failed to check file; path: %v: %w", path, err)
		}
	}
	return "", fmt.Errorf("failed to name file; base: %v, ext: %v: %w", base, ext, errDatedNameTaken)
}

// LoadState は path のステートを読み込み、再生中の自動操作スクリプトを止め、メニューを閉じてゲームを進める。失敗したときは状態を変えない。ROM を開いていなければ何もしない。
func (a *App) LoadState(path string) error {
	if a.session == nil {
		return nil
	}
	if a.Cable() == CableConnected {
		return fmt.Errorf("failed to load state from app; path: %v: %w", path, errStateLinked)
	}
	data, err := a.st.ReadFile(path)
	if err != nil {
		return fmt.Errorf("failed to read state file; path: %v: %w", path, err)
	}
	a.finishFrame()
	// 電池付き RAM もステートの中身に変わる。いまの電池付き RAM を .sav に書いてから読み込み、読み込めたら
	// .sav の控えを作る（ステートが壊れていて読み込めなかったときに、控えを作らないように）。控えを作れなければ元に戻す
	if err := a.flushBattery(); err != nil {
		return fmt.Errorf("failed to load state, battery file is not saved; path: %v: %w: %w", path, errBatteryBackup, err)
	}
	var before []byte
	if a.batteryActive() {
		if before, err = a.session.SaveState(); err != nil {
			return fmt.Errorf("failed to keep state before loading; path: %v: %w", path, err)
		}
	}
	if err := a.session.LoadState(data); err != nil {
		return fmt.Errorf("failed to load state from app; path: %v: %w", path, err)
	}
	if err := a.backupBattery(); err != nil {
		if rerr := a.session.LoadState(before); rerr != nil {
			err = errors.Join(err, fmt.Errorf("failed to restore state: %w", rerr))
		}
		return fmt.Errorf("failed to load state, battery file is not backed up; path: %v: %w", path, err)
	}
	// 再生中の自動操作スクリプトと、外から押したままのボタン・前の画面は、読み込んだ状態には合わないので止める（電源を入れ直したときと同じ）
	a.session.StopScript()
	a.remote.reset()
	a.remotePausedAt = time.Time{}
	a.menu.close()
	return nil
}

// states は開いている ROM と同じフォルダにある、拡張子が .state（大文字・小文字は問わない）のファイル名を返す。
// 先にその ROM の名前で保存したもの（ROM名-日時.state）を新しい順に、そのあとに残り（手で名前を付けたものや、
// 別の ROM のもの）を名前の順（Storage.ReadDir が返す順）に並べる。別の ROM のステートは、読み込もうとしたときに理由を出して断る。
func (a *App) states() ([]string, error) {
	entries, err := a.st.ReadDir(filepath.Dir(a.romPath))
	if err != nil {
		return nil, fmt.Errorf("failed to list states: %w", err)
	}
	prefix := statePrefix(a.romPath)
	type stateName struct {
		name string
		at   time.Time
		n    int
	}
	var dated []stateName // ROM名-日時.state
	var others []string   // ReadDir が名前の順に返すので、並べ替えずに名前の順になる
	for _, e := range entries {
		if e.IsDir || !strings.EqualFold(filepath.Ext(e.Name), stateExt) {
			continue
		}
		if at, n, ok := parseStateName(e.Name, prefix); ok {
			dated = append(dated, stateName{name: e.Name, at: at, n: n})
		} else {
			others = append(others, e.Name)
		}
	}
	// 日時が新しい順、同じ日時なら番号の大きい（後で保存した）順
	slices.SortFunc(dated, func(x, y stateName) int {
		if c := y.at.Compare(x.at); c != 0 {
			return c
		}
		return y.n - x.n
	})
	names := make([]string, 0, len(dated)+len(others))
	for _, d := range dated {
		names = append(names, d.name)
	}
	return append(names, others...), nil
}

// parseStateName は name が prefix（ROM名-）で始まるステートのファイル名（ROM名-日時.state か ROM名-日時-番号.state）なら、
// その日時と番号（無ければ 1）を返す。「a.nes」のステートを探すときに「a-b.nes」のステート（a-b-日時.state）を拾わないように、
// 日時の形まで確かめる。
func parseStateName(name, prefix string) (at time.Time, n int, ok bool) {
	rest, ok := strings.CutPrefix(name, prefix)
	if !ok {
		return time.Time{}, 0, false
	}
	ext := filepath.Ext(rest)
	if !strings.EqualFold(ext, stateExt) {
		return time.Time{}, 0, false
	}
	rest = strings.TrimSuffix(rest, ext)
	if len(rest) < len(stateTimeLayout) {
		return time.Time{}, 0, false
	}
	at, err := time.Parse(stateTimeLayout, rest[:len(stateTimeLayout)])
	if err != nil {
		return time.Time{}, 0, false
	}
	tail := rest[len(stateTimeLayout):]
	if tail == "" {
		return at, 1, true
	}
	num, hasNum := strings.CutPrefix(tail, "-")
	n, err = strconv.Atoi(num)
	if !hasNum || err != nil || n < 2 {
		return time.Time{}, 0, false
	}
	return at, n, true
}

// saveStateAction は「ステートを保存する」の動作。メニューは開いたまま、保存したファイル名か失敗の理由を出す。
func (a *App) saveStateAction() {
	path, err := a.SaveState()
	if err != nil {
		a.message = "ステートを保存できません: " + fileErrorReason(err)
		a.addErr(err)
		return
	}
	a.message = "ステートを保存しました: " + filepath.Base(path)
}

// statesPage は ROM と同じフォルダのステートの一覧（states の順）。選ぶと読み込むかを確かめる。
func (a *App) statesPage() *menuPage {
	return &menuPage{title: "ステートを読み込む", build: func(p *menuPage) {
		names, err := a.states()
		switch {
		case err != nil:
			p.add("フォルダを開けません", nil)
			a.addErr(err)
		case len(names) == 0:
			p.add("ステートがありません", nil)
		}
		dir := filepath.Dir(a.romPath)
		for _, name := range names {
			path := filepath.Join(dir, name)
			p.add(name, func() { a.menu.push(a.confirmLoadPage(path)) })
		}
		p.add("戻る", a.menu.back)
	}}
}

// confirmLoadPage は path のステートを読み込むかを確かめるページ。読み込むと、いまの進み具合は消える。
func (a *App) confirmLoadPage(path string) *menuPage {
	return &menuPage{title: "読み込みますか: " + filepath.Base(path), build: func(p *menuPage) {
		if a.batteryActive() {
			p.add("いまの進み具合は消えます（.sav は控えを作ります）", nil)
		} else {
			p.add("いまの進み具合は消えます", nil)
		}
		p.add("読み込む", func() {
			if err := a.LoadState(path); err != nil {
				a.message = filepath.Base(path) + " を読み込めません: " + stateErrorReason(err)
				a.addErr(err)
			}
		})
		p.add("やめる", a.menu.back)
	}}
}

// stateErrorReason はステートを読み込めない理由を、画面に出す文にする。
func stateErrorReason(err error) string {
	switch {
	case errors.Is(err, errStateLinked):
		return fileErrorReason(err)
	case errors.Is(err, errBatteryBackup):
		return ".sav の控えを作れません"
	case errors.Is(err, machine.ErrStateForAnotherROM), errors.Is(err, errStateForAnotherSystem):
		return "別の ROM のステートです"
	case errors.Is(err, errStateVersion):
		return "新しい版のプログラムで保存したステートです"
	case errors.Is(err, machine.ErrStateTooOld):
		return "古い版のプログラムで保存したステートで、もう読めません"
	case errors.Is(err, fs.ErrNotExist), errors.Is(err, fs.ErrPermission):
		return fileErrorReason(err)
	default:
		return "ステートのファイルではないか、壊れています"
	}
}

// fileErrorReason はファイルを読み書きできない理由を、画面に出す文にする。
func fileErrorReason(err error) string {
	switch {
	case errors.Is(err, errStateLinked):
		return "通信ケーブルを抜いてください"
	case errors.Is(err, fs.ErrNotExist):
		return "ファイルがありません"
	case errors.Is(err, fs.ErrPermission):
		return "権限がありません"
	default:
		return "読み書きに失敗しました"
	}
}
