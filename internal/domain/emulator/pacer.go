package emulator

import (
	"image"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// AudioOut は音の出力先（ポート）。インフラ層が実装する。
// Write はエミュレータの goroutine から、再生は別の goroutine から行われるので、実装は排他を自分で持つ。
type AudioOut interface {
	// Write はサンプルを再生の列の後ろに足す。待たずに戻る。
	Write(samples []machine.StereoSample)
	// Buffered は列にたまっていて、まだ再生していないサンプルの数を返す。
	Buffered() int
	// Playing は再生が進んでいるか（オーディオデバイスが動いていて、サンプルを取りに来ているか）を返す。
	Playing() bool
}

// Clock は今の時刻を返す（ポート）。テストでは進め方を決められる偽の時計を使う。
type Clock interface {
	Now() time.Time
}

// 音を鳴らしているときに目指す、列にたまっているサンプルの量（ハードのフレーム数で数える）。
// 下限を割ったら 2 フレーム、上限を超えたら 0 フレーム進める。オーディオデバイスはサンプルを数フレームぶんずつまとめて
// 取りに来るので、たまり具合はその幅で上下する。幅より狭くすると 0・2 フレームが増えて画面がかくつく。
const (
	audioLowFrames  = 1.0
	audioHighFrames = 4.0
)

// maxFramesPerTick は等速のときに 1 回のティックで進める最大のフレーム数（倍速では、これに倍率を掛ける）。処理が遅れたときに追いつこうとして、さらに遅れるのを防ぐ。
const maxFramesPerTick = 2

// maxWaitedFrames は、通信の相手を待ってフレームを進められなかったときに、次のティックへ残しておくフレーム数の上限（倍速では、これに倍率を掛ける）。
// 2 台のティックの時機はずれているので、1 回のティックで進めきれないことがよくある。残しておかないと、そのぶんずつ遅くなる。
const maxWaitedFrames = 6

// fastTickBudget は倍速のときに、1 回のティックでフレームを進める時間の目安。次の 1 フレームで過ぎそうなら、それを最後にする。
// PC の処理が倍率に追いつかないときに、1 回のティックが長くなって画面が固まるのを防ぎ、出せる速さまでで進める。
// 進め始めたフレームは途中でやめないので、ティックの間隔（約 16.7 ミリ秒）を少し超えることはある
// （超えないように手前でやめると、1 フレームが重い PC ではほとんど速くならないので、画面のなめらかさより速さを取る）。
const fastTickBudget = 12 * time.Millisecond

// owedEpsilon は経過時間から数えたフレーム数を切り捨てる前に足す値。ナノ秒の切り捨ての誤差を吸収する。
const owedEpsilon = 1e-6

// Pacer は、ウィンドウ版のティック（ebiten の Update。1 秒に 60 回）ごとに何フレーム進めるかを決め、
// ハードの実機の fps に速さを合わせる。
//   - 等速で、音を鳴らしているとき: 音の再生を時計にする。列にたまっている量が少なければ 2、多すぎれば 0、そのほかは 1 フレーム
//   - 等速で、音を鳴らしていないとき（オーディオデバイスが動いていない）: 経過時間と fps から決める
//   - 倍速のとき（SetSpeed）: 音を鳴らさず、経過時間と、fps に倍率を掛けたものから決める
type Pacer struct {
	audio           AudioOut // nil なら音なし
	clock           Clock
	fps             float64
	samplesPerFrame float64 // 1 フレームぶんのサンプル数
	speed           int     // 実機の何倍の速さで進めるか（1 以上）

	last time.Time // 経過時間で決めるとき、最後に Frames を呼んだ時刻。ゼロなら数え始めていない
	owed float64   // 経過時間で決めるとき、まだ進めていないフレーム数（1 未満の端数と、Tick が時間切れや通信の相手待ちで残したフレーム）
	// waited は、Tick が通信の相手を待って途中でやめてから、残したフレームをまだ進め終えていないか
	waited bool

	frameTime time.Duration // 倍速のとき、最近のティックで 1 フレームを進めるのにかかった時間の平均。次のティックの最初の見積もりにも使う（外れてもそのティックの中で直る）
}

// NewPacer は fps のハードの速さ合わせを作る。sampleRate はハードに渡したサンプルレート。audio が nil なら経過時間だけで決める。
func NewPacer(fps float64, sampleRate int, audio AudioOut, clock Clock) *Pacer {
	return &Pacer{
		audio:           audio,
		clock:           clock,
		fps:             fps,
		samplesPerFrame: float64(sampleRate) / fps,
		speed:           1,
	}
}

// SetSpeed は実機の何倍の速さで進めるかを決める（1 なら等速）。変わったときは経過時間を数え直す。同じ値なら何もしない。
func (p *Pacer) SetSpeed(speed int) {
	if speed == p.speed {
		return
	}
	p.speed = speed
	p.last = time.Time{}
}

// fast は倍速で進めているかを返す。
func (p *Pacer) fast() bool {
	return p.speed > 1
}

// Frames はこのティックで進めるフレーム数（0〜2。倍速ではその倍率を掛けた数まで）を返す。ティックごとに 1 回呼ぶ。
func (p *Pacer) Frames() int {
	if !p.fast() && p.audio != nil && p.audio.Playing() && p.samplesPerFrame > 0 {
		// 音で合わせているあいだは経過時間を数えない。音が止まったら、そこから数え直す
		p.last = time.Time{}
		buffered := float64(p.audio.Buffered()) / p.samplesPerFrame
		switch {
		case buffered < audioLowFrames:
			return maxFramesPerTick
		case buffered > audioHighFrames:
			return 0
		default:
			return 1
		}
	}
	return p.framesByClock()
}

// framesByClock は前回からの経過時間と、fps に倍率を掛けたもので進めるフレーム数を決める。
func (p *Pacer) framesByClock() int {
	now := p.clock.Now()
	if p.last.IsZero() {
		p.last = now
		p.owed = 0
		p.waited = false
		return 1
	}
	p.owed += now.Sub(p.last).Seconds() * p.fps * float64(p.speed)
	p.last = now
	// time.Duration はナノ秒で切り捨てるので、ちょうど 1 フレームの間隔でも 0.99999… になる。わずかに足してから切り捨てる
	n := int(p.owed + owedEpsilon)
	if limit := maxFramesPerTick * p.speed; n > limit {
		// 大きく遅れたとき（ウィンドウを動かしていた・止まっていたなど）は追いつこうとせず、数え直す。通信の相手を待っていたときは、少しずつ追いつく
		p.owed = 0
		if p.waited {
			p.owed = float64(min(n, maxWaitedFrames*p.speed) - limit)
		}
		return limit
	}
	p.waited = false
	if n < 0 {
		// 時計が戻ったときも数え直す
		p.owed = 0
		return 0
	}
	p.owed -= float64(n)
	return n
}

// Tick は Frames が決めた回数だけ step（App.StepInTick を包んだもの）を呼び、各フレームの音を AudioOut に渡す。
// 倍速のときは、次の 1 フレームで fastTickBudget を過ぎそうなら、それを最後にして、残りは次のティックへ回す（上限まで遅れていれば捨てる）。
// step の seen は、そのフレームの画面がウィンドウに出るか。最後の 1 フレームだけ true になる。
// 通信の相手を待っているとき（machine.Output.Waiting）も、そこでやめて残りを次のティックへ回す。
// 最後のフレームの画面を返す。1 フレームも進めなかったときと、ハードが画面を返さなかったときは nil を返す。
//
// 音は再生が進んでいるときだけ渡す。止まっているあいだに渡すと列にたまり、再生が戻ったときにたまった分を鳴らし終えるまで
// 進めなくなる（画面が止まり、音も遅れる）ため。倍速のときも、再生が追いつかずに同じことが起きるので渡さない（音は鳴らない）。
func (p *Pacer) Tick(step func(seen bool) machine.Output) *image.RGBA {
	var frame *image.RGBA
	frames := p.Frames()
	var start time.Time // 倍速のときだけ使う
	for i := range frames {
		last := i == frames-1
		if p.fast() {
			if i == 0 {
				start = p.clock.Now()
			}
			// 次の 1 フレームで時間を使い切りそうなら、それを画面に出してやめる
			if time.Duration(i+1)*p.frameTime >= fastTickBudget {
				last = true
			}
		}
		out := step(last)
		if out.Waiting {
			// 通信の相手を待っている。このフレームの続きと残りは、次のティックで進める（音で合わせているときは、たまった量を見て決め直す）
			p.owed += float64(frames - i)
			p.waited = true
			break
		}
		if p.fast() {
			p.frameTime = p.clock.Now().Sub(start) / time.Duration(i+1)
		}
		if !p.fast() && p.audio != nil && p.audio.Playing() {
			p.audio.Write(out.Audio)
		}
		if out.Frame != nil {
			frame = out.Frame
		}
		if last {
			// 時間切れで残したフレームは、次のティックで進める。上限まで遅れたとき（メニューを閉じた直後や、PC が追いつかないとき）は
			// framesByClock が数え直しているので、残さずに捨てる
			if frames < maxFramesPerTick*p.speed {
				p.owed += float64(frames - 1 - i)
			}
			break
		}
	}
	return frame
}
