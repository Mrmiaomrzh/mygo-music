package app

import (
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// maxFontFile is the largest font the app reads, beyond any font there is.
const maxFontFile = 64 << 20

// uiScales are the sizes the app's content can show, by percentage.
var uiScales = []struct {
	scale float64
	label string
}{
	{0.9, "90%"},
	{1, "100%"},
	{1.1, "110%"},
	{1.25, "125%"},
	{1.5, "150%"},
}

// loadFont registers the font the listener imported, before the windows
// are made: what FontFamily names reads from the first draw.
func (s settings) loadFont() {
	if s.FontFile == "" || s.FontFamily == "" {
		return
	}
	b, err := os.ReadFile(s.FontFile)
	if err != nil {
		log.Printf("font %s: %v", s.FontFile, err)
		return
	}
	if err := ui.RegisterFont(b, s.FontFamily); err != nil {
		log.Printf("font %s: %v", s.FontFile, err)
	}
}

// zoom is how large the content shows, kept within what SetZoom takes.
func (s settings) zoom() float32 {
	z := float32(s.UIScale)
	if z == 0 {
		return 1
	}
	return min(max(z, 0.5), 2)
}

// pickFont asks the listener for a font file with a native dialog, on a
// goroutine, for it blocks; tests replace it.
var pickFont = func(a *app, got func(string)) {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      a.win,
			Title:       T("Choose a Font"),
			ButtonLabel: T("Import"),
			Filters: []mygo.FileFilter{{
				Name:       T("Font Files"),
				Extensions: []string{"ttf", "otf", "ttc", "otc"},
				MIMETypes:  []string{"font/*"},
			}},
		})
		if err == nil && len(paths) > 0 {
			a.post(func() { got(paths[0]) })
		}
	}()
}

// importFont registers a font file, keeps a copy of it with the settings, and
// makes it the app's family. Called on the main thread.
func (a *app) importFont(path string) {
	info, err := os.Stat(path)
	if err != nil || info.Size() > maxFontFile {
		a.fontFailed(T("That font couldn't be read"))
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		a.fontFailed(T("That font couldn't be read"))
		return
	}
	family := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	if family == "" {
		family = T("Custom")
	}
	dir := a.fontDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		a.fontFailed(T("That font couldn't be kept"))
		return
	}
	kept := filepath.Join(dir, family+filepath.Ext(path))
	if err := os.WriteFile(kept, b, 0o600); err != nil {
		a.fontFailed(T("That font couldn't be kept"))
		return
	}
	if err := ui.RegisterFont(b, family); err != nil {
		os.Remove(kept)
		a.fontFailed(T("That file isn't a font the app can use"))
		return
	}
	a.settings.FontFamily = family
	a.settings.FontFile = kept
	a.toast.Set(Tf("Font %s is ready", family))
	a.changed()
}

// fontDir is where imported fonts are kept, beside the settings.
func (a *app) fontDir() string {
	if a.settings.path != "" {
		return filepath.Join(filepath.Dir(a.settings.path), "fonts")
	}
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
		return filepath.Join(dir, "fonts")
	}
	return filepath.Join(os.TempDir(), "mygo-music-fonts")
}

// fontFailed says why an import didn't work, in the settings window.
func (a *app) fontFailed(why string) {
	a.toast.Set(why)
	a.redraw()
}
