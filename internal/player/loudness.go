package player

import (
	"math"
	"sync"
)

// loudness measures how loud a song is as it plays, by EBU R128: the sound
// weighted as the ear hears it, in blocks of 400 ms every 100 ms, with the
// quiet blocks left out. It is what the player uses to even out songs a
// source gave no loudness for.
type loudness struct {
	mu    sync.Mutex
	rate  int
	shelf [2]biquad
	pass  [2]biquad
	// The 100 ms block being filled, and the blocks done, in mean square.
	sum   float64
	n     int
	sub   [4]float64
	subAt int
	// blocks holds the 400 ms blocks, one every 100 ms.
	blocks []float64
	peak   float64
	frames int64
}

// biquad is a second order filter, its state in z1 and z2.
type biquad struct {
	b0, b1, b2, a1, a2 float64
	z1, z2             float64
}

// run filters x.
func (b *biquad) run(x float64) float64 {
	y := b.b0*x + b.z1
	b.z1 = b.b1*x - b.a1*y + b.z2
	b.z2 = b.b2*x - b.a2*y
	return y
}

// reset clears the filter's state.
func (b *biquad) reset() { b.z1, b.z2 = 0, 0 }

// newLoudness measures at a sample rate.
func newLoudness(rate int) *loudness {
	l := &loudness{rate: max(rate, 1)}
	fs := float64(l.rate)
	sh, hp := kShelf(fs), kPass(fs)
	for c := range 2 {
		l.shelf[c], l.pass[c] = sh, hp
	}
	return l
}

// kShelf is EBU R128's high shelf, about +4 dB over 2 kHz.
func kShelf(fs float64) biquad {
	f0, gain, q := 1681.974450955533, 3.999843853973347, 0.7071752369554196
	k := math.Tan(math.Pi * f0 / fs)
	vh := math.Pow(10, gain/20)
	vb := math.Pow(vh, 0.4996667741545416)
	a0 := 1 + k/q + k*k
	return biquad{
		b0: (vh + vb*k/q + k*k) / a0,
		b1: 2 * (k*k - vh) / a0,
		b2: (vh - vb*k/q + k*k) / a0,
		a1: 2 * (k*k - 1) / a0,
		a2: (1 - k/q + k*k) / a0,
	}
}

// kPass is EBU R128's high pass, at about 38 Hz.
func kPass(fs float64) biquad {
	f0, q := 38.13547087602444, 0.5003270373238773
	k := math.Tan(math.Pi * f0 / fs)
	a0 := 1 + k/q + k*k
	return biquad{
		b0: 1 / a0,
		b1: -2 / a0,
		b2: 1 / a0,
		a1: 2 * (k*k - 1) / a0,
		a2: (1 - k/q + k*k) / a0,
	}
}

// feed adds stereo samples, -1 to 1, to what is measured.
func (l *loudness) feed(stereo []float32) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	n := l.rate / 10
	for i := 0; i+1 < len(stereo); i += 2 {
		for c, v := range [2]float32{stereo[i], stereo[i+1]} {
			x := float64(v)
			y := l.pass[c].run(l.shelf[c].run(x))
			l.sum += y * y
			if a := math.Abs(x); a > l.peak {
				l.peak = a
			}
		}
		l.n++
		l.frames++
		if l.n >= n {
			l.sub[l.subAt] = l.sum / float64(l.n)
			l.subAt = (l.subAt + 1) % len(l.sub)
			l.sum, l.n = 0, 0
			if l.subAt == 0 {
				var e float64
				for _, v := range l.sub {
					e += v
				}
				l.blocks = append(l.blocks, e/float64(len(l.sub)))
			}
		}
	}
}

// seek starts the filters again, as the song jumps: what came before is
// part of the song still, but the filters must not ring across the jump.
func (l *loudness) seek() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for c := range 2 {
		l.shelf[c].reset()
		l.pass[c].reset()
	}
	l.sum, l.n, l.subAt = 0, 0, 0
	l.sub = [4]float64{}
}

// integrated returns the song's loudness in LUFS, and its sample peak, once
// there is enough of it to say.
func (l *loudness) integrated() (lufs, peak float64, ok bool) {
	if l == nil {
		return 0, 0, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.blocks) < 4 {
		return 0, 0, false
	}
	// The blocks above the absolute gate.
	abs := make([]float64, 0, len(l.blocks))
	var sum float64
	for _, e := range l.blocks {
		if blockDB(e) > -70 {
			abs = append(abs, e)
			sum += e
		}
	}
	if len(abs) == 0 {
		return 0, 0, false
	}
	// And above the relative gate, 10 LU under the rest.
	gate := blockDB(sum/float64(len(abs))) - 10
	sum, n := 0.0, 0
	for _, e := range abs {
		if blockDB(e) > gate {
			sum += e
			n++
		}
	}
	if n == 0 {
		return 0, 0, false
	}
	return blockDB(sum / float64(n)), l.peak, true
}

// blockDB is a mean square as loudness, in LUFS: the offset of the K
// weighting, as R128 defines it.
func blockDB(e float64) float64 { return -0.691 + 10*math.Log10(max(e, 1e-12)) }
