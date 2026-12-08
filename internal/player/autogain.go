package player

import (
	"math"
	"sync"
	"time"
)

// autoGain follows how loud what decodes is, for a track that neither its
// source nor a measurement gave a gain for: the last few seconds of it, in
// short blocks, so that a quiet or a loud stretch is evened out without the
// gain pumping with the beat.
const (
	autoWindow    = 4 * time.Second
	autoBlockSpan = 100 * time.Millisecond
	autoFill      = time.Second

	// The loudness measured tracks are brought to, and how far up the gain
	// may go to reach it, or how far down.
	autoTargetDB  = float64(normTarget + normPreamp)
	autoGainMinDB = -12.0
	autoGainMaxDB = 6.0
	// The highest a sample peak may reach, in dBFS, and how quiet a stretch
	// is too quiet to raise the gain for.
	autoCeilingDB = -2.0
	autoSilenceDB = -50.0
)

// autoGain keeps the mean square and peak of the blocks decoded lately.
type autoGain struct {
	mu     sync.Mutex
	block  int // frames in a block
	sum    float64
	n      int
	peak   float64
	blocks []autoBlock // the last few, in a ring
	at     int
	filled int
}

type autoBlock struct {
	mean float64
	peak float64
}

func newAutoGain(rate int) *autoGain {
	n := max(1, int(autoWindow/autoBlockSpan))
	return &autoGain{block: max(1, rate/10), blocks: make([]autoBlock, n)}
}

// feed takes stereo samples decoded from where the stream is.
func (a *autoGain) feed(stereo []float32) {
	if a == nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for i := 0; i+1 < len(stereo); i += 2 {
		l, r := float64(stereo[i]), float64(stereo[i+1])
		a.sum += l*l + r*r
		a.n += 2
		p := math.Max(math.Abs(l), math.Abs(r))
		if p > a.peak {
			a.peak = p
		}
		if a.n >= a.block {
			a.push(a.sum/float64(a.n), a.peak)
			a.sum, a.n, a.peak = 0, 0, 0
		}
	}
}

func (a *autoGain) push(mean, peak float64) {
	a.blocks[a.at] = autoBlock{mean: mean, peak: peak}
	a.at = (a.at + 1) % len(a.blocks)
	a.filled = min(a.filled+1, len(a.blocks))
}

// seek starts measuring again where the stream landed: what was measured
// before says nothing of what plays now.
func (a *autoGain) seek() {
	if a == nil {
		return
	}
	a.mu.Lock()
	a.sum, a.n, a.peak = 0, 0, 0
	a.at, a.filled = 0, 0
	a.mu.Unlock()
}

// level returns the RMS and peak of the last few seconds, once there is
// enough of it to say.
func (a *autoGain) level() (rms, peak float64, ok bool) {
	if a == nil {
		return 0, 0, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.filled < max(1, int(autoFill/autoBlockSpan)) {
		return 0, 0, false
	}
	var sum, p float64
	for i := 0; i < a.filled; i++ {
		sum += a.blocks[i].mean
		if a.blocks[i].peak > p {
			p = a.blocks[i].peak
		}
	}
	return math.Sqrt(sum / float64(a.filled)), p, true
}

// autoGainFor is the gain that brings what plays to the loudness the others
// are brought to, by its RMS, and never so high that its peak would clip.
func autoGainFor(rms, peak float64) (float64, bool) {
	if !(rms > 0) || math.IsNaN(rms) || math.IsInf(rms, 0) {
		return 0, false
	}
	db := 20 * math.Log10(rms)
	if db < autoSilenceDB {
		return 0, false
	}
	g := math.Pow(10, (autoTargetDB-db)/20)
	g = min(max(g, math.Pow(10, autoGainMinDB/20)), math.Pow(10, autoGainMaxDB/20))
	if peak > 0 {
		g = min(g, math.Pow(10, autoCeilingDB/20)/peak)
	}
	if !(g > 0) || math.IsNaN(g) || math.IsInf(g, 0) {
		return 0, false
	}
	return g, true
}
