package player

import (
	"math"
	"testing"

	"mygo-music/internal/music"
)

// TestGainComesFromTheSourceOrHere checks which tracks start with their
// source's gain, and which are measured here instead, by the loudness mode.
func TestGainComesFromTheSourceOrHere(t *testing.T) {
	measured := &music.Stream{Gain: -6}
	unmeasured := &music.Stream{}
	for _, tc := range []struct {
		name        string
		mode        string
		normalize   bool
		st          *music.Stream
		wantGain    float64
		wantMeasure bool
	}{
		{"source", "source", true, measured, math.Pow(10, -2.0/20), false},
		{"analyze ignores the source", "analyze", true, measured, 1, true},
		{"analyze without a measurement", "analyze", true, unmeasured, 1, true},
		{"hybrid keeps the source's", "hybrid", true, measured, math.Pow(10, -2.0/20), false},
		{"hybrid measures what it has none of", "hybrid", true, unmeasured, 1, true},
		{"evening out off", "analyze", false, measured, 1, false},
	} {
		p := &Player{}
		p.Normalize = func() bool { return tc.normalize }
		p.Loudness = func() string { return tc.mode }
		if got := p.initialGain(tc.st); math.Abs(got-tc.wantGain) > 1e-9 {
			t.Errorf("%s: gain %v, want %v", tc.name, got, tc.wantGain)
		}
		if got := p.wantsAnalysis(tc.st); got != tc.wantMeasure {
			t.Errorf("%s: measured here %v, want %v", tc.name, got, tc.wantMeasure)
		}
	}
}
