//go:build windows

package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Turning the app's high-priority switch on and off raises and lowers the
// process's priority class.
func TestApplicationPrioritySetting(t *testing.T) {
	defer setApplicationPriority(false)
	a := newTestApp()
	a.settingsQuery.Set("priority")
	tt := ui.NewTester(a.settingsView, 780, 800)
	settled(tt)
	top, ok1 := tt.Find("High-Priority App")
	bottom, ok2 := tt.Find("Windows runs the app at high priority, ahead of most other work, so playback and the interface keep up while other programs are busy.")
	if !ok1 || !ok2 {
		t.Fatalf("not found: %q", tt.Texts())
	}
	click := func() {
		tt.ClickAt(ui.Point{X: 780 - 28 - 16 - 12, Y: (top.Y + bottom.Y + bottom.H) / 2})
		tt.Frame()
	}
	click()
	if !a.settings.HighPriorityApp {
		t.Error("the switch did not turn high priority on")
	}
	if got := processPriorityClass(); got != highPriorityClass {
		t.Errorf("process priority class %#x, want %#x", got, highPriorityClass)
	}
	click()
	if a.settings.HighPriorityApp {
		t.Error("the switch did not turn high priority off")
	}
	if got := processPriorityClass(); got != normalPriorityClass {
		t.Errorf("process priority class %#x, want %#x", got, normalPriorityClass)
	}
}
