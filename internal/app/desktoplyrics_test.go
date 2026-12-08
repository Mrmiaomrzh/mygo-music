package app

import (
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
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
