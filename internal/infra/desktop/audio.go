package desktop

import (
	"encoding/binary"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2/audio"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

// SampleRate はウィンドウ版で鳴らす音のサンプルレート（Hz）。ハードを作るときの machine.Options.SampleRate に渡す。
const SampleRate = 48000

// audioPlayerBufferSize は ebiten の Player が内部に持つバッファの長さ。小さいほど音の遅れが減るが、途切れやすくなる。
// Player はこの長さずつまとめてサンプルを取りに来るので、emulator.Pacer がたまり具合を見る幅もこれに合わせてある。
const audioPlayerBufferSize = time.Second / 30

// audioReaderTimeout はこの時間 Read が呼ばれていなければ、オーディオデバイスが動いていないとみなす長さ。
const audioReaderTimeout = 200 * time.Millisecond

// audioQueueCapacity は列にためておける最大のサンプル数（1 秒ぶん）。デバイスが止まっているあいだに入りきらない分は古いものから捨てる。
const audioQueueCapacity = SampleRate

// bytesPerSample は ebiten に渡す 1 サンプルぶんのバイト数（float32 のステレオ）。
const bytesPerSample = 8

// audioQueue はエミュレータの goroutine（Write）と ebiten の再生（Read）のあいだでサンプルを受け渡す列。
// emulator.AudioOut を実装する。
type audioQueue struct {
	mu sync.Mutex

	samples []machine.StereoSample // リングバッファの本体
	head    int                    // 次に読む位置
	size    int                    // たまっているサンプル数

	now      func() time.Time     // テストで差し替える
	lastRead time.Time            // 最後に Read が呼ばれた時刻
	last     machine.StereoSample // 最後に読んだサンプル。足りないときはこの値で埋める（0 で埋めるとプツッと鳴るため）
}

func newAudioQueue(capacity int) *audioQueue {
	return &audioQueue{samples: make([]machine.StereoSample, capacity), now: time.Now}
}

// Write はサンプルを列の後ろに足す。入りきらない分は古いものから捨てる。
func (q *audioQueue) Write(samples []machine.StereoSample) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, s := range samples {
		if q.size == len(q.samples) {
			q.head = (q.head + 1) % len(q.samples)
			q.size--
		}
		q.samples[(q.head+q.size)%len(q.samples)] = s
		q.size++
	}
}

// Clear はたまっているサンプルを捨てる（ROM を開き直したとき、前のゲームの音を鳴らさないため）。
func (q *audioQueue) Clear() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.head, q.size = 0, 0
	q.last = machine.StereoSample{}
}

// Buffered はたまっているサンプルの数を返す。
func (q *audioQueue) Buffered() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.size
}

// Playing は audioReaderTimeout 以内に Read が呼ばれたかを返す。
func (q *audioQueue) Playing() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return !q.lastRead.IsZero() && q.now().Sub(q.lastRead) <= audioReaderTimeout
}

// Read は io.Reader の実装。サンプルを float32 のステレオ（リトルエンディアン）にして p を埋める。
// たまっているサンプルが足りないときは、待たずに最後の値で埋める。
func (q *audioQueue) Read(p []byte) (int, error) {
	n := len(p) / bytesPerSample

	q.mu.Lock()
	defer q.mu.Unlock()
	q.lastRead = q.now()
	for i := range n {
		if q.size > 0 {
			q.last = q.samples[q.head]
			q.head = (q.head + 1) % len(q.samples)
			q.size--
		}
		binary.LittleEndian.PutUint32(p[i*bytesPerSample:], math.Float32bits(q.last.L))
		binary.LittleEndian.PutUint32(p[i*bytesPerSample+4:], math.Float32bits(q.last.R))
	}
	return n * bytesPerSample, nil
}

// startAudio は queue のサンプルを鳴らし始める。audio.Context はプロセスに 1 つしか作れないので、1 回だけ呼ぶ。
// オーディオデバイスはゲームループが始まってから開かれる。開けなかったときは ebiten がゲームループをエラーで止める
// （そのときは Options.DisableSound で音を止めて動かす）。デバイスが開けてもサンプルを取りに来ないあいだは
// queue の Playing が false になり、emulator.Pacer が経過時間で速さを合わせる。
func startAudio(queue *audioQueue) (*audio.Player, error) {
	ctx := audio.NewContext(SampleRate)
	player, err := ctx.NewPlayerF32(queue)
	if err != nil {
		return nil, fmt.Errorf("failed to create audio player: %w", err)
	}
	player.SetBufferSize(audioPlayerBufferSize)
	player.Play()
	return player, nil
}
