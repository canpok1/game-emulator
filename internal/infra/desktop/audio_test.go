package desktop

import (
	"encoding/binary"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/canpok1/game-emulator/internal/domain/machine"
)

func TestAudioQueueRead(t *testing.T) {
	t.Parallel()

	s := func(l, r float32) machine.StereoSample { return machine.StereoSample{L: l, R: r} }
	tests := []struct {
		name         string
		capacity     int
		writes       [][]machine.StereoSample
		readSamples  int
		want         []machine.StereoSample
		wantBuffered int
	}{
		{
			name:         "when enough samples are buffered, read them in order",
			capacity:     4,
			writes:       [][]machine.StereoSample{{s(0.1, 0.2), s(0.3, 0.4)}, {s(0.5, 0.6)}},
			readSamples:  2,
			want:         []machine.StereoSample{s(0.1, 0.2), s(0.3, 0.4)},
			wantBuffered: 1,
		},
		{
			name:         "when samples run short, fill with last sample",
			capacity:     4,
			writes:       [][]machine.StereoSample{{s(0.1, 0.2)}},
			readSamples:  3,
			want:         []machine.StereoSample{s(0.1, 0.2), s(0.1, 0.2), s(0.1, 0.2)},
			wantBuffered: 0,
		},
		{
			name:         "when nothing is written, fill with silence",
			capacity:     4,
			writes:       nil,
			readSamples:  2,
			want:         []machine.StereoSample{s(0, 0), s(0, 0)},
			wantBuffered: 0,
		},
		{
			name:         "when queue overflows, drop oldest samples",
			capacity:     2,
			writes:       [][]machine.StereoSample{{s(0.1, 0.1), s(0.2, 0.2), s(0.3, 0.3)}},
			readSamples:  2,
			want:         []machine.StereoSample{s(0.2, 0.2), s(0.3, 0.3)},
			wantBuffered: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			q := newAudioQueue(tt.capacity)
			for _, w := range tt.writes {
				q.Write(w)
			}
			p := make([]byte, tt.readSamples*bytesPerSample)
			n, err := q.Read(p)
			if err != nil || n != len(p) {
				t.Fatalf("wrong read\nwant:%d, <nil>\ngot :%d, %v", len(p), n, err)
			}
			var got []machine.StereoSample
			for i := range tt.readSamples {
				got = append(got, machine.StereoSample{
					L: math.Float32frombits(binary.LittleEndian.Uint32(p[i*bytesPerSample:])),
					R: math.Float32frombits(binary.LittleEndian.Uint32(p[i*bytesPerSample+4:])),
				})
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("wrong samples\nwant:%#v\ngot :%#v", tt.want, got)
			}
			if b := q.Buffered(); b != tt.wantBuffered {
				t.Errorf("wrong buffered\nwant:%d\ngot :%d", tt.wantBuffered, b)
			}
		})
	}
}

func TestAudioQueuePlaying(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		read      bool
		sinceRead time.Duration
		want      bool
	}{
		{
			name: "when never read, not playing",
			read: false,
			want: false,
		},
		{
			name:      "when read recently, playing",
			read:      true,
			sinceRead: audioReaderTimeout,
			want:      true,
		},
		{
			name:      "when not read for a while, not playing",
			read:      true,
			sinceRead: audioReaderTimeout + time.Millisecond,
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			now := time.Unix(0, 0)
			q := newAudioQueue(4)
			q.now = func() time.Time { return now }
			if tt.read {
				_, _ = q.Read(make([]byte, bytesPerSample))
			}
			now = now.Add(tt.sinceRead)
			if got := q.Playing(); got != tt.want {
				t.Errorf("wrong playing\nwant:%v\ngot :%v", tt.want, got)
			}
		})
	}
}

func TestAudioQueueClear(t *testing.T) {
	t.Parallel()

	q := newAudioQueue(4)
	q.Write([]machine.StereoSample{{L: 0.1, R: 0.2}, {L: 0.3, R: 0.4}})
	_, _ = q.Read(make([]byte, bytesPerSample))
	q.Clear()
	if got := q.Buffered(); got != 0 {
		t.Errorf("wrong buffered after clear\nwant:0\ngot :%d", got)
	}
	// 前の音の最後の値で埋めず、無音で埋める
	p := make([]byte, bytesPerSample)
	_, _ = q.Read(p)
	if want := make([]byte, bytesPerSample); !reflect.DeepEqual(p, want) {
		t.Errorf("wrong sample after clear\nwant:%v\ngot :%v", want, p)
	}
}
