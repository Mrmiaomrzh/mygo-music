package app

import (
	"runtime"
	"testing"

	"github.com/egoist/mygo/audio"
	"github.com/egoist/mygo/ui"
)

// Turning off the high-priority audio thread in Settings turns it off for the
// audio output too.
func TestHighPriorityAudioSetting(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows schedules its audio thread with MMCSS")
	}
	defer audio.SetHighPriority(true)
	a := newTestApp()
	a.settingsQuery.Set("priority")
	tt := ui.NewTester(a.settingsView, 780, 800)
	settled(tt)
	top, ok1 := tt.Find("High-Priority Audio Thread")
	bottom, ok2 := tt.Find("Windows schedules the audio thread at its priority for audio, so playback keeps time while the CPU is busy. Off, it is scheduled like other threads.")
	if !ok1 || !ok2 {
		t.Fatalf("not found: %q", tt.Texts())
	}
	was := a.settings.HighPriorityAudio
	tt.ClickAt(ui.Point{X: 780 - 28 - 16 - 12, Y: (top.Y + bottom.Y + bottom.H) / 2})
	tt.Frame()
	if a.settings.HighPriorityAudio == was {
		t.Error("the switch did nothing")
	}
	if audio.HighPriority() != a.settings.HighPriorityAudio {
		t.Error("the audio output didn't follow the setting")
	}
}
