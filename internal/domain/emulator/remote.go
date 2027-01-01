package emulator

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// RemoteActiveDuration は、最後に頼まれてからこの長さのあいだ、外から操作されている（Remote.Active）とみなす長さ。
const RemoteActiveDuration = 30 * time.Second

// remoteTimeout はゲームループに頼んだことが終わるのを待つ長さ。ゲームループが止まっているときに待ち続けないため。
const remoteTimeout = 10 * time.Second

// MaxPressDuration は Remote.Press で一度に押せる長さの上限。
const MaxPressDuration = 10 * time.Second

// ThoughtDuration は Remote.SetThought で覚えた考えを出しておく長さ。AI がほかの操作を続けていても、出してからこの長さが過ぎたら出さない
// （AI が考えを渡さずに操作を続けたときに、古い考えを出しっぱなしにしないため）。
const ThoughtDuration = 30 * time.Second

// MaxThoughtRunes は Remote.SetThought で覚える考えの長さ（文字数）の上限。超えたぶんは切って「…」を付ける。
const MaxThoughtRunes = 200

// 外から文字列で渡す自動操作スクリプト（Remote.PlayScriptText）の長さの上限。
const (
	// MaxScriptTextLines は文字列のスクリプトの行数（コメントと空行も数える）の上限。
	MaxScriptTextLines = 1000
	// MaxScriptTextBytes は文字列のスクリプトの大きさ（バイト数）の上限。読む前に確かめ、大きすぎる文字列を読まないため。
	MaxScriptTextBytes = 100 * 1024
	// MaxScriptTextDuration は文字列のスクリプトを再生する長さの上限。
	MaxScriptTextDuration = 600 * time.Second
	// maxScriptWait は Remote.WaitScript が待つ長さの上限。ファイルのスクリプトは長さに上限が無いので、待ち続けないようにする。
	maxScriptWait = MaxScriptTextDuration + 10*time.Second
)

// ErrRemoteTimeout はゲームループが remoteTimeout のあいだに頼んだことを行わなかったときのエラー。
var ErrRemoteTimeout = errors.New("game loop did not respond in time, the operation was not done")

// 外からの操作を断る理由。
var (
	errRemoteClosed       = errors.New("window is closed")
	errRemoteNotRunning   = errors.New("no rom is running")
	errRemotePaused       = errors.New("game is paused, resume first")
	errRemotePersonMenu   = errors.New("the person watching opened the menu, wait until they close it (you cannot close it)")
	errRemoteScript       = errors.New("autoplay script is playing, stop the script first")
	errRemoteNoButton     = errors.New("no button is given")
	errRemoteDuration     = errors.New("duration is out of range")
	errRemoteUnknownBtn   = errors.New("unknown button")
	errRemoteNoStateClock = errors.New("state cannot be saved in this window")
	errRemoteReset        = errors.New("buttons were released because the game was restarted or a state was loaded")
	errRemoteScriptLong   = errors.New("autoplay script is too long")
	errRemoteSpeed        = errors.New("speed is not selectable")
	errRemoteCableStuck   = errors.New("the other emulator on the link cable is not running (paused, or its menu is open), resume it so that both can go on")
	errRemoteScriptWait   = errors.New("autoplay script is still playing after the longest wait, it keeps playing")
)

// buttonOrder は押しているボタンの名前を並べる順（表示と MCP の答えに使う）。名前は自動操作スクリプトと同じ。
var buttonOrder = []string{"UP", "DOWN", "LEFT", "RIGHT", "SELECT", "START", "Y", "X", "B", "A", "L", "R"}

// ParseButtons はボタンの名前（自動操作スクリプトと同じ。大文字小文字は問わない）の並びを、ボタンの組にする。
func ParseButtons(names []string) (machine.Buttons, error) {
	var bs machine.Buttons
	for _, n := range names {
		b, ok := scriptButtons[strings.ToUpper(strings.TrimSpace(n))]
		if !ok {
			return 0, fmt.Errorf("failed to parse buttons; name: %v: %w", n, errRemoteUnknownBtn)
		}
		bs = bs.With(b)
	}
	return bs, nil
}

// ButtonNames は bs で押しているボタンの名前を、決まった順（十字・SELECT・START・Y・X・B・A・L・R）に並べる。
func ButtonNames(bs machine.Buttons) []string {
	names := []string{}
	for _, n := range buttonOrder {
		if bs.Has(scriptButtons[n]) {
			names = append(names, n)
		}
	}
	return names
}

// WindowStatus はウィンドウを見て分かること（AI が人と同じだけ知るため）。
type WindowStatus struct {
	// Running は ROM を開いているか。
	Running bool
	// ROM は開いている ROM のパス。
	ROM string
	// Paused はゲームを止めているか（ROM を開いていて、メニューを開いているか、AI がメニューを開かずに止めている）。
	Paused bool
	// PausedByPerson は、ゲームを止めているメニューを人が開いたか（AI はそのメニューを閉じられない）。
	PausedByPerson bool
	// Speed はゲームの速さ（実機の何倍か）。1 なら等速。
	Speed int
	// Cable は通信ケーブルの様子。
	Cable CableStatus
	// CableStalled は、通信の相手が止まっていて、ゲームを進められずに待っているか。
	CableStalled bool
	// MenuVisible はメニューを開いているか。
	MenuVisible bool
	// MenuTitle はメニューのいまのページの見出し。
	MenuTitle string
	// MenuItems はメニューのいまのページの項目（すべて）。
	MenuItems []string
	// Message はメニューの下に出ている知らせ。
	Message string
	// Recording は録画しているか（常時録画は含めない）。
	Recording bool
	// RecordingByPerson は、いまの録画を人が始めたか（AI は止められない）。
	RecordingByPerson bool
	// RecordingTime は録画した長さ（ゲームの時間）。
	RecordingTime time.Duration
	// Script は自動操作スクリプトを再生しているか。
	Script bool
	// ScriptFrame は再生しているスクリプトの何フレーム目か。
	ScriptFrame int
	// ScriptTotal は再生しているスクリプトのフレーム数。Lua のスクリプトは長さが分からないので 0。
	ScriptTotal int
	// ScriptEnd は、最後に終わった自動操作スクリプトの終わった理由（ScriptEnd.String）。再生中か、まだ何も再生していなければ空。
	ScriptEnd string
	// ScriptLogs は、再生している（最後に再生した）自動操作スクリプトが記録に残した文（Lua の log。新しい 20 件）。
	ScriptLogs []string
}

// ROMList はメニューに出る ROM の一覧。
type ROMList struct {
	// Recent は最近使った ROM のパス（新しい順）。
	Recent []string
	// Folder は ROM のフォルダ。空なら決めていない。
	Folder string
	// FolderROMs は ROM のフォルダの中の ROM。開けない ROM は理由を添える。
	FolderROMs []string
}

// Remote は、ゲームループの外（MCP のサーバーなど）から、人がウィンドウを見てキーボードやメニューでするのと同じ操作を頼む窓口。
// メソッドはどの goroutine から呼んでもよい。App を変える操作は、ゲームループが App.RunRemote を呼んだときに順に行う。
// 人にできない操作（メモリを読む・1 フレームずつ進める）は出さない。
type Remote struct {
	app  *App
	reqs chan func(closed bool) // 頼まれたこと。closed が true なら行わずに断る
	now  func() time.Time

	buttons  atomic.Uint32 // 外から押しているボタン（machine.Buttons）
	lastCall atomic.Int64  // 最後に頼まれた時刻（UnixNano）。0 なら一度も頼まれていない
	running  atomic.Bool   // ゲームを進めているか（App.Running）。RunRemote のたびに更新する
	// personMenu は人が開いたメニューでゲームを止めているか（App.personMenuOpen）。RunRemote のたびに更新する
	personMenu atomic.Bool
	// playing は自動操作スクリプトを再生しているか（Session.Playing）。RunRemote のたびに更新する
	playing atomic.Bool
	// remoteScript は AI が始めた自動操作スクリプトを再生しているか（App.PlayingRemoteScript）。RunRemote のたびに更新する
	remoteScript atomic.Bool
	// cableStuck は通信ケーブルの相手を長く待っているか（App.cableStuck）。RunRemote のたびに更新する
	cableStuck atomic.Bool
	closed     atomic.Bool   // ウィンドウを閉じたか
	closedCh   chan struct{} // ウィンドウを閉じたら閉じる（待っている依頼を断るため）
	capture    atomic.Bool   // 画面を写すか（Enable）。外から操作しないときに、毎フレーム写さないため

	mu        sync.Mutex
	frames    uint64            // 描いたフレームの数（mu で守る）
	releaseAt uint64            // Press で押したボタンを、frames がこれになったら離す。0 なら離す予定は無い（mu で守る）
	resets    uint64            // reset した回数。Press のあいだに離されたかを見分ける（mu で守る）
	screen    *image.RGBA       // 最後に描いた画面の写し。まだ無ければ nil（mu で守る）
	thought   string            // AI が考えていること（SetThought）。空なら無い（mu で守る）
	thoughtAt time.Time         // thought を覚えた時刻（mu で守る）
	snaps     *snapshotRecorder // StartSnapshots で撮り始めた画面。撮っていなければ nil（mu で守る）
}

func newRemote(a *App) *Remote {
	r := &Remote{app: a, reqs: make(chan func(closed bool), 16), closedCh: make(chan struct{}), now: time.Now}
	if a.opts.Clock != nil {
		r.now = a.opts.Clock.Now
	}
	return r
}

// Enable は外から操作を受け付ける準備をする（Step のたびに画面を写し始める）。MCP のサーバーを立てるときに呼ぶ。
func (r *Remote) Enable() {
	r.capture.Store(true)
}

// Remote は外から操作する窓口を返す。
func (a *App) Remote() *Remote {
	return a.remote
}

// RunRemote は外から頼まれていることを行う。ゲームループが毎ティック、メニューの入力のあと、ゲームを進める前に呼ぶ。
func (a *App) RunRemote() {
	r := a.remote
	for {
		select {
		case fn := <-r.reqs:
			fn(false)
			// 同じティックで続けて頼まれたこと（resume のすぐあとの press_buttons など）が、いまの状態を見られるように、1 つごとに更新する
			r.updateState()
		default:
			r.updateState()
			return
		}
	}
}

// updateState は、ゲームループの外から見るゲームの状態（running・personMenu・playing など）を App に合わせる。
func (r *Remote) updateState() {
	// 再生が終わると同時にゲームを止めたとき（PlayScriptOptions.PauseAfter）に、WaitScript が「再生の途中で止まった」と
	// 見誤らないように、playing を running より先に写す（WaitScript は逆の順に読む）
	r.playing.Store(r.app.session != nil && r.app.session.Playing())
	r.running.Store(r.app.Running())
	r.personMenu.Store(r.app.personMenuOpen())
	r.remoteScript.Store(r.app.PlayingRemoteScript())
	r.cableStuck.Store(r.app.cableStuck())
}

// Step は開いている ROM を 1 フレーム進める。1P には、手の入力 hand と外から押しているボタンの両方を入れる（どちらかが押していれば押す。
// 左右・上下が両方押されたら両方とも離す）。
// 録画していれば、そのフレームの画面と音を動画に書く。ROM を開いていなければ何もしない。
// 返す画面（と、録画・MCP の画面写しに渡す画面）は、ハードの Info.Visible の範囲だけにしたもの。
func (a *App) Step(hand machine.Buttons) machine.Output {
	return a.step(hand, true)
}

// StepInTick は、ウィンドウ版の 1 ティックの中の 1 フレームを、Step と同じく進める（Pacer.Tick に渡す）。
// seen が false なら画面がウィンドウに出ないので、ほかに画面を使うもの（録画・MCP に返す画面・自動操作スクリプト）が無ければ、
// ハードに画面を描くのを省かせて nil で返す。スクリプトが使うかは Session.step が見る。
// ゲームを進めないとき（Running が false）は、進めずに空を返す。呼ぶ側はティックの初めに Running を確かめるが、同じティックの前の
// フレームで自動操作スクリプトが終わってゲームを止めることがあり（PlayScriptOptions.PauseAfter）、倍速ではそのあとまで進めてしまうため。
func (a *App) StepInTick(hand machine.Buttons, seen bool) machine.Output {
	if !a.Running() {
		return machine.Output{}
	}
	return a.step(hand, seen || a.rec != nil || a.AlwaysRecording() || a.remote.nextFrameUsed())
}

// step は Step と StepInTick の中身。needsFrame が false なら、画面を省いてよい。
func (a *App) step(hand machine.Buttons, needsFrame bool) machine.Output {
	if a.session == nil {
		return machine.Output{}
	}
	// AI が入れたボタンを、この Step のぶんだけ覚えておく（StepRemoteButtons）。外から押したボタンは押す長さが終わると
	// Step のあと（remote.frame）で離し、AI が始めたスクリプトは最後のフレームの Step で再生が終わるので、あとからでは分からない
	remote, remoteScript := a.remote.Buttons(), a.PlayingRemoteScript()
	out := a.session.step(withoutOpposites(hand|remote), needsFrame)
	a.noteCableStep(out.Waiting)
	if out.Waiting {
		// フレームの途中なので、録画も、押す長さを数えるのも、終えてから行う
		return out
	}
	a.steppedRemote = remote
	if remoteScript {
		a.steppedRemote |= a.session.ScriptButtons()
	}
	a.handleScriptEnd()
	out.Frame = visibleFrame(out.Frame, a.session.Machine().Info().Visible)
	a.remote.frame(out.Frame)
	a.recordFrame(out)
	return out
}

// visibleFrame は frame のうち visible の範囲（SubImage。画素は frame と共有する）を返す。visible が空か frame が nil なら frame をそのまま返す。
func visibleFrame(frame *image.RGBA, visible image.Rectangle) *image.RGBA {
	if frame == nil || visible.Empty() {
		return frame
	}
	return frame.SubImage(visible).(*image.RGBA)
}

// withoutOpposites は、左右（上下）が両方押されていたら両方を離した組を返す。実機の十字ボタンでは起きない入力で、
// ゲームによっては表示や動きが乱れるため。キーボード・十字ボタン・スティック・複数のゲームパッドと、外から押すボタンを合わせたあとに通す（App.Step）。
func withoutOpposites(bs machine.Buttons) machine.Buttons {
	if bs.Has(machine.ButtonLeft) && bs.Has(machine.ButtonRight) {
		bs &^= machine.Buttons(machine.ButtonLeft) | machine.Buttons(machine.ButtonRight)
	}
	if bs.Has(machine.ButtonUp) && bs.Has(machine.ButtonDown) {
		bs &^= machine.Buttons(machine.ButtonUp) | machine.Buttons(machine.ButtonDown)
	}
	return bs
}

// 頼んだことの進み具合（Remote.do）。
const (
	reqWaiting   int32 = iota // まだ始めていない
	reqStarted                // ゲームループで始めた。終わるまで待つ
	reqAbandoned              // 待つのをやめた。あとで行わない
)

// do は fn をゲームループで行い、終わるまで待つ。始まる前に待つのをやめたら、fn はあとで行わない
// （AI がやり直したときに二重に行わないため）。始まったあとは、終わるまで待って結果を返す。
func (r *Remote) do(ctx context.Context, fn func(a *App) error) error {
	r.touch()
	if r.closed.Load() {
		return errRemoteClosed
	}
	done := make(chan error, 1)
	var state atomic.Int32
	req := func(closed bool) {
		if closed {
			done <- errRemoteClosed
			return
		}
		if !state.CompareAndSwap(reqWaiting, reqStarted) {
			return
		}
		done <- fn(r.app)
	}
	timer := time.NewTimer(remoteTimeout)
	defer timer.Stop()
	select {
	case r.reqs <- req:
	case <-r.closedCh:
		return errRemoteClosed
	case <-ctx.Done():
		return fmt.Errorf("failed to request to game loop: %w", ctx.Err())
	case <-timer.C:
		return ErrRemoteTimeout
	}
	var stopErr error
	select {
	case err := <-done:
		return err
	case <-r.closedCh:
		// 閉じたときに列から取り出せなかった依頼（入れたのが取り出したあと）も、待たせずに断る
		stopErr = errRemoteClosed
	case <-ctx.Done():
		stopErr = fmt.Errorf("failed to wait for game loop: %w", ctx.Err())
	case <-timer.C:
		stopErr = ErrRemoteTimeout
	}
	if state.CompareAndSwap(reqWaiting, reqAbandoned) {
		return stopErr
	}
	// もう始まっているので、行ったかどうかを正しく返すために終わるまで待つ
	return <-done
}

// touch は外から頼まれた時刻を覚える（Active）。使われていなかった（Active が false の）ところへ頼まれたら、前の考え（SetThought）を消す
// （しばらくして AI が戻ってきたときに、古い考えを出さないため）。
func (r *Remote) touch() {
	if !r.Active() {
		r.mu.Lock()
		r.thought = ""
		r.mu.Unlock()
	}
	r.lastCall.Store(r.now().UnixNano())
}

// close はウィンドウを閉じたことを覚え、それからの依頼と、まだ行っていない依頼を断る。
func (r *Remote) close() {
	if r.closed.CompareAndSwap(false, true) {
		close(r.closedCh)
	}
	r.release()
	for {
		select {
		case fn := <-r.reqs:
			fn(true)
		default:
			return
		}
	}
}

// reset は外から押しているボタンを離し、前の画面を忘れる。電源を入れ直したときと、ステートを読み込んだときに呼ぶ
// （前のゲームの画面を新しいゲームの画面として返さないように）。操作のあいだの画面を撮っていれば、それまでに撮ったものも捨てる
// （電源を入れてから再生する play_script で、入れ直す前の画面を混ぜないように。フレームは撮り始めから数えたまま）。
func (r *Remote) reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.releaseAt = 0
	r.buttons.Store(0)
	r.screen = nil
	if r.snaps != nil {
		r.snaps.shots = nil
	}
	r.resets++
}

// Active は外から使われているか（ボタンを押しているか、AI が始めた自動操作スクリプトを再生してゲームを進めているか、最後に画面を見られるか頼まれてから RemoteActiveDuration が経っていないか）を返す。
// ウィンドウに「AI 操作中」と出すのに使う。
func (r *Remote) Active() bool {
	// AI が始めたスクリプトを再生している（ゲームを進めている）あいだも、AI が操作している。
	// ゲームを止めているあいだは、最後に頼まれた時刻で決める（AI がいなくなったまま出し続けないため）
	if r.Buttons() != 0 || (r.remoteScript.Load() && r.running.Load()) {
		return true
	}
	last := r.lastCall.Load()
	return last != 0 && r.now().Sub(time.Unix(0, last)) < RemoteActiveDuration
}

// SetThought は AI が考えていることを覚える（ウィンドウの下の帯に出すため）。空なら消す。ほかの操作と同じく、外から使われている（Active）ことにする。
// 電源の入れ直し・ステートの読み込みでは消さない（AI が「やり直す」と考えてから読み込むことがあるため）。
// 改行や続いた空白は 1 つの空白にまとめ、MaxThoughtRunes 文字を超えたら切って末尾に「…」を付ける。
func (r *Remote) SetThought(thought string) {
	r.touch()
	thought = strings.Join(strings.Fields(thought), " ")
	if rs := []rune(thought); len(rs) > MaxThoughtRunes {
		thought = string(rs[:MaxThoughtRunes]) + "…"
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.thought = thought
	r.thoughtAt = r.now()
}

// Thought は AI が考えていること（SetThought）を返す。外から使われていない（Active が false の）ときと、
// 覚えてから ThoughtDuration が過ぎたときは空を返す（AI がいなくなったあとや、考えを渡さずに操作を続けたときに、古い考えを出し続けないため）。
func (r *Remote) Thought() string {
	if !r.Active() {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.now().Sub(r.thoughtAt) >= ThoughtDuration {
		return ""
	}
	return r.thought
}

// Buttons は外から押しているボタンを返す。
func (r *Remote) Buttons() machine.Buttons {
	return machine.Buttons(r.buttons.Load())
}

func (r *Remote) release() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.releaseAt = 0
	r.buttons.Store(0)
}

// Hold は bs を押したままにする（0 なら全部離す）。キーボードやゲームパッドで押しているボタンとは別に数え、どちらかが押していれば押していることになる。
// ゲームを進めていない（ROM が無い・メニューを開いている・AI が止めている）ときと、自動操作スクリプトを再生しているとき（ボタンがゲームに届かない）は
// 押さずにエラーを返す。離すのはいつでもできる。押したままゲームを止めても離さない（戻ると、また押していることになる）。
// 電源を入れ直したときと、ステートを読み込んだときは離す。
func (r *Remote) Hold(ctx context.Context, bs machine.Buttons) error {
	if bs == 0 {
		r.touch()
		r.release()
		return nil
	}
	return r.do(ctx, func(a *App) error {
		// ゲームを止めているあいだに押すと、戻った瞬間からゲームに入るので断る（人の手の入力も、メニューを閉じたあと一度離すまで入れない）
		if err := a.checkPlaying(); err != nil {
			return fmt.Errorf("failed to hold buttons: %w", err)
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		r.releaseAt = 0
		r.buttons.Store(uint32(bs))
		return nil
	})
}

// Press は bs を d のあいだ押してから離し、離すまで待つ。ゲームを進めていない（ROM が無い・メニューを開いている・AI が止めている）ときと、
// 自動操作スクリプトを再生しているときは、押さずにエラーを返す（人もメニューを開いたままゲームは操作できない）。
// 押しているあいだにゲームが止められたら、離してエラーを返す。
func (r *Remote) Press(ctx context.Context, bs machine.Buttons, d time.Duration) error {
	if bs == 0 {
		return fmt.Errorf("failed to press buttons: %w", errRemoteNoButton)
	}
	if d <= 0 || d > MaxPressDuration {
		return fmt.Errorf("failed to press buttons; duration: %v, max: %v: %w", d, MaxPressDuration, errRemoteDuration)
	}
	var releaseAt, resets uint64
	if err := r.do(ctx, func(a *App) error {
		if err := a.checkPlaying(); err != nil {
			return fmt.Errorf("failed to press buttons: %w", err)
		}
		// 同じティックで先に resume を行ったときなど、running がまだ前の値のことがあるので、ここで合わせる
		r.running.Store(true)
		frames := durationToFrames(d, a.session.Machine().Info().FPS)
		r.mu.Lock()
		defer r.mu.Unlock()
		resets = r.resets
		// 次の Step から frames 回のあいだ押す。離すのは Step のあと（frame）で行い、ゲームループの遅れでずれないようにする
		releaseAt = r.frames + uint64(frames)
		if a.session.waiting {
			// 通信の相手を待って途中で返ったフレームの残りは、押した長さに数えない（ゲームがもうボタンを見たあとかもしれない）
			releaseAt++
		}
		r.releaseAt = releaseAt
		r.buttons.Store(uint32(bs))
		return nil
	}); err != nil {
		return err
	}
	err := r.waitFrames(ctx, releaseAt)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.resets != resets && err == nil {
		// 押しているあいだに電源を入れ直した・ステートを読み込んだので、途中で離した
		return fmt.Errorf("failed to keep pressing buttons: %w", errRemoteReset)
	}
	if r.releaseAt == releaseAt {
		// 待つのをやめたとき（ゲームを止めた・キャンセル）も離す
		r.releaseAt = 0
		r.buttons.Store(0)
	}
	return err
}

// durationToFrames は d を、1 秒に fps フレームのハードのフレーム数にする。1 フレームより短くはしない。
func durationToFrames(d time.Duration, fps float64) int {
	return max(1, int(math.Round(d.Seconds()*fps)))
}

// waitFrames は描いたフレームの数が n になるまで待つ。ゲームを進めていないあいだはフレームが進まないので、待つのをやめる。
func (r *Remote) waitFrames(ctx context.Context, n uint64) error {
	ticker := time.NewTicker(2 * time.Millisecond)
	defer ticker.Stop()
	for {
		if r.drawnFrames() >= n {
			return nil
		}
		if r.closed.Load() {
			return fmt.Errorf("failed to keep pressing buttons: %w", errRemoteClosed)
		}
		if !r.running.Load() {
			if r.personMenu.Load() {
				return fmt.Errorf("failed to keep pressing buttons: %w", errRemotePersonMenu)
			}
			return fmt.Errorf("failed to keep pressing buttons: %w", errRemotePaused)
		}
		if r.cableStuck.Load() {
			return fmt.Errorf("failed to keep pressing buttons: %w", errRemoteCableStuck)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("failed to keep pressing buttons: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}

// drawnFrames は Step で描いたフレームの数を返す。
func (r *Remote) drawnFrames() uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.frames
}

// nextFrameUsed は、次に進めるフレームの画面を外に返すか。返すのは、Press で押す長さが終わるフレームと、StartSnapshots で撮るフレーム
// （ほかに Screenshot が返す最後の画面は、ティックの最後のフレームで必ず描く）。
func (r *Remote) nextFrameUsed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return (r.releaseAt != 0 && r.frames+1 >= r.releaseAt) || (r.snaps != nil && r.snaps.nextTaken())
}

// frame は 1 フレーム進めたあとに呼ぶ。画面を写し、Press で押したボタンを離す時なら離す。img が nil なら（画面を省いたフレーム）、写さずに数えるだけにする。
func (r *Remote) frame(img *image.RGBA) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if img != nil && r.capture.Load() {
		// img は SubImage のことがある（App.Step）ので、左上を (0, 0) にして 1 行ずつ写す
		w, h := img.Rect.Dx(), img.Rect.Dy()
		if r.screen == nil || r.screen.Rect.Dx() != w || r.screen.Rect.Dy() != h {
			r.screen = image.NewRGBA(image.Rect(0, 0, w, h))
		}
		for y := range h {
			i := img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y+y)
			copy(r.screen.Pix[y*r.screen.Stride:], img.Pix[i:i+w*4])
		}
	}
	r.frames++
	if r.snaps != nil {
		if img == nil {
			r.snaps.add(nil) // r.screen は前に描いた画面なので渡さない
		} else {
			r.snaps.add(r.screen)
		}
	}
	if r.releaseAt != 0 && r.frames >= r.releaseAt {
		r.releaseAt = 0
		r.buttons.Store(0)
	}
}

// Screenshot は最後に描いたゲームの画面の写しを返す。まだ描いていなければ nil。
func (r *Remote) Screenshot() *image.RGBA {
	r.touch()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.screen == nil {
		return nil
	}
	img := image.NewRGBA(r.screen.Rect)
	copy(img.Pix, r.screen.Pix)
	return img
}

// Status はいまウィンドウを見て分かることを返す。
func (r *Remote) Status(ctx context.Context) (WindowStatus, error) {
	var st WindowStatus
	err := r.do(ctx, func(a *App) error {
		st = a.windowStatus()
		return nil
	})
	return st, err
}

func (a *App) windowStatus() WindowStatus {
	st := WindowStatus{Running: a.session != nil, ROM: a.romPath, Speed: a.speed, MenuVisible: a.menu.visible()}
	st.Paused = st.Running && !a.Running()
	st.PausedByPerson = a.personMenuOpen()
	st.Cable = a.Cable()
	st.CableStalled = a.CableStalled()
	st.RecordingTime, st.Recording = a.Recording()
	st.RecordingByPerson = st.Recording && !a.rec.byRemote
	if st.MenuVisible {
		st.MenuTitle, st.MenuItems = a.menu.contents()
		st.Message = a.menuMessage()
	}
	if a.session != nil {
		st.Script, st.ScriptFrame, st.ScriptTotal = a.session.ScriptProgress()
		if end := a.session.ScriptEnd(); end != nil {
			st.ScriptEnd = end.String()
		}
		st.ScriptLogs = slices.Clone(a.scriptLogs)
	}
	return st
}

// personMenuOpen は、ROM を開いていて、人が開いたメニューでゲームを止めているかを返す。
// ROM を開いていないときのメニュー（ROM を選ぶ画面）は、ゲームを止めているのではないので含めない。
func (a *App) personMenuOpen() bool {
	return a.session != nil && a.menu.visible() && a.menuByPerson
}

// checkNotPersonMenu は、人が開いたメニューでゲームを止めていないかを確かめる。AI がそのメニューを閉じる操作
// （ゲームに戻る・ROM を開く・電源を入れ直す・自動操作スクリプトの再生・ステートの読み込み）の前に呼ぶ。
// 人がメニューで何かしているあいだに、AI が勝手にゲームへ戻さないため。
func (a *App) checkNotPersonMenu() error {
	if a.personMenuOpen() {
		return errRemotePersonMenu
	}
	return nil
}

// checkPlaying はボタンがゲームに届くか（ROM を開いていて、ゲームを止めていなくて、自動操作スクリプトを再生していない）を確かめる。
func (a *App) checkPlaying() error {
	switch {
	case a.session == nil:
		return errRemoteNotRunning
	case a.personMenuOpen():
		// 人のメニューかを先に見る（AI には resume ではなく、人が閉じるのを待つよう伝える）
		return errRemotePersonMenu
	case !a.Running():
		return errRemotePaused
	case a.session.Playing():
		return errRemoteScript
	}
	return nil
}

// Pause はゲームを止める。人が Esc で止めるのと違い、ゲームの画面が見えるようにメニューは開かない。もう止まっていれば何もしない。
func (r *Remote) Pause(ctx context.Context) error {
	return r.do(ctx, func(a *App) error {
		if a.session == nil {
			return fmt.Errorf("failed to pause: %w", errRemoteNotRunning)
		}
		a.pauseByRemote()
		return nil
	})
}

// Resume は Pause などで止めたゲームに戻る。AI が開いたメニュー（OpenPath の ROM の一覧）も閉じる。
func (r *Remote) Resume(ctx context.Context) error {
	return r.do(ctx, func(a *App) error {
		if a.session == nil {
			return fmt.Errorf("failed to resume: %w", errRemoteNotRunning)
		}
		if err := a.checkNotPersonMenu(); err != nil {
			return fmt.Errorf("failed to resume: %w", err)
		}
		a.message = ""
		a.remotePausedAt = time.Time{}
		a.menu.close()
		return nil
	})
}

// SetSpeed はゲームの速さを speed 倍にする（メニューの「速さ」で選べる値だけ）。人が開いたメニューでゲームを止めているあいだは、
// 人が選んでいる値を変えてしまわないように断る。ファイルを選ぶ画面を出しているあいだは、ほかの AI の操作と同じく止めない（ChoosingROM）。
func (r *Remote) SetSpeed(ctx context.Context, speed int) error {
	return r.do(ctx, func(a *App) error {
		if !slices.Contains(speeds, speed) {
			return fmt.Errorf("failed to set speed; speed: %v, selectable: %v: %w", speed, speeds, errRemoteSpeed)
		}
		if a.session == nil {
			return fmt.Errorf("failed to set speed: %w", errRemoteNotRunning)
		}
		if err := a.checkNotPersonMenu(); err != nil {
			return fmt.Errorf("failed to set speed: %w", err)
		}
		a.setSpeed(speed)
		return nil
	})
}

// OpenPath は ROM のファイルを開くか、フォルダで起動する（ウィンドウへドラッグ&ドロップしたのと同じ）。
func (r *Remote) OpenPath(ctx context.Context, path string) error {
	return r.do(ctx, func(a *App) error {
		if err := a.checkNotPersonMenu(); err != nil {
			return fmt.Errorf("failed to open path from remote: %w", err)
		}
		if err := a.OpenPath(path); err != nil {
			return fmt.Errorf("failed to open path from remote: %w", err)
		}
		// フォルダを開いてメニューに ROM の一覧を出したときは、AI が開いたメニューとして、続けて ROM を開けるようにする
		// （ここまで来たときは、人のメニューは開いていない）
		if a.menu.visible() {
			a.menuByPerson = false
		}
		return nil
	})
}

// ListROMs はメニューに出る ROM の一覧（最近使った ROM と ROM のフォルダの中）を返す。
func (r *Remote) ListROMs(ctx context.Context) (ROMList, error) {
	var list ROMList
	err := r.do(ctx, func(a *App) error {
		c := a.config()
		list.Recent = append(list.Recent, c.RecentROMs...)
		list.Folder = c.ROMDir
		if c.ROMDir == "" {
			return nil
		}
		roms, err := a.romsIn(c.ROMDir)
		if err != nil {
			return err
		}
		for _, rom := range roms {
			path := filepath.Join(c.ROMDir, rom.name)
			if rom.err != nil {
				path += "（開けません: " + romErrorReason(rom.err) + "）"
			}
			list.FolderROMs = append(list.FolderROMs, path)
		}
		return nil
	})
	return list, err
}

// PlugCable は通信ケーブルを差す（App.PlugCable）。つながるのは待たない（つながったかは Status の Cable で分かる）。
func (r *Remote) PlugCable(ctx context.Context) error {
	return r.do(ctx, func(a *App) error {
		if a.session == nil {
			return fmt.Errorf("failed to plug link cable: %w", errRemoteNotRunning)
		}
		if err := a.checkNotPersonMenu(); err != nil {
			return fmt.Errorf("failed to plug link cable: %w", err)
		}
		if err := a.PlugCable(); err != nil {
			return fmt.Errorf("failed to plug link cable from remote: %w", err)
		}
		return nil
	})
}

// UnplugCable は通信ケーブルを抜く。差していなければ何もしない。
func (r *Remote) UnplugCable(ctx context.Context) error {
	return r.do(ctx, func(a *App) error {
		if err := a.checkNotPersonMenu(); err != nil {
			return fmt.Errorf("failed to unplug link cable: %w", err)
		}
		a.unplugCable()
		return nil
	})
}

// PowerCycle は開いている ROM の電源を入れ直す。
func (r *Remote) PowerCycle(ctx context.Context) error {
	return r.do(ctx, func(a *App) error {
		if a.session == nil {
			return fmt.Errorf("failed to power cycle: %w", errRemoteNotRunning)
		}
		if err := a.checkNotPersonMenu(); err != nil {
			return fmt.Errorf("failed to power cycle: %w", err)
		}
		if err := a.PowerCycle(); err != nil {
			return fmt.Errorf("failed to power cycle from remote: %w", err)
		}
		return nil
	})
}

// PlayScript は path の自動操作スクリプトを opts のとおりに再生する。外から押しているボタンは離す。
func (r *Remote) PlayScript(ctx context.Context, path string, opts PlayScriptOptions) error {
	return r.do(ctx, func(a *App) error {
		if a.session == nil {
			return fmt.Errorf("failed to play autoplay script: %w", errRemoteNotRunning)
		}
		if err := a.checkNotPersonMenu(); err != nil {
			return fmt.Errorf("failed to play autoplay script: %w", err)
		}
		script, err := a.readScriptFile(path)
		if err != nil {
			return fmt.Errorf("failed to play autoplay script from remote: %w", err)
		}
		if err := a.playScript(script, opts); err != nil {
			return fmt.Errorf("failed to play autoplay script from remote; path: %v: %w", path, err)
		}
		a.scriptByRemote = true
		a.remoteScriptName = filepath.Base(path)
		// do はこの関数が終わった時点で戻り、RunRemote が状態を写すより先になりうる。続けて WaitScript を呼んだときに
		// 再生を始めたことが見えるように、ここで写す
		r.updateState()
		return nil
	})
}

// PlayScriptText は文字列 text で渡された自動操作スクリプト（ファイルと同じ書式）を再生する。lua なら Lua のスクリプトとして読む。
// 再生のしかたは opts で決める。人がファイルを書いてメニューから再生するのと同じことを、ファイルを書かずに行う。
// 長すぎるもの（MaxScriptTextBytes・MaxScriptTextLines を超えるもの。テキストは MaxScriptTextDuration も）は断る。
// Lua のスクリプトは長さが動かすまで分からないので、時間では断らない（待つときは WaitScript の上限で打ち切る）。外から押しているボタンは離す。
func (r *Remote) PlayScriptText(ctx context.Context, text string, lua bool, opts PlayScriptOptions) error {
	// 大きさと行数は読む前に確かめる（コメントと空行も 1 行と数える）
	if len(text) > MaxScriptTextBytes {
		return fmt.Errorf("failed to play autoplay script text; bytes: %v, max: %v: %w", len(text), MaxScriptTextBytes, errRemoteScriptLong)
	}
	if lines := strings.Count(strings.TrimRight(text, "\n"), "\n") + 1; lines > MaxScriptTextLines {
		return fmt.Errorf("failed to play autoplay script text; lines: %v, max: %v: %w", lines, MaxScriptTextLines, errRemoteScriptLong)
	}
	var parsed autoplay
	if !lua {
		var err error
		if parsed, err = parseTextScript("script", []byte(text)); err != nil {
			return fmt.Errorf("failed to parse autoplay script text: %w", err)
		}
	}
	return r.do(ctx, func(a *App) error {
		if a.session == nil {
			return fmt.Errorf("failed to play autoplay script text: %w", errRemoteNotRunning)
		}
		if err := a.checkNotPersonMenu(); err != nil {
			return fmt.Errorf("failed to play autoplay script text: %w", err)
		}
		script := parsed
		if lua {
			// Lua の状態はゲームループの goroutine で作って使う。ファイルが無いので、照合の画像（match）は ROM のフォルダから読む
			var err error
			if script, err = a.loadLuaScript("script.lua", filepath.Dir(a.romPath), []byte(text)); err != nil {
				return fmt.Errorf("failed to play autoplay script text: %w", err)
			}
		} else if maxFrames := durationToFrames(MaxScriptTextDuration, a.session.Machine().Info().FPS); script.text.TotalFrames() > maxFrames {
			// 長さの上限はハードの FPS でフレーム数に直すので、ROM を開いているゲームループの中で確かめる
			return fmt.Errorf("failed to play autoplay script text; frames: %v, max: %v: %w", script.text.TotalFrames(), maxFrames, errRemoteScriptLong)
		}
		if err := a.playScript(script, opts); err != nil {
			return fmt.Errorf("failed to play autoplay script text: %w", err)
		}
		a.scriptByRemote = true
		a.remoteScriptName = ""
		// do はこの関数が終わった時点で戻り、RunRemote が状態を写すより先になりうる。続けて WaitScript を呼んだときに
		// 再生を始めたことが見えるように、ここで写す
		r.updateState()
		return nil
	})
}

// WaitScript は自動操作スクリプトの再生が終わるまで待つ。最後まで再生したときのほか、止められたとき（stop_script・メニューで止めた・
// 電源の入れ直し・ステートの読み込み・別の ROM）も戻る。どちらかは画面の様子（Status）では分からない。
// 再生の途中でゲームが止められたとき（メニューを開いた・pause）と、maxScriptWait を過ぎたときは、再生の途中のまま待つのをやめてエラーを返す。
// 再生しているかは、ゲームループが毎ティック RunRemote で写す playing を見る（ゲームループに頼まずに待つため）。
func (r *Remote) WaitScript(ctx context.Context) error {
	ticker := time.NewTicker(2 * time.Millisecond)
	defer ticker.Stop()
	deadline := r.now().Add(maxScriptWait)
	for {
		// 待っているあいだも、外から使われている（Active）ことにする（「AI 操作中」と考えを出し続ける）
		r.touch()
		// running を playing より先に読む（updateState は逆の順に写す）。終わると同時にゲームを止めたときに、
		// 止まったことだけを見て「再生の途中で止まった」と見誤らないため
		running := r.running.Load()
		if !r.playing.Load() {
			return nil
		}
		if r.now().After(deadline) {
			return fmt.Errorf("failed to wait for autoplay script; max: %v: %w", maxScriptWait, errRemoteScriptWait)
		}
		if r.closed.Load() {
			return fmt.Errorf("failed to wait for autoplay script: %w", errRemoteClosed)
		}
		if !running {
			if r.personMenu.Load() {
				return fmt.Errorf("failed to wait for autoplay script, it is still playing: %w", errRemotePersonMenu)
			}
			return fmt.Errorf("failed to wait for autoplay script, it is still playing: %w", errRemotePaused)
		}
		if r.cableStuck.Load() {
			return fmt.Errorf("failed to wait for autoplay script, it is still playing: %w", errRemoteCableStuck)
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("failed to wait for autoplay script: %w", ctx.Err())
		case <-ticker.C:
		}
	}
}

// StopScript は自動操作スクリプトの再生をやめる。PlayScriptOptions.PauseAfter で始めた再生なら、ゲームも止める。
func (r *Remote) StopScript(ctx context.Context) error {
	return r.do(ctx, func(a *App) error {
		if a.session == nil {
			return fmt.Errorf("failed to stop autoplay script: %w", errRemoteNotRunning)
		}
		// pauseAfterScript は再生が終わっても残るので、再生しているかも確かめる
		pause := a.pauseAfterScript && a.session.Playing()
		a.session.StopScript()
		if pause {
			a.pauseByRemote()
		}
		return nil
	})
}

// SaveState はステートを ROM と同じフォルダに保存し、そのパスを返す。メニューは開かない。
func (r *Remote) SaveState(ctx context.Context) (string, error) {
	var path string
	err := r.do(ctx, func(a *App) error {
		if a.session == nil {
			return fmt.Errorf("failed to save state: %w", errRemoteNotRunning)
		}
		if a.opts.Clock == nil {
			return fmt.Errorf("failed to save state: %w", errRemoteNoStateClock)
		}
		p, err := a.SaveState()
		if err != nil {
			return fmt.Errorf("failed to save state from remote: %w", err)
		}
		path = p
		return nil
	})
	return path, err
}

// ListStates は開いている ROM と同じフォルダの、拡張子が .state のファイルのパスを返す。並びはメニューの一覧と同じで、
// その ROM の名前で保存したものを新しい順に、そのあとに残りを名前の順にする（App.states）。
func (r *Remote) ListStates(ctx context.Context) ([]string, error) {
	var paths []string
	err := r.do(ctx, func(a *App) error {
		if a.session == nil {
			return fmt.Errorf("failed to list states: %w", errRemoteNotRunning)
		}
		names, err := a.states()
		if err != nil {
			return err
		}
		dir := filepath.Dir(a.romPath)
		for _, n := range names {
			paths = append(paths, filepath.Join(dir, n))
		}
		return nil
	})
	return paths, err
}

// LoadState は path のステートを読み込んでゲームを続ける。scriptPath が空でなければ、読み込んだ直後から自動操作スクリプトを再生する。
// スクリプトを読めなければ、ステートも読み込まない。
func (r *Remote) LoadState(ctx context.Context, path, scriptPath string) error {
	return r.do(ctx, func(a *App) error {
		if a.session == nil {
			return fmt.Errorf("failed to load state: %w", errRemoteNotRunning)
		}
		if err := a.checkNotPersonMenu(); err != nil {
			return fmt.Errorf("failed to load state: %w", err)
		}
		var script autoplay
		if scriptPath != "" {
			s, err := a.readScriptFile(scriptPath)
			if err != nil {
				return err
			}
			script = s
		}
		if err := a.LoadState(path); err != nil {
			script.close()
			return fmt.Errorf("failed to load state from remote: %w", err)
		}
		if scriptPath != "" {
			a.startScript(script, false)
			a.scriptByRemote = true
			a.remoteScriptName = filepath.Base(scriptPath)
			// PlayScript と同じ理由で、再生を始めたことをここで写す
			r.updateState()
		}
		return nil
	})
}
