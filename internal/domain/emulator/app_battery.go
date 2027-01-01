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

// batteryExt は電池付き RAM のファイル（ROM と同じフォルダの ROM名.sav）の拡張子。
const batteryExt = ".sav"

// batteryBackupExt は、ステートを読み込む前に .sav を控えるファイル（ROM名-日時.sav.bak）の拡張子。
const batteryBackupExt = ".sav.bak"

// BatterySaveInterval は電池付き RAM が書き換わってから .sav に書くまでの間隔。
const BatterySaveInterval = 3 * time.Second

// batteryFile は開いている ROM の電池付き RAM と、それを書く .sav。
type batteryFile struct {
	m    machine.Battery // nil なら電池付き RAM が無い（.sav を読み書きしない）
	path string          // .sav のパス
	// writable は .sav に書いてよいか。.sav を読めなかった（壊れている・大きさが違う）ときは、中身を消さないように書かない
	writable bool
	// pending は前に .sav へ書けなかったか。ハードの書き換わった印は写したときに消えるので、書けなかったことはこちらで覚える
	pending  bool
	lastSave time.Time // 最後に .sav を確かめた時刻。ゼロなら数え始めていない
}

// BatteryPath は romPath の ROM の電池付き RAM のファイル（ROM と同じフォルダの ROM名.sav）のパスを返す。
func BatteryPath(romPath string) string {
	return strings.TrimSuffix(romPath, filepath.Ext(romPath)) + batteryExt
}

// lockBattery は、romPath の ROM を s で動かすあいだ .sav を守るロックを返す。電池付き RAM が無ければ nil。
// いま開いている ROM と同じ .sav なら、かけてあるロックをそのまま返す。ほかの game-emulator が使っていれば ErrFileLocked を返す。
// 開けないときに前のゲームをそのまま続けられるように、switchSession で前のゲームを片付けるより先に呼ぶ。
// 書けないフォルダやロックの使えないファイルシステムでは、ロックせずに遊べるように、エラーをログ用に残して nil を返す。
func (a *App) lockBattery(romPath string, s *Session) (FileLock, error) {
	if b, ok := s.Machine().(machine.Battery); !ok || !b.HasBattery() {
		return nil, nil
	}
	path := BatteryPath(romPath)
	if a.batteryLock != nil && a.batteryLock.Holds(path) {
		return a.batteryLock, nil
	}
	lock, err := a.st.LockFile(path)
	if errors.Is(err, ErrFileLocked) {
		return nil, fmt.Errorf("failed to lock battery file, close the other one or copy the rom to another folder; path: %v: %w", path, err)
	}
	if err != nil {
		a.addErr(fmt.Errorf("failed to lock battery file, it is not protected from another game-emulator; path: %v: %w", path, err))
		return nil, nil
	}
	return lock, nil
}

// setBatteryLock は .sav のロックを lock に替え、前のロックを外す。前の .sav に書き終えてから呼ぶ。
func (a *App) setBatteryLock(lock FileLock) {
	old := a.batteryLock
	a.batteryLock = lock
	if old == nil || old == lock {
		return
	}
	if err := old.Unlock(); err != nil {
		a.addErr(fmt.Errorf("failed to unlock battery file: %w", err))
	}
}

// switchSession は開いている ROM と Session を替える。前の Session の電池付き RAM を .sav に書いてから、新しい Session の
// 電池付き RAM を .sav から戻す（ROM を開いたとき・電源を入れ直したとき）。再生していた自動操作スクリプトは止め、その記録も消す。
// 別の ROM に替えるときは、録画していれば止めて保存する。
// lock は新しい .sav を守るロック（lockBattery）。前の .sav のロックは、書き終えてから外す。
func (a *App) switchSession(romPath string, rom []byte, s *Session, lock FileLock) {
	// ROM を選ぶ画面を出したまま別の方法で始めたゲームが、あとで選んだ ROM に替わらないようにする
	a.cancelChoosing()
	a.unplugCable()
	a.flushBatteryOrLog()
	a.setBatteryLock(lock)
	if romPath != a.romPath {
		// 別の ROM に替えるときは、そこまでの録画を保存する（電源の入れ直しでは続ける）
		a.stopRecording()
		a.stopAlwaysSegment()
		a.alwaysFailed = false
	}
	if a.session != nil {
		// 前のハードで再生していた自動操作スクリプトを止める（Lua のスクリプトはここで後片付けする）
		a.session.StopScript()
	}
	// 終わった理由は新しい Session では空になるので、記録もそろえて消す
	a.scriptLogs = nil
	a.romPath, a.rom, a.session = romPath, rom, s
	a.remotePausedAt = time.Time{}
	// 外から押したままのボタンと前の画面は、新しく電源を入れたゲームには持ち込まない
	a.remote.reset()
	a.battery = batteryFile{}
	b, ok := s.Machine().(machine.Battery)
	if !ok || !b.HasBattery() {
		return
	}
	a.battery = batteryFile{m: b, path: BatteryPath(romPath), writable: true}
	data, err := a.st.ReadFile(a.battery.path)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err == nil {
		err = b.LoadBatteryRAM(data)
	}
	if err != nil {
		a.battery.writable = false
		a.addErr(fmt.Errorf("failed to load battery file, it is not overwritten; path: %v: %w", a.battery.path, err))
	}
}

// batteryActive は開いている ROM の電池付き RAM を .sav に書いているかを返す。
func (a *App) batteryActive() bool {
	return a.battery.m != nil && a.battery.writable
}

// flushBattery は電池付き RAM が書き換わっていれば（前に書けなかったときも）.sav に書く。
func (a *App) flushBattery() error {
	if !a.batteryActive() || (!a.battery.m.BatteryDirty() && !a.battery.pending) {
		return nil
	}
	if err := a.st.WriteFile(a.battery.path, a.battery.m.BatteryRAM()); err != nil {
		a.battery.pending = true
		return fmt.Errorf("failed to write battery file; path: %v: %w", a.battery.path, err)
	}
	a.battery.pending = false
	return nil
}

// flushBatteryOrLog は flushBattery の失敗をログ用に残す。
func (a *App) flushBatteryOrLog() {
	if err := a.flushBattery(); err != nil {
		a.addErr(err)
	}
}

// SaveBattery は、前に確かめてから BatterySaveInterval 経ったら、書き換わった電池付き RAM を .sav に書く。
// インフラ層が毎ティック呼ぶ。時計が無ければ何もしない（閉じるときの Close だけで書く）。
func (a *App) SaveBattery() {
	if !a.batteryActive() || a.opts.Clock == nil {
		return
	}
	now := a.opts.Clock.Now()
	if a.battery.lastSave.IsZero() {
		a.battery.lastSave = now
		return
	}
	if now.Sub(a.battery.lastSave) < BatterySaveInterval {
		return
	}
	a.battery.lastSave = now
	a.flushBatteryOrLog()
}

// Close は終わるとき（ウィンドウを閉じた・メニューで終了した）に呼ぶ。書き換わった電池付き RAM を .sav に書いてロックを外し、録画していれば止めて、
// 保存している動画がすべて保存し終えるまで待つ。
// 外からの操作（Remote）も、これからは断る。何度呼んでもよい（書き換わっていなければ何もしない）。
func (a *App) Close() {
	a.remote.close()
	a.unplugCable()
	a.flushBatteryOrLog()
	if !a.battery.pending {
		// 書けなかったときは、次の Close で書き直すかもしれないので外さない（外さなくても、プロセスが終われば OS が外す）
		a.setBatteryLock(nil)
	}
	a.stopRecording()
	a.stopAlwaysSegment()
	a.closeChooser()
	a.waitRecordings()
}

// errNoBattery は電池付き RAM を持たない ROM に .sav を読ませようとしたときのエラー。
var errNoBattery = errors.New("rom has no battery RAM")

// LoadBattery は s のハードの電池付き RAM を data（.sav の中身）にする。画面なし（headless の -load-battery-sav）で使う。
// ハードか ROM が電池付き RAM を持たなければ、エラーを返す。
func LoadBattery(s *Session, data []byte) error {
	b, ok := s.Machine().(machine.Battery)
	if !ok || !b.HasBattery() {
		return fmt.Errorf("failed to load battery RAM, rom has no battery RAM: %w", errNoBattery)
	}
	if err := b.LoadBatteryRAM(data); err != nil {
		return fmt.Errorf("failed to load battery RAM: %w", err)
	}
	return nil
}

// errBatteryBackup は .sav の控えを作れないときのエラー。
var errBatteryBackup = errors.New("battery file cannot be backed up")

// backupBattery は .sav があれば、ROM と同じフォルダの ROM名-日時.sav.bak に写す（ステートを読み込んで電池付き RAM が
// 替わったあと、それを .sav に書く前）。電池付き RAM が無いか、.sav がまだ無ければ何もしない。
func (a *App) backupBattery() error {
	if !a.batteryActive() {
		return nil
	}
	data, err := a.st.ReadFile(a.battery.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("failed to read battery file for backup: %w: %w", errBatteryBackup, err)
	}
	if a.opts.Clock == nil {
		return fmt.Errorf("failed to back up battery file, no clock to name it; path: %v: %w", a.battery.path, errBatteryBackup)
	}
	path, err := a.newDatedPath(batteryBackupExt)
	if err != nil {
		return fmt.Errorf("failed to name battery backup: %w: %w", errBatteryBackup, err)
	}
	if err := a.st.WriteFile(path, data); err != nil {
		return fmt.Errorf("failed to write battery backup; path: %v: %w: %w", path, errBatteryBackup, err)
	}
	return nil
}
