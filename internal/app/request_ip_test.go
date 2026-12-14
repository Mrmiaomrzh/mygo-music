package app

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/egress"
)

// Auto-detect fills in the address found on this computer and applies it.
func TestRequestIPAutoDetect(t *testing.T) {
	want := "2409:8a55:40cb:a1f1:c769:db91:49f1:b3b2"
	was := findRequestIP
	findRequestIP = func() string { return want }
	t.Cleanup(func() {
		findRequestIP = was
		egress.Set("")
	})
	a := newTestApp()
	a.settingsPage.Set("network")
	tt := ui.NewTester(a.settingsView, 780, 800)
	tt.Frame()
	if err := tt.Click("Auto-detect"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.RequestIP != want || !strings.Contains(a.toast.Peek(), want) {
		t.Fatalf("request IP %q, toast %q", a.settings.RequestIP, a.toast.Peek())
	}
}

// Auto-detect tells the listener when there is no public address to use, and
// leaves the setting as it was.
func TestRequestIPAutoDetectFindsNothing(t *testing.T) {
	was := findRequestIP
	findRequestIP = func() string { return "" }
	t.Cleanup(func() { findRequestIP = was })
	a := newTestApp()
	a.settings.RequestIP = "192.168.1.50"
	a.settingsPage.Set("network")
	tt := ui.NewTester(a.settingsView, 780, 800)
	tt.Frame()
	if err := tt.Click("Auto-detect"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.settings.RequestIP != "192.168.1.50" || a.toast.Peek() == "" {
		t.Fatalf("request IP %q, toast %q", a.settings.RequestIP, a.toast.Peek())
	}
}
