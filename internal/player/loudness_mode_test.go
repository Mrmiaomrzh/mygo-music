package player

import (
	"math"
	"path/filepath"
	"testing"

	"mygo-music/internal/music"
)

// TestGainComesFromTheSourceOrHere checks where a track's gain starts: a
// source's, a measurement kept from before, the level of what plays, or
// nowhere, by which of the three switches are on.
func TestGainComesFromTheSourceOrHere(t *testing.T) {
	measured := &music.Stream{Gain: -6}
	unmeasured := &music.Stream{}
	sentinel := &music.Stream{Gain: 0, Peak: 1}
	cache := NewLoudnessCache(filepath.Join(t.TempDir(), "loudness.json"))
	cache.Set(loudnessKey("src", "1", "high", "mp3", 100), Measurement{LUFS: -14, Peak: 0.5})
	track := &music.Track{Source: "src", ID: "1"}

	for _, tc := range []struct {
		name      string
		set       LoudnessSettings
		st        *music.Stream
		wantGain  float64
		wantFrom  gainOrigin
		wantMease bool
	}{
		{"off", LoudnessSettings{}, measured, 1, gainNone, false},
		{"source", LoudnessSettings{Source: true}, measured, math.Pow(10, -2.0/20), gainFromSource, false},
		{"source without data", LoudnessSettings{Source: true}, unmeasured, 1, gainNone, false},
		{"source sentinel is no data", LoudnessSettings{Source: true, Analyze: true}, sentinel, 1, gainNone, true},
		{"analyze keeps a measurement", LoudnessSettings{Analyze: true}, &music.Stream{Quality: "high", Type: "mp3", Size: 100}, measuredGain(-14, 0.5), gainFromMeasurement, false},
		{"analyze measure", LoudnessSettings{Analyze: true}, unmeasured, 1, gainNone, true},
		{"analyze and auto wait on auto", LoudnessSettings{Analyze: true, Auto: true}, unmeasured, 1, gainFromAuto, true},
		{"auto alone", LoudnessSettings{Auto: true}, unmeasured, 1, gainFromAuto, false},
		{"source wins over a measurement", LoudnessSettings{Source: true, Analyze: true}, measured, math.Pow(10, -2.0/20), gainFromSource, false},
	} {
		p := &Player{track: track, Measurements: cache, EvenOut: func() LoudnessSettings { return tc.set }}
		got, from, measure := p.planGain(tc.st)
		if math.Abs(got-tc.wantGain) > 1e-9 || from != tc.wantFrom || measure != tc.wantMease {
			t.Errorf("%s: got (%v, %v, %v), want (%v, %v, %v)", tc.name, got, from, measure, tc.wantGain, tc.wantFrom, tc.wantMease)
		}
	}
}

// TestLoudnessCache checks that a measurement survives a restart, and that
// the ones measured longest ago give way once the cache is full.
func TestLoudnessCache(t *testing.T) {
	path := filepath.Join(t.TempDir(), "loudness.json")
	key := loudnessKey("src", "1", "high", "mp3", 100)
	c := NewLoudnessCache(path)
	c.Set(key, Measurement{LUFS: -14, Peak: 0.5})
	if m, ok := c.Lookup(key); !ok || m.LUFS != -14 {
		t.Fatalf("kept %+v, %v", m, ok)
	}
	c.Flush()

	again := NewLoudnessCache(path)
	if m, ok := again.Lookup(key); !ok || m.Peak != 0.5 {
		t.Fatalf("read back %+v, %v", m, ok)
	}
	again.Set(key, Measurement{LUFS: 0, Peak: 0})
	if _, ok := again.Lookup(key); !ok {
		t.Fatal("an invalid measurement dropped the one it had")
	}

	small := newLoudnessCache("", 2)
	if small != nil {
		t.Fatal("a cache without a path")
	}
	small = newLoudnessCache(filepath.Join(t.TempDir(), "loudness.json"), 2)
	for _, k := range []string{"a", "b", "c"} {
		small.Set(k, Measurement{LUFS: -14, Peak: 0.5})
	}
	if _, ok := small.Lookup("a"); ok {
		t.Fatal("the oldest measurement was kept")
	}
	if _, ok := small.Lookup("c"); !ok {
		t.Fatal("the newest measurement was dropped")
	}
}

// TestAutoGain checks the level it takes of a second of sound, and the gain
// it makes of it, never past where the peaks would clip.
func TestAutoGain(t *testing.T) {
	a := newAutoGain(48000)
	if _, _, ok := a.level(); ok {
		t.Fatal("a level before there was a second of it")
	}
	stereo := make([]float32, 48000*2)
	for i := 0; i < 48000; i++ {
		v := float32(0.5 * math.Sin(2*math.Pi*1000*float64(i)/48000))
		stereo[2*i], stereo[2*i+1] = v, v
	}
	a.feed(stereo)
	rms, peak, ok := a.level()
	if !ok || math.Abs(rms-0.5/math.Sqrt2) > 0.01 || math.Abs(peak-0.5) > 0.01 {
		t.Fatalf("level %v, %v, %v", rms, peak, ok)
	}
	g, ok := autoGainFor(rms, peak)
	if want := math.Pow(10, (autoTargetDB-20*math.Log10(rms))/20); !ok || math.Abs(g-want) > 1e-9 {
		t.Fatalf("gain %v, %v, want %v", g, ok, want)
	}
	// A quiet stretch is lifted, but not past where its peaks would clip.
	if g, ok := autoGainFor(0.1, 1); !ok || math.Abs(g-math.Pow(10, autoCeilingDB/20)) > 1e-9 {
		t.Fatalf("gain %v, %v, want the ceiling", g, ok)
	}
	if _, ok := autoGainFor(0, 0); ok {
		t.Fatal("a gain for silence")
	}
	a.seek()
	if _, _, ok := a.level(); ok {
		t.Fatal("a level after seeking")
	}
}
