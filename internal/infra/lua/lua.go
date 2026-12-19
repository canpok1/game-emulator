// Package lua は Lua（gopher-lua）で書いた自動操作スクリプトを動かす（emulator.ScriptProgram の実装。docs/usage/autoplay-script.md）。
//
// スクリプトはコルーチンの中で動かし、フレームを進めるたびに止めて Go に戻る。スクリプトから使えるのは、ボタンを押して
// フレームを進めることと、画面の色を見ること（色と、用意した画像との照合）だけ（人と同じ情報・操作）。読めるファイルは、
// 照合に使う画像（スクリプトのフォルダの .png。MCP に文字列で渡したスクリプトは ROM のフォルダ）だけで、書けるファイルは無い。
// 時刻・メモリには触れない。
package lua

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/png"
	"io/fs"
	"math/rand/v2"
	"path"
	"strconv"
	"strings"
	"time"

	lua "github.com/yuin/gopher-lua"

	"github.com/canpok1/game-emulator/internal/domain/emulator"
	"github.com/canpok1/game-emulator/internal/domain/machine"
)

//go:embed prelude.lua
var prelude string

// DefaultFrameTimeout は、フレームを進めずに動き続けてよい時間の既定値。超えたら誤り（無限ループ）として止める。
const DefaultFrameTimeout = time.Second

// errNoFrame は、スクリプトがフレームを進めずに FrameTimeout より長く動いたときのエラー。
var errNoFrame = errors.New("lua script ran too long without advancing a frame")

// Options は Load の設定。
type Options struct {
	// Name はスクリプトの名前（ファイル名）。エラーの場所（「play.lua:12」）に使う。
	Name string
	// Log はスクリプトの log・print を受け取る。nil なら捨てる。
	Log func(msg string)
	// FrameTimeout は、フレームを進めずに動き続けてよい時間。0 なら DefaultFrameTimeout。
	FrameTimeout time.Duration
	// ReadFile は match が使う画像のファイルを読む。name はスクリプトのフォルダからの相対パス（区切りは「/」）で、フォルダの外を
	// 指さないことを match が確かめてから渡す（emulator.ScriptFolderReader も確かめる）。nil なら match はエラーにする。
	ReadFile func(name string) ([]byte, error)
}

// Program は読み込んだ Lua の自動操作スクリプト。emulator.ScriptProgram を満たす。
type Program struct {
	opts   Options
	l      *lua.LState
	co     *lua.LState
	main   *lua.LFunction
	cancel context.CancelFunc
	rnd    *rand.Rand

	screen  image.Image
	frames  int  // Next で進めたフレームの数（frame_count）
	started bool // 1 度でも Next を呼んだか
	watches []*lua.LFunction
	images  map[string]*image.NRGBA // match で読んだ画像（スクリプトのフォルダからの相対パスごと）

	stopped   bool // stop が呼ばれた
	stopMsg   string
	stopWhere string
	closed    bool
}

var _ emulator.ScriptProgram = (*Program)(nil)

// Load は Lua のスクリプト src を読み込む。書き間違い（構文の誤り）はここでエラーにする。動かし始めるのは最初の Next。
func Load(src []byte, opts Options) (*Program, error) {
	if opts.FrameTimeout <= 0 {
		opts.FrameTimeout = DefaultFrameTimeout
	}
	if opts.Name == "" {
		opts.Name = "script"
	}
	l := lua.NewState(lua.Options{SkipOpenLibs: true})
	p := &Program{opts: opts, l: l, rnd: rand.New(rand.NewPCG(1, 2))}
	if err := p.open(); err != nil {
		l.Close()
		return nil, err
	}
	main, err := l.Load(bytes.NewReader(src), opts.Name)
	if err != nil {
		l.Close()
		return nil, fmt.Errorf("failed to load lua script; name: %v: %w", opts.Name, err)
	}
	p.main = main
	// 時間切れのための context は、コルーチンを作る前に入れる（コルーチンは作ったときの context を引き継ぐ）
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	l.SetContext(ctx)
	p.co, _ = l.NewThread()
	return p, nil
}

// LoadProgram は Load を emulator.ScriptProgramLoader の形にしたもの（ウィンドウ版の emulator.AppOptions に渡す）。
func LoadProgram(name string, src []byte, env emulator.ScriptEnv) (emulator.ScriptProgram, error) {
	p, err := Load(src, Options{Name: name, Log: env.Log, ReadFile: env.ReadFile})
	if err != nil {
		return nil, err
	}
	return p, nil
}

// open は使ってよいライブラリと、自動操作のための関数を入れる。
func (p *Program) open() error {
	l := p.l
	for _, lib := range []struct {
		name string
		open lua.LGFunction
	}{
		{lua.BaseLibName, lua.OpenBase},
		{lua.TabLibName, lua.OpenTable},
		{lua.StringLibName, lua.OpenString},
		{lua.MathLibName, lua.OpenMath},
		{lua.CoroutineLibName, lua.OpenCoroutine}, // prelude だけが使い、スクリプトからは隠す
	} {
		l.Push(l.NewFunction(lib.open))
		l.Push(lua.LString(lib.name))
		l.Call(1, 0)
	}
	// ファイルを読む・文字列をコードとして動かす関数は使わせない
	for _, name := range []string{"dofile", "loadfile", "load", "loadstring", "_printregs", "module", "require"} {
		l.SetGlobal(name, lua.LNil)
	}
	// math.random は毎回同じ結果になるよう、決まった種から始める
	math := l.GetGlobal("math").(*lua.LTable)
	math.RawSetString("random", l.NewFunction(p.luaRandom))
	math.RawSetString("randomseed", l.NewFunction(p.luaRandomSeed))

	for name, fn := range map[string]lua.LGFunction{
		"rgb":            p.luaRGB,
		"is_color":       p.luaIsColor,
		"color_ratio":    p.luaColorRatio,
		"match":          p.luaMatch,
		"capture":        p.luaCapture,
		"diff":           p.luaDiff,
		"watch":          p.luaWatch,
		"stop":           p.luaStop,
		"log":            p.luaLog,
		"print":          p.luaLog,
		"frame_count":    p.luaFrameCount,
		"__mask":         p.luaMask,
		"__check_frames": luaCheckFrames,
		"__has_screen":   p.luaHasScreen,
	} {
		l.SetGlobal(name, l.NewFunction(fn))
	}
	if err := l.DoString(prelude); err != nil {
		return fmt.Errorf("failed to load lua prelude: %w", err)
	}
	return nil
}

// Next はスクリプトを次のフレームを進めるところまで動かし、そのフレームのボタンを返す（emulator.ScriptProgram）。
// 前の Next からフレームが進んでいれば、先に watch で登録した関数を呼ぶ。
func (p *Program) Next(screen image.Image) (machine.Buttons, *emulator.ScriptEnd) {
	if p.closed {
		// Close したあとは呼ばない約束だが、呼ばれても Lua に触れずに終わりを返す
		return 0, &emulator.ScriptEnd{Kind: emulator.ScriptCanceled}
	}
	p.screen = screen
	timer := time.AfterFunc(p.opts.FrameTimeout, p.cancel)
	b, end := p.next()
	// timer.Stop が false なら、時間切れで context を取り消した。取り消したあとの Lua は動かせないので、まだ動いていても
	// 誤りとして終える。取り消しで止まったときのエラー（context canceled）も、時間切れの知らせに置き換える。
	// 時間切れと同時に最後まで動いた・stop を呼んだときは、その結果のほうを残す
	if !timer.Stop() && (end == nil || end.Kind == emulator.ScriptFailed) {
		end = p.failed(errNoFrame)
	}
	return b, end
}

func (p *Program) next() (machine.Buttons, *emulator.ScriptEnd) {
	if p.started {
		p.frames++
		for _, w := range p.watches {
			p.l.Push(w)
			err := p.l.PCall(0, 0, nil)
			if p.stopped {
				return 0, p.stopEnd()
			}
			if err != nil {
				return 0, p.failed(fmt.Errorf("failed to run lua watch: %w", err))
			}
		}
	}
	p.started = true
	st, err, vals := p.l.Resume(p.co, p.main)
	switch {
	case p.stopped:
		// pcall で stop のエラーを受け止めても、止める
		return 0, p.stopEnd()
	case err != nil:
		return 0, p.failed(fmt.Errorf("failed to run lua script: %w", err))
	case st == lua.ResumeOK:
		return 0, &emulator.ScriptEnd{Kind: emulator.ScriptFinished}
	}
	if len(vals) != 1 {
		return 0, p.failed(fmt.Errorf("failed to run lua script, coroutine.yield is not allowed; values: %v: %w", len(vals), errBadYield))
	}
	n, ok := vals[0].(lua.LNumber)
	if !ok {
		return 0, p.failed(fmt.Errorf("failed to run lua script, coroutine.yield is not allowed; value: %v: %w", vals[0], errBadYield))
	}
	return machine.Buttons(n), nil
}

// errBadYield は、フレームを進めるのではない yield が Go まで届いたときのエラー。スクリプトからは coroutine を隠しているので、
// prelude.lua の誤りでない限り起きない（念のための確かめ）。
var errBadYield = errors.New("unexpected yield from lua script")

func (p *Program) stopEnd() *emulator.ScriptEnd {
	return &emulator.ScriptEnd{Kind: emulator.ScriptStopped, Reason: p.stopMsg, Where: p.stopWhere}
}

func (p *Program) failed(err error) *emulator.ScriptEnd {
	if errors.Is(err, context.Canceled) || errors.Is(err, errNoFrame) {
		err = fmt.Errorf("failed to run lua script; timeout: %v: %w", p.opts.FrameTimeout, errNoFrame)
	}
	return &emulator.ScriptEnd{Kind: emulator.ScriptFailed, Err: err}
}

// Close は Lua の状態を捨てる（emulator.ScriptProgram）。
func (p *Program) Close() {
	if p.closed {
		return
	}
	p.closed = true
	p.cancel()
	p.l.Close()
}

// luaMask は press のボタン（"A"・{"RIGHT", "B"}・"-"）をボタンの組の数にする。誤りなら nil と理由を返す
// （prelude がスクリプトの行のエラーにする）。
func (p *Program) luaMask(l *lua.LState) int {
	var names []string
	switch v := l.Get(1).(type) {
	case lua.LString:
		names = []string{string(v)}
	case *lua.LTable:
		v.ForEach(func(_, item lua.LValue) {
			names = append(names, item.String())
		})
	default:
		return pushError(l, "buttons must be a string or a table of strings")
	}
	var bs machine.Buttons
	for _, name := range names {
		if name == "-" {
			continue
		}
		b, ok := emulator.ButtonByName(name)
		if !ok {
			return pushError(l, "unknown button: "+strconv.Quote(name))
		}
		bs = bs.With(b)
	}
	l.Push(lua.LNumber(bs))
	return 1
}

// luaCheckFrames はフレーム数が 0 以上の整数かを確かめて返す。誤りなら nil と理由を返す。
func luaCheckFrames(l *lua.LState) int {
	n, ok := l.Get(1).(lua.LNumber)
	if !ok || n < 0 || n != lua.LNumber(int(n)) {
		return pushError(l, "frames must be an integer of 0 or more")
	}
	l.Push(n)
	return 1
}

// pushError は nil と理由を返す（Lua の慣わしの誤りの返し方）。
func pushError(l *lua.LState, msg string) int {
	l.Push(lua.LNil)
	l.Push(lua.LString(msg))
	return 2
}

func (p *Program) luaHasScreen(l *lua.LState) int {
	l.Push(lua.LBool(p.screen != nil))
	return 1
}

// requireScreen は、まだ画面が無い（フレームを進めていない）とき Lua のエラーにする。画面があれば true。
func (p *Program) requireScreen(l *lua.LState) bool {
	if p.screen == nil {
		l.RaiseError("no screen yet; advance a frame with press or idle first")
		return false
	}
	return true
}

// at はスクリプトの座標（画面の左上が 0, 0）の点の色を返す。画面が無いか範囲の外なら Lua のエラーにする。
func (p *Program) at(l *lua.LState, x, y int) (r, g, b uint8) {
	if !p.requireScreen(l) {
		return 0, 0, 0
	}
	bounds := p.screen.Bounds()
	pt := image.Pt(bounds.Min.X+x, bounds.Min.Y+y)
	if !pt.In(bounds) {
		l.RaiseError("point is out of the screen; x: %d, y: %d, width: %d, height: %d", x, y, bounds.Dx(), bounds.Dy())
		return 0, 0, 0
	}
	cr, cg, cb, _ := p.screen.At(pt.X, pt.Y).RGBA()
	return uint8(cr >> 8), uint8(cg >> 8), uint8(cb >> 8)
}

func (p *Program) luaRGB(l *lua.LState) int {
	r, g, b := p.at(l, l.CheckInt(1), l.CheckInt(2))
	l.Push(lua.LNumber(r))
	l.Push(lua.LNumber(g))
	l.Push(lua.LNumber(b))
	return 3
}

// colorSpec はスクリプトが「#RRGGBB」で書いた色。
type colorSpec struct{ r, g, b uint8 }

// checkColor は n 番目の引数の色（「#RRGGBB」か「RRGGBB」）を読む。
func checkColor(l *lua.LState, n int) colorSpec {
	s := strings.TrimPrefix(l.CheckString(n), "#")
	v, err := strconv.ParseUint(s, 16, 32)
	if len(s) != 6 || err != nil {
		l.ArgError(n, "color must be #RRGGBB")
		return colorSpec{}
	}
	return colorSpec{uint8(v >> 16), uint8(v >> 8), uint8(v)}
}

// checkTolerance は n 番目の引数の許容幅（省くと 0）を読む。
func checkTolerance(l *lua.LState, n int) int {
	t := l.OptInt(n, 0)
	if t < 0 {
		l.ArgError(n, "tolerance must be 0 or more")
	}
	return t
}

func near(a, b uint8, tol int) bool {
	d := int(a) - int(b)
	return d <= tol && -d <= tol
}

func (c colorSpec) matches(r, g, b uint8, tol int) bool {
	return near(c.r, r, tol) && near(c.g, g, tol) && near(c.b, b, tol)
}

func (p *Program) luaIsColor(l *lua.LState) int {
	x, y := l.CheckInt(1), l.CheckInt(2)
	c := checkColor(l, 3)
	tol := checkTolerance(l, 4)
	r, g, b := p.at(l, x, y)
	l.Push(lua.LBool(c.matches(r, g, b, tol)))
	return 1
}

func (p *Program) luaColorRatio(l *lua.LState) int {
	x, y, w, h := l.CheckInt(1), l.CheckInt(2), l.CheckInt(3), l.CheckInt(4)
	c := checkColor(l, 5)
	tol := checkTolerance(l, 6)
	if w < 1 || h < 1 {
		l.ArgError(3, "width and height must be 1 or more")
		return 0
	}
	// 左上と右下の点を先に確かめて、範囲の外ならエラーにする（この 2 点が中なら四角全体が中）
	p.at(l, x, y)
	p.at(l, x+w-1, y+h-1)
	hit := 0
	for j := range h {
		for i := range w {
			r, g, b := p.at(l, x+i, y+j)
			if c.matches(r, g, b, tol) {
				hit++
			}
		}
	}
	l.Push(lua.LNumber(float64(hit) / float64(w*h)))
	return 1
}

// captureTypeName は capture が返す値（Lua の userdata）の metatable の名前（スクリプトの type() やエラーの表示用）。
// diff が capture の値かを確かめるのは、userdata の中身の Go の型で見る。
const captureTypeName = "capture"

// capturedScreen は capture で覚えた画面の四角の色。diff が、いまの画面の同じ四角と比べる。
type capturedScreen struct {
	x, y, w, h int
	pix        []uint8 // 左上から横に並べた点の R・G・B
}

// checkRect は n 番目からの引数の四角（x, y, 幅, 高さ）を読む。引数がひとつも無ければ画面全体。画面が無い・幅か高さが 1 未満・
// 範囲の外なら Lua のエラーにする。
func (p *Program) checkRect(l *lua.LState, n int) (x, y, w, h int) {
	if !p.requireScreen(l) {
		return 0, 0, 0, 0
	}
	if l.GetTop() < n {
		b := p.screen.Bounds()
		return 0, 0, b.Dx(), b.Dy()
	}
	x, y, w, h = l.CheckInt(n), l.CheckInt(n+1), l.CheckInt(n+2), l.CheckInt(n+3)
	if w < 1 || h < 1 {
		l.ArgError(n+2, "width and height must be 1 or more")
		return 0, 0, 0, 0
	}
	// 左上と右下の点を確かめて、範囲の外ならエラーにする（この 2 点が中なら四角全体が中）
	p.at(l, x, y)
	p.at(l, x+w-1, y+h-1)
	return x, y, w, h
}

func (p *Program) luaCapture(l *lua.LState) int {
	x, y, w, h := p.checkRect(l, 1)
	c := &capturedScreen{x: x, y: y, w: w, h: h, pix: make([]uint8, 0, w*h*3)}
	for j := range h {
		for i := range w {
			r, g, b := p.at(l, x+i, y+j)
			c.pix = append(c.pix, r, g, b)
		}
	}
	ud := l.NewUserData()
	ud.Value = c
	l.SetMetatable(ud, l.NewTypeMetatable(captureTypeName))
	l.Push(ud)
	return 1
}

func (p *Program) luaDiff(l *lua.LState) int {
	ud := l.CheckUserData(1)
	c, ok := ud.Value.(*capturedScreen)
	if !ok {
		l.ArgError(1, "must be a value returned by capture")
		return 0
	}
	tol := checkTolerance(l, 2)
	// dx, dy は、覚えた点がいまの画面でどれだけずれた所にあるはずか（右・下が正）。歩いて景色がスクロールしたかを見るのに使う
	dx, dy := l.OptInt(3, 0), l.OptInt(4, 0)
	// 覚えたあとで画面が小さくなり、四角がはみ出すようになっていたら（GB の ROM に替えたなど）、ここで範囲の外のエラーになる
	p.at(l, c.x+c.w-1, c.y+c.h-1)
	bounds := p.screen.Bounds()
	changed, compared := 0, 0
	for j := range c.h {
		for i := range c.w {
			// ずらした先が画面の外の点は比べない
			x, y := c.x+i+dx, c.y+j+dy
			if !image.Pt(bounds.Min.X+x, bounds.Min.Y+y).In(bounds) {
				continue
			}
			compared++
			r, g, b := p.at(l, x, y)
			k := (j*c.w + i) * 3 // pix の中の、この点の R の位置
			if !near(c.pix[k], r, tol) || !near(c.pix[k+1], g, tol) || !near(c.pix[k+2], b, tol) {
				changed++
			}
		}
	}
	ratio := 0.0
	if compared > 0 {
		ratio = float64(changed) / float64(compared)
	}
	l.Push(lua.LNumber(changed))
	l.Push(lua.LNumber(ratio))
	return 2
}

func (p *Program) luaWatch(l *lua.LState) int {
	p.watches = append(p.watches, l.CheckFunction(1))
	return 0
}

func (p *Program) luaStop(l *lua.LState) int {
	p.stopped = true
	p.stopMsg = l.OptString(1, "")
	p.stopWhere = where(l)
	l.RaiseError("stopped by script")
	return 0
}

// where は、呼んだ Lua のコードの場所（「play.lua:12」）を返す。pcall のような Go の関数を挟んでいれば、その先の Lua のコードを探す。
func where(l *lua.LState) string {
	for level := 1; level < 16; level++ {
		w := strings.TrimSuffix(l.Where(level), ":")
		if w != "" && !strings.HasPrefix(w, "[G]") {
			return w
		}
	}
	return ""
}

func (p *Program) luaLog(l *lua.LState) int {
	parts := make([]string, l.GetTop())
	for i := range parts {
		parts[i] = l.ToStringMeta(l.Get(i + 1)).String()
	}
	if p.opts.Log != nil {
		p.opts.Log(strings.Join(parts, "\t"))
	}
	return 0
}

func (p *Program) luaFrameCount(l *lua.LState) int {
	l.Push(lua.LNumber(p.frames))
	return 1
}

// luaRandom は Lua 5.1 の math.random と同じ引数を取る（引数なしで [0, 1)、m で [1, m]、m, n で [m, n] の整数）。
func (p *Program) luaRandom(l *lua.LState) int {
	switch l.GetTop() {
	case 0:
		l.Push(lua.LNumber(p.rnd.Float64()))
	case 1:
		m := l.CheckInt(1)
		if m < 1 {
			l.ArgError(1, "interval is empty")
			return 0
		}
		l.Push(lua.LNumber(1 + p.rnd.IntN(m)))
	default:
		m, n := l.CheckInt(1), l.CheckInt(2)
		if m > n {
			l.ArgError(2, "interval is empty")
			return 0
		}
		l.Push(lua.LNumber(m + p.rnd.IntN(n-m+1)))
	}
	return 1
}

func (p *Program) luaRandomSeed(l *lua.LState) int {
	seed := uint64(l.CheckInt64(1))
	p.rnd = rand.New(rand.NewPCG(seed, seed))
	return 0
}

// maxMatchImageSize は match の画像の幅と高さの上限。画面より大きい画像は画面に収まらないので、読み込む前に断る。
const maxMatchImageSize = 256

// loadMatchImage は match の画像 name を読む。読んだ画像は覚えておき、2 回目からは読まない。誤りは Lua のエラーにする。
func (p *Program) loadMatchImage(l *lua.LState, name string) *image.NRGBA {
	if img, ok := p.images[name]; ok {
		return img
	}
	if !validImagePath(name) {
		l.ArgError(1, "image must be a .png path relative to the script folder, without \"..\"")
		return nil
	}
	if p.opts.ReadFile == nil {
		l.RaiseError("failed to read image, files cannot be read in this script; image: %v", name)
		return nil
	}
	data, err := p.opts.ReadFile(name)
	if err != nil {
		l.RaiseError("failed to read image; image: %v: %v", name, err)
		return nil
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		l.RaiseError("failed to read image as png; image: %v: %v", name, err)
		return nil
	}
	if cfg.Width > maxMatchImageSize || cfg.Height > maxMatchImageSize {
		l.RaiseError("failed to read image, image is too large; image: %v, width: %d, height: %d, max: %d", name, cfg.Width, cfg.Height, maxMatchImageSize)
		return nil
	}
	src, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		l.RaiseError("failed to read image as png; image: %v: %v", name, err)
		return nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, src.Bounds().Dx(), src.Bounds().Dy()))
	draw.Draw(img, img.Bounds(), src, src.Bounds().Min, draw.Src)
	if p.images == nil {
		p.images = map[string]*image.NRGBA{}
	}
	p.images[name] = img
	return img
}

// validImagePath は、match の画像の名前がスクリプトのフォルダの中の .png を指すかを返す。フォルダの外（..）・絶対パス・
// 「\」と「:」・Windows の予約された名前（CON・NUL・COM1 など。拡張子が付いていてもデバイスとして開かれる）は、
// どの OS でも断る（同じスクリプトをどこでも同じように動かすため）。
func validImagePath(name string) bool {
	if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, `\:`) || !strings.EqualFold(path.Ext(name), ".png") {
		return false
	}
	for elem := range strings.SplitSeq(name, "/") {
		base := strings.ToUpper(strings.TrimRight(strings.SplitN(elem, ".", 2)[0], " "))
		switch {
		case base == "CON" || base == "PRN" || base == "AUX" || base == "NUL" || base == "CONIN$" || base == "CONOUT$":
			return false
		case len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '0' && base[3] <= '9':
			return false
		}
	}
	return true
}

// luaMatch は match(画像, x, y, 許容幅)。画像の左上を画面の (x, y) に重ね、画像の透明でない点がすべて許容幅の中で同じ色かを返す。
// 透明な点（アルファが 0）は比べない（文字の形だけを比べるときなど）。
func (p *Program) luaMatch(l *lua.LState) int {
	name := l.CheckString(1)
	x, y := l.CheckInt(2), l.CheckInt(3)
	tol := checkTolerance(l, 4)
	img := p.loadMatchImage(l, name)
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	// 左上と右下の点を先に確かめて、画面からはみ出すならエラーにする（この 2 点が中なら画像全体が中）
	p.at(l, x, y)
	p.at(l, x+w-1, y+h-1)
	for j := range h {
		for i := range w {
			c := img.NRGBAAt(i, j)
			if c.A == 0 {
				continue
			}
			r, g, b := p.at(l, x+i, y+j)
			if !(colorSpec{c.R, c.G, c.B}).matches(r, g, b, tol) {
				l.Push(lua.LFalse)
				return 1
			}
		}
	}
	l.Push(lua.LTrue)
	return 1
}
