package emulator

import (
	"context"
	"errors"
	"fmt"
	"image"
	"time"
)

// MinSnapshotInterval・MaxSnapshotInterval は Remote.StartSnapshots で画面を撮る間隔の下限と上限。
const (
	MinSnapshotInterval = 50 * time.Millisecond
	MaxSnapshotInterval = 10 * time.Second
)

// MaxSnapshots は Remote.TakeSnapshots が返す画面の枚数の上限。
const MaxSnapshots = 16

// keptSnapshots は撮りためておく画面の枚数の上限。超えたら 1 枚おきに捨て、撮る間隔を 2 倍にする（間隔をそろえたまま、
// 長い操作でも覚えておく枚数を抑えるため）。MaxSnapshots より多くして、返すときに均等に選べるようにする。
const keptSnapshots = 4 * MaxSnapshots

// errSnapshotInterval は画面を撮る間隔が範囲の外のときのエラー。
var errSnapshotInterval = errors.New("snapshot interval is out of range")

// Snapshot は操作のあいだに撮ったゲームの画面 1 枚。
type Snapshot struct {
	// Frame は撮り始めてから何フレーム目の画面か（1 から数える）。
	Frame int
	// Image は画面の写し。
	Image *image.RGBA
}

// snapshotRecorder は、撮り始めてから every フレームごとに画面を写して覚える（Remote.mu で守る）。
type snapshotRecorder struct {
	every int // 何フレームごとに撮るか。覚えた枚数が keptSnapshots を超えるたびに 2 倍にする
	count int // 撮り始めてから進めたフレームの数
	drawn int // 最後に画面を描いたのが何フレーム目か（画面を省いたフレームは数えない）。まだ描いていなければ 0
	shots []Snapshot
}

// nextTaken は、次に数えるフレームが撮るフレームか。
func (s *snapshotRecorder) nextTaken() bool {
	return (s.count+1)%s.every == 0
}

// add は 1 フレーム進めたことを数え、撮るフレームなら img（Remote が写した最新の画面）の写しを覚える。
// img が nil（画面を省いた・写していない・リセットした直後）のフレームは数えるだけにする。フレームは撮り始めから数えた番号のまま
// 覚えるので、間隔を 2 倍にしても Frame%every で残すものを選べる。
func (s *snapshotRecorder) add(img *image.RGBA) {
	s.count++
	if img == nil {
		return
	}
	s.drawn = s.count
	if s.count%s.every != 0 {
		return
	}
	s.shots = append(s.shots, Snapshot{Frame: s.count, Image: cloneRGBA(img)})
	if len(s.shots) > keptSnapshots {
		s.every *= 2
		kept := s.shots[:0]
		for _, sh := range s.shots {
			if sh.Frame%s.every == 0 {
				kept = append(kept, sh)
			}
		}
		s.shots = kept
	}
}

// cloneRGBA は img（SubImage でもよい）の写しを、左上を (0, 0) にして返す。
func cloneRGBA(img *image.RGBA) *image.RGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		i := img.PixOffset(img.Rect.Min.X, img.Rect.Min.Y+y)
		copy(out.Pix[y*out.Stride:], img.Pix[i:i+w*4])
	}
	return out
}

// StartSnapshots は、次に描くフレームから interval ごとにゲームの画面を撮り始める（interval はハードのフレーム数に直す）。
// press_buttons や play_script のあいだの様子を、終わったあとの画面だけでなく見られるようにするため。人もボタンを押しながら
// 画面を見続けているので、人にできないことではない。撮ったものは TakeSnapshots で受け取る。前に撮り始めたものは捨てる。
func (r *Remote) StartSnapshots(ctx context.Context, interval time.Duration) error {
	if interval < MinSnapshotInterval || interval > MaxSnapshotInterval {
		return fmt.Errorf("failed to start snapshots; interval: %v, min: %v, max: %v: %w", interval, MinSnapshotInterval, MaxSnapshotInterval, errSnapshotInterval)
	}
	return r.do(ctx, func(a *App) error {
		if a.session == nil {
			return fmt.Errorf("failed to start snapshots: %w", errRemoteNotRunning)
		}
		every := durationToFrames(interval, a.session.Machine().Info().FPS)
		r.mu.Lock()
		defer r.mu.Unlock()
		r.snaps = &snapshotRecorder{every: every}
		return nil
	})
}

// TakeSnapshots は撮るのをやめ、StartSnapshots から撮った画面を古い順に返す。MaxSnapshots 枚を超えるときは均等に選ぶ。
// 最後の 1 枚は、いちばん最後に描いた画面にする（撮るフレームでなくても足す。画面をまだ写していなければ足さない）。
// 撮り始めていなければ nil を返す。操作が失敗したときは、戻り値を捨てて撮るのをやめるためにも呼ぶ。
func (r *Remote) TakeSnapshots() []Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.snaps
	r.snaps = nil
	if s == nil {
		return nil
	}
	shots := s.shots
	if r.screen != nil && s.drawn > 0 && (len(shots) == 0 || shots[len(shots)-1].Frame != s.drawn) {
		shots = append(shots, Snapshot{Frame: s.drawn, Image: cloneRGBA(r.screen)})
	}
	return pickEvenly(shots, MaxSnapshots)
}

// pickEvenly は shots から、最初と最後を含めて n 枚を均等に選ぶ。n 枚以下ならそのまま返す。
func pickEvenly(shots []Snapshot, n int) []Snapshot {
	if len(shots) <= n {
		return shots
	}
	out := make([]Snapshot, n)
	for i := range n {
		out[i] = shots[i*(len(shots)-1)/(n-1)]
	}
	return out
}
