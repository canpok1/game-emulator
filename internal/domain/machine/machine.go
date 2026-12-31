// Package machine は、ハード（NES・GB など）に共通の interface と入出力の型を持つ。
//
// 各ハード（internal/domain/nes など）はこの interface を満たし、エミュレータの機能
// （internal/domain/emulator）はこの interface だけを通してハードを使う
// （docs/development/architecture.md）。
package machine

import (
	"errors"
	"image"
	"io"
	"time"
)

// System はハードの種類を表す名前。ステートのファイルの system にも使う。
type System string

// 対応するハード。
const (
	SystemNES System = "nes"
	SystemGB  System = "gb"
	SystemGBA System = "gba"
)

// Machine は電源が入った1台のハード。ROM を替えるときも電源を入れ直すときも、
// Factory.New で作り直す。
type Machine interface {
	// RunFrame は入力を1フレームぶん受け取り、画面を1枚出し終えるまで進める。
	// 通信の相手（Linker）を待つときは、フレームの途中で返る（Output.Waiting）。次の RunFrame はその続きを進める。
	// 返す Output の中身は次の RunFrame で上書きされる。
	RunFrame(in Input) Output
	// Info はハードの情報を返す。
	Info() Info
	// SaveState はいまの状態を JSON にする。外側の version・system・rom_sha256 は
	// エミュレータの機能が付けるので、ここには含めない。
	SaveState() ([]byte, error)
	// LoadState は SaveState が作った JSON から状態を戻す。失敗したときは状態を変えない。
	LoadState(data []byte) error
}

// ErrStateForAnotherROM は、ステートが別の ROM のものだったときのエラー。ハードとエミュレータの機能が使う。
var ErrStateForAnotherROM = errors.New("state is for another ROM")

// ErrStateTooOld は、ステートがもう読まない古い版の形式だったときのエラー。ハードが使う。
var ErrStateTooOld = errors.New("state is in an old format")

// Factory は ROM からハードを作る。ハードごとに1つあり、cmd/ が登録する。
type Factory interface {
	// System はこの Factory が作るハードの種類を返す。
	System() System
	// Extensions はこのハードの ROM のファイルの拡張子（「.nes」のように点から、小文字）を返す。
	// フォルダの中から ROM を探すときに使う（Detect は中身だけで判定することがあるので、読む前に絞るため）。
	Extensions() []string
	// Detect は ROM がこのハードのものかを、ファイル名（拡張子）と中身から判定する。
	Detect(name string, rom []byte) bool
	// New は ROM の中身から電源を入れた直後のハードを作る。対応していない ROM ならエラーを返す。
	New(rom []byte, opts Options) (Machine, error)
}

// Options は出力側の都合で決まる、ハードを作るときの設定。
type Options struct {
	// SampleRate は Output.Audio のサンプルレート（Hz）。
	SampleRate int
	// Now はいまの時刻を返す。カートリッジの時計（GB の MBC3）が、電池付き RAM を戻すときに電源を切っていたあいだを進めるのに使う。
	// nil なら進めない（headless で毎回同じ結果にするため）。
	Now func() time.Time
}

// Info はハードの情報。
type Info struct {
	// System はハードの種類。
	System System
	// FPS は実機の1秒あたりのフレーム数。
	FPS float64
	// Visible は、Output.Frame のうちウィンドウに出す（残す）範囲。座標は Frame と同じ。空なら Frame の全体を出す。
	// テレビで映らないことが多く、ゲームが隠すこともある端を出さないために使う（NES は左右 8 ドットずつと上下 8 ラインずつを出さない）。
	Visible image.Rectangle
}

// Input は1フレームぶんの入力。フレームの頭で1回受け取る。
type Input struct {
	// Pads はコントローラごとの押されているボタン。Pads[0] が1P。
	Pads [4]Buttons
	// SkipFrame は、このフレームの画面を使わないか（倍速で、次のフレームが先に画面に出るときなど）。
	// true なら、ハードは色の計算を省いて Output.Frame を nil にしてよい（前に返した Frame の画素も変わることがある）。
	// 画面のほか（ゲームの進み方・音・ステート）は、false のときと同じにする。
	SkipFrame bool
}

// Output は1フレームぶんの出力。
type Output struct {
	// Frame は画面。各ハードが自分のパレットを RGBA に直して入れる。大きさはハードと画面モードで決まる。
	// Input.SkipFrame が true のときは nil のことがある。
	Frame *image.RGBA
	// Waiting が true なら、通信の相手（Linker）を待っていて、まだフレームを終えていない。Frame と Audio は nil。
	// 次の RunFrame は、このフレームの続きから進める。
	Waiting bool
	// Audio はこのフレームのぶんの音。Options.SampleRate のサンプルレートで並ぶ。
	Audio []StereoSample
}

// StereoSample は音の1サンプル。値は -1.0〜1.0。モノラルのハードは左右に同じ値を入れる。
type StereoSample struct {
	L, R float32
}

// Button は論理ボタン。ハードに無いボタンは無視される。
type Button uint16

// 論理ボタン。どのハードでも同じ名前で扱う。
const (
	ButtonUp Button = 1 << iota
	ButtonDown
	ButtonLeft
	ButtonRight
	ButtonA
	ButtonB
	ButtonX
	ButtonY
	ButtonL
	ButtonR
	ButtonStart
	ButtonSelect
)

// Buttons は押されているボタンの組。Button の OR で作る。
type Buttons uint16

// Has は b が押されているかを返す。
func (bs Buttons) Has(b Button) bool {
	return uint16(bs)&uint16(b) != 0
}

// With は b を押した組を返す。
func (bs Buttons) With(b Button) Buttons {
	return bs | Buttons(b)
}

// 以下は全ハードに必須ではない機能。型アサーションで使う。

// Tracer は実行ログを書き出せるハード。デバッグ用で、テストと headless で使う。
type Tracer interface {
	// SetTrace は実行ログの書き出し先と、書くものを決める。w が nil なら止める。
	// 書き出しに失敗したら、ハードは実行ログを止めてエミュレーションを続ける（失敗は書き出し先を閉じる側で分かるようにする）。
	SetTrace(w io.Writer, opts TraceOptions)
}

// TraceOptions は実行ログに書くもの。
type TraceOptions struct {
	// Instructions が true なら、CPU の命令ごとに 1 行を書く（形はハードごと。NES は nestest.log の形）
	Instructions bool
	// MemoryAccess は、CPU が読み書きしたら 1 回 1 行を書くアドレス（CPU から見たアドレス）の範囲。
	// 行には読み書きした瞬間の時刻の位置（NES なら PPU のドットとライン）を付ける。DMA の読み書きは書かない
	MemoryAccess []AddressRange
}

// AddressRange は First から Last まで（両端を含む）のアドレスの範囲。
type AddressRange struct {
	First, Last uint32
}

// Contains は addr が範囲に入るか。
func (r AddressRange) Contains(addr uint32) bool {
	return addr >= r.First && addr <= r.Last
}

// MemoryReader は CPU から見たメモリを読めるハード。テストと headless で使い、MCP には出さない。
type MemoryReader interface {
	// ReadMemory は CPU のアドレス addr の値を、読み出しの副作用なしで返す。
	ReadMemory(addr uint32) byte
}

// Battery はカートリッジの電池付き RAM を持つハード。
type Battery interface {
	// HasBattery は ROM が電池付き RAM を持つかを返す。
	HasBattery() bool
	// BatteryRAM は電池付き RAM の中身の写しを返し、書き換わった印（BatteryDirty）を消す。
	BatteryRAM() []byte
	// LoadBatteryRAM は電池付き RAM の中身を戻す。大きさが合わなければエラーを返す。
	LoadBatteryRAM(data []byte) error
	// BatteryDirty は最後に BatteryRAM を呼んでから、電池付き RAM が書き換わったかを返す。
	BatteryDirty() bool
}

// Linker は通信ケーブルを差せるハード。
type Linker interface {
	// SetLink は通信ケーブルを差す。nil なら抜く。2 台のハードは、差した瞬間を時刻 0 として、互いの時刻をそろえて進む。
	// 相手がまだそこまで進んでいなければ、RunFrame は Output.Waiting を true にして途中で返る。
	// 相手とのやり取りに失敗したときは、ハードは自分でケーブルを抜いて（相手がいないものとして）進み続ける。
	SetLink(l Link)
	// Linked は通信ケーブルを差しているかを返す（ハードが自分で抜いたら false になる）。
	Linked() bool
}

// Link は通信ケーブル。相手のハードとメッセージをやり取りする。中身の形はハードが決める。
type Link interface {
	// Send はメッセージを相手に送る。相手が受け取るのを待たない。
	Send(msg []byte) error
	// Receive は相手からの次のメッセージを受け取る。まだ届いていなければ ok を false にして返す（短いあいだ待ってもよい）。
	Receive() (msg []byte, ok bool, err error)
	// Second は、2 台のうち 2 台目かを返す。片方だけが true になる。2 台で役を分けたいときに使う。
	Second() bool
}
