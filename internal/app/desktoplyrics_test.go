package app

import (
	"image"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

// TestDesktopLyricsColor checks a color is taken only when it is hex, as the
// window draws it, and that a bad one falls back to white instead of panicking.
func TestDesktopLyricsColor(t *testing.T) {
	for _, v := range []string{"#fff", "ffffff", "#FFFFFFFF", " #7ee0ff "} {
		if !hexColor(v) {
			t.Errorf("%q should be a color", v)
		}
	}
	for _, v := range []string{"", "#", "ggg", "#12345", "red", "#1234567"} {
		if hexColor(v) {
			t.Errorf("%q should not be a color", v)
		}
	}
	if got := desktopColor("nope"); got != desktopColor("#ffffff") {
		t.Fatalf("a bad color should be white, got %v", got)
	}
}

func TestDesktopLyricsWindowHasNoOpaqueBackground(t *testing.T) {
	a := newTestApp()
	d := &desktopLyrics{a: a}
	tt := ui.NewTester(d.view, 480, 160)
	if _, _, _, alpha := tt.Image().At(4, 4).RGBA(); alpha != 0 {
		t.Fatalf("the corner is opaque: alpha %d", alpha)
	}
}

func TestDesktopLyricsWindowSize(t *testing.T) {
	cases := []struct {
		w, h         float64
		wantW, wantH int
	}{
		{0, 0, 900, 160},
		{400, 80, 480, 120},
		{1200, 300, 1200, 300},
		{5000, 3000, 3840, 2160},
	}
	for _, c := range cases {
		s := &settings{DesktopLyricsWidth: c.w, DesktopLyricsHeight: c.h}
		w, h := desktopLyricsWindowSize(s)
		if w != c.wantW || h != c.wantH {
			t.Errorf("desktopLyricsWindowSize(%v, %v) = %v, %v, want %v, %v", c.w, c.h, w, h, c.wantW, c.wantH)
		}
	}
}

func TestDesktopLyricsGradient(t *testing.T) {
	from, to := style.Hex("#ff0000"), style.Hex("#0000ff")
	if got := desktopGradientColor(from, to, 0, 3); got != from {
		t.Errorf("the first rune is %v, want %v", got, from)
	}
	if got := desktopGradientColor(from, to, 2, 3); got != to {
		t.Errorf("the last rune is %v, want %v", got, to)
	}
	if mid := desktopGradientColor(from, to, 1, 3); mid == from || mid == to {
		t.Errorf("the middle rune is still an end: %v", mid)
	}
	if got := desktopGradientColor(from, to, 1, 1); got != from {
		t.Errorf("a line of one rune is %v, want %v", got, from)
	}
}

func TestDesktopLyricsColorHex(t *testing.T) {
	if got := colorHex(style.Hex("#123456")); got != "#123456" {
		t.Errorf("colorHex opaque = %q, want #123456", got)
	}
	if got := colorHex(style.Hex("#12345680")); got != "#12345680" {
		t.Errorf("colorHex translucent = %q, want #12345680", got)
	}
}

func TestPlayerBarTogglesDesktopLyrics(t *testing.T) {
	a := newTestApp()
	a.desktop = &desktopLyrics{a: a}
	a.settings.DesktopLyrics = false
	tt := ui.NewTester(a.view, 1180, 780)
	tt.Frame()
	label := T("Desktop Lyrics")
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if !a.settings.DesktopLyrics {
		t.Fatal("the desktop lyrics stayed hidden")
	}
	tt.Frame()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if a.settings.DesktopLyrics {
		t.Fatal("the desktop lyrics stayed shown")
	}
}

// TestDesktopLyricsSize checks the lyrics' type stays within what the window
// holds, and falls back when the setting is missing.
func TestDesktopLyricsSize(t *testing.T) {
	cases := []struct {
		in   float64
		want float32
	}{
		{0, 34},
		{10, 16},
		{34, 34},
		{80, 64},
	}
	for _, c := range cases {
		if got := desktopSize(c.in); got != c.want {
			t.Errorf("desktopSize(%v) = %v, want %v", c.in, got, c.want)
		}
	}
}

// TestDesktopLyricsShowLinesLoadedLater opens the desktop lyrics before their
// song has any, then gives it some: they must show, not the song's name. The
// window used to keep showing the song because it never read the lines again.
func TestDesktopLyricsShowLinesLoadedLater(t *testing.T) {
	a := newTestApp()
	a.settings.DesktopLyrics = true
	bump(a.settingsRev)
	a.pl.Cue([]music.Track{song("7", "宝船", "DOUDOU")})
	a.pl.Hold(time.Second)
	a.syncPlayer()
	d := &desktopLyrics{a: a}
	tt := ui.NewTester(d.view, 900, 160)
	settled(tt)
	if !tt.HasText("宝船") {
		t.Fatalf("no song before lyrics: %q", tt.Texts())
	}
	a.pl.SetLyrics(lyrics.Build("[00:00.00]hello world\n[00:10.00]next line\n", ""))
	a.syncPlayer()
	settled(tt)
	for _, want := range []string{"hello world", "next line"} {
		if !tt.HasText(want) {
			t.Errorf("no %q after the lyrics loaded: %q", want, tt.Texts())
		}
	}
}

// TestDesktopLyricsWordsLightAsTheSongMoves checks the karaoke lights the words
// sung as the position moves within a line, so a line lights smoothly instead
// of being redrawn only when the next one comes.
// TestDesktopLyricsWordsLightAsTheSongMoves checks the words light up as the
// song moves, in both the plain and the gradient look: a span's style is data,
// so the gradient's runs are built again instead of following a function.
func TestDesktopLyricsWordsLightAsTheSongMoves(t *testing.T) {
	for _, tc := range []struct {
		name     string
		gradient bool
	}{
		{"plain", false},
		{"gradient", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp()
			a.settings.DesktopLyrics = true
			a.settings.DesktopLyricsKaraoke = true
			a.settings.DesktopLyricsGradient = tc.gradient
			bump(a.settingsRev)
			a.pl.Cue([]music.Track{song("7", "宝船")})
			lines := lyrics.Build("[00:00.00]hello world\n[00:10.00]next line\n", "")
			lines[0].Words = lyrics.SpreadWords(lines[0].Text, 0, 10*time.Second)
			a.pl.SetLyrics(lines)
			a.syncPlayer()
			d := &desktopLyrics{a: a}
			tt := ui.NewTester(d.view, 900, 160)
			settled(tt)
			if d.sung == nil {
				t.Fatal("the view keeps no position for the karaoke")
			}
			unlit := litPixels(tt.Image())
			// The song is paused, so nothing moves the position back while the
			// words are asked to light up to it.
			d.sung.Set(9 * time.Second)
			tt.Frame()
			tt.Frame()
			if lit := litPixels(tt.Image()); lit <= unlit {
				t.Fatalf("%d lit pixels after the song moved, %d before", lit, unlit)
			}
		})
	}
}

// litPixels counts the pixels of a frame the lyrics light up.
func litPixels(img image.Image) int {
	const lit = 0xffff * 3 / 4
	n := 0
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a >= lit {
				n++
			}
		}
	}
	return n
}
