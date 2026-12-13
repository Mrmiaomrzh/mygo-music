package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Lyrics settings update playback choices and survive reopening the settings.
func TestLyricsSettings(t *testing.T) {
	a := newTestApp()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settingsPage.Set("lyrics")
	a.npPane.Set(paneLyrics)
	tt := ui.NewTester(a.settingsView, 1000, 900)
	tt.Frame()
	clickSettingRole(t, tt, ui.RoleSwitch, "AMLL Lyrics")
	tt.Frame()
	clickSettingRole(t, tt, ui.RoleSwitch, "Use Stage by Default")
	tt.Frame()
	clickSettingRole(t, tt, ui.RoleSwitch, "Sparks")
	tt.Frame()
	clickSettingRole(t, tt, ui.RolePopUpButton, "Stage Style")
	if err := tt.Click("Chorus"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.DisableAMLL || !a.settings.LyricsStage || !a.settings.StageSparks || a.settings.StageStyle != "chorus" || a.npPane.Peek() != paneStage {
		t.Fatalf("settings: %+v pane=%d", a.settings, a.npPane.Peek())
	}
	b, err := os.ReadFile(a.settings.path)
	if err != nil {
		t.Fatal(err)
	}
	got := readSettings(b)
	if !got.DisableAMLL || !got.LyricsStage || !got.StageSparks || got.StageStyle != "chorus" {
		t.Fatalf("reloaded settings: %+v", got)
	}
}
