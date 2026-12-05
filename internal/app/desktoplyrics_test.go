package app

import "testing"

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
