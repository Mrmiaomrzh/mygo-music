package player

import (
	"math"
	"testing"
)

// TestLoudnessMeasuresASine checks the R128 measure brings a 1 kHz sine at
// -20 dBFS, in both channels, to about -20 LUFS: the weighting is flat there,
// and the channels' powers add.
func TestLoudnessMeasuresASine(t *testing.T) {
	const rate = 48000
	l := newLoudness(rate)
	buf := make([]float32, 2*rate)
	phase := 0.0
	step := 2 * math.Pi * 1000 / rate
	for sec := 0; sec < 10; sec++ {
		for i := 0; i < len(buf); i += 2 {
			v := float32(0.1 * math.Sin(phase))
			buf[i], buf[i+1] = v, v
			phase += step
		}
		l.feed(buf)
	}
	lufs, peak, ok := l.integrated()
	if !ok {
		t.Fatal("not enough measured")
	}
	if math.Abs(lufs+20) > 1 {
		t.Errorf("loudness %.2f LUFS, want about -20", lufs)
	}
	if math.Abs(peak-0.1) > 0.001 {
		t.Errorf("peak %.4f, want 0.1", peak)
	}
}

// TestLoudnessGatesSilence checks silence is left out rather than pulling a
// song's loudness down, as R128's gates are for.
func TestLoudnessGatesSilence(t *testing.T) {
	const rate = 48000
	l := newLoudness(rate)
	loud := make([]float32, 2*rate)
	for i := 0; i < len(loud); i += 2 {
		v := float32(0.1 * math.Sin(2*math.Pi*1000*float64(i/2)/rate))
		loud[i], loud[i+1] = v, v
	}
	for range 5 {
		l.feed(loud)
	}
	quiet := make([]float32, 2*rate*5)
	l.feed(quiet)
	lufs, _, ok := l.integrated()
	if !ok {
		t.Fatal("not enough measured")
	}
	if math.Abs(lufs+20) > 1 {
		t.Errorf("silence moved loudness to %.2f LUFS, want about -20", lufs)
	}
}
