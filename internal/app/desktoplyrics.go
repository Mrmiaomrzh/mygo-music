package app

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

// desktopLyrics is the window that shows the lyrics of the song playing
// over the desktop, on top of other apps: the line sung, its translation,
// and the line after it. Unlocked, the pointer can drag it and its toolbar
// shows; locked, clicks go through to what is under it.
type desktopLyrics struct {
	a        *app
	win      *mygo.Window
	saveSize *time.Timer
}

const (
	desktopLyricsDefaultW = 900
	desktopLyricsDefaultH = 160
	desktopLyricsMinW     = 480
	desktopLyricsMinH     = 120
	desktopLyricsMaxW     = 3840
	desktopLyricsMaxH     = 2160
)

func desktopLyricsWindowSize(s *settings) (int, int) {
	w := s.DesktopLyricsWidth
	if w <= 0 {
		w = desktopLyricsDefaultW
	}
	h := s.DesktopLyricsHeight
	if h <= 0 {
		h = desktopLyricsDefaultH
	}
	return int(clampFloat(w, desktopLyricsMinW, desktopLyricsMaxW)), int(clampFloat(h, desktopLyricsMinH, desktopLyricsMaxH))
}

// newDesktopLyrics makes the desktop lyrics window, hidden until a song
// plays with them on.
func newDesktopLyrics(a *app) *desktopLyrics {
	d := &desktopLyrics{a: a}
	w, h := desktopLyricsWindowSize(&a.settings)
	x, y := d.defaultPlace(w, h)
	d.win = mygo.NewWindow(mygo.WindowOptions{
		Title:         T("Desktop Lyrics"),
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		DisableShadow: true,
		AlwaysOnTop:   true,
		SkipTaskbar:   true,
		Panel:         runtime.GOOS == "darwin",
		StateKey:      "desktop-lyrics",
		X:             x,
		Y:             y,
		Width:         w,
		Height:        h,
		Content:       ui.View(d.view),
	})
	d.win.OnClose(func(e *mygo.CloseEvent) {
		if a.quitting {
			return
		}
		e.PreventDefault()
		d.setEnabled(false)
	})
	d.win.SetMinimumSize(desktopLyricsMinW, desktopLyricsMinH)
	d.win.SetMaximumSize(desktopLyricsMaxW, desktopLyricsMaxH)
	d.win.OnResize(d.resized)
	stripDesktopLyricsFrame(d.win)
	d.win.SetIgnoreMouseEvents(true)
	mygo.Screen.OnDisplaysChanged(func() {
		d.ensureVisible()
		d.win.Invalidate()
	})
	d.apply()
	return d
}

func (d *desktopLyrics) resized() {
	if d == nil || d.win == nil {
		return
	}
	w, h := d.win.Size()
	w = int(clampFloat(float64(w), desktopLyricsMinW, desktopLyricsMaxW))
	h = int(clampFloat(float64(h), desktopLyricsMinH, desktopLyricsMaxH))
	s := &d.a.settings
	if s.DesktopLyricsWidth == float64(w) && s.DesktopLyricsHeight == float64(h) {
		return
	}
	s.DesktopLyricsWidth, s.DesktopLyricsHeight = float64(w), float64(h)
	d.win.Invalidate()
	d.keepSizeSoon()
}

func (d *desktopLyrics) keepSizeSoon() {
	if d.saveSize != nil {
		d.saveSize.Stop()
	}
	d.saveSize = time.AfterFunc(400*time.Millisecond, func() {
		d.a.post(func() {
			d.saveSize = nil
			if !d.a.quitting {
				d.a.settings.save()
			}
		})
	})
}

// defaultPlace is where the desktop lyrics first show: near the bottom of
// the display with the menu bar, centered.
func (d *desktopLyrics) defaultPlace(w, h int) (int, int) {
	disp := mygo.Screen.PrimaryDisplay()
	area := disp.WorkArea
	x := area.X + (area.Width-w)/2
	y := area.Y + area.Height - h - 72
	return x, y
}

// ensureVisible moves the window back onto a display if the one it was on
// is gone, as when a laptop is unplugged from its monitor.
func (d *desktopLyrics) ensureVisible() {
	if d.win == nil {
		return
	}
	b := d.win.Bounds()
	for _, disp := range mygo.Screen.Displays() {
		if b.X < disp.WorkArea.X+disp.WorkArea.Width && b.X+b.Width > disp.WorkArea.X &&
			b.Y < disp.WorkArea.Y+disp.WorkArea.Height && b.Y+b.Height > disp.WorkArea.Y {
			return
		}
	}
	x, y := d.defaultPlace(b.Width, b.Height)
	d.win.SetPosition(x, y)
}

// apply gives the window what the settings say, and shows or hides it as
// playback does.
func (d *desktopLyrics) apply() {
	if d == nil || d.win == nil {
		return
	}
	s := &d.a.settings
	w, h := desktopLyricsWindowSize(s)
	b := d.win.Bounds()
	if b.Width != w || b.Height != h {
		d.win.SetSize(w, h)
	}
	d.win.SetIgnoreMouseEvents(s.DesktopLyricsLocked)
	d.sync()
	d.win.Invalidate()
}

// sync shows the lyrics while a song plays, or while paused with the
// setting keeping them, and hides them when nothing plays.
func (d *desktopLyrics) sync() {
	if d == nil || d.win == nil {
		return
	}
	s := &d.a.settings
	tr := d.a.pl.Current()
	on := s.DesktopLyrics && tr != nil && (d.a.pl.Playing() || s.DesktopLyricsKeepPaused)
	if on == d.win.IsVisible() {
		if on {
			d.win.Invalidate()
		}
		return
	}
	if !on {
		d.win.Hide()
		return
	}
	d.ensureVisible()
	d.win.SetIgnoreMouseEvents(s.DesktopLyricsLocked)
	d.win.ShowInactive()
	d.win.Invalidate()
}

// setEnabled turns the desktop lyrics on or off, keeps it, and updates the
// menus that say which it is.
func (d *desktopLyrics) setEnabled(on bool) {
	if d == nil {
		return
	}
	d.a.settings.DesktopLyrics = on
	d.a.settings.save()
	d.apply()
	d.a.refreshDesktopMenus()
}

// setLocked lets clicks through the desktop lyrics, or takes them again.
func (d *desktopLyrics) setLocked(on bool) {
	if d == nil {
		return
	}
	d.a.settings.DesktopLyricsLocked = on
	d.a.settings.save()
	d.apply()
	d.a.refreshDesktopMenus()
}

// toggleEnabled shows or hides the desktop lyrics.
func (d *desktopLyrics) toggleEnabled() {
	if d != nil {
		d.setEnabled(!d.a.settings.DesktopLyrics)
	}
}

// toggleLocked locks or unlocks the desktop lyrics.
func (d *desktopLyrics) toggleLocked() {
	if d != nil {
		d.setLocked(!d.a.settings.DesktopLyricsLocked)
	}
}

// openSettings shows the desktop lyrics settings.
func (d *desktopLyrics) openSettings() {
	d.a.settingsPage = "desktop-lyrics"
	d.a.openSettings()
	if d.a.settingsWin != nil {
		d.a.settingsWin.Invalidate()
	}
}

// desktopLyricsLabel is the menu item that shows or hides the desktop
// lyrics, named for what it does now.
func (a *app) desktopLyricsLabel() string {
	if a.settings.DesktopLyrics {
		return T("Hide Desktop Lyrics")
	}
	return T("Show Desktop Lyrics")
}

// desktopLyricsLockLabel is the menu item that locks or unlocks the desktop
// lyrics, named for what it does now.
func (a *app) desktopLyricsLockLabel() string {
	if a.settings.DesktopLyricsLocked {
		return T("Unlock Desktop Lyrics")
	}
	return T("Lock Desktop Lyrics")
}

// refreshDesktopMenus makes the menu bar and the tray say whether the
// desktop lyrics show and are locked.
func (a *app) refreshDesktopMenus() {
	if a.win == nil {
		return
	}
	a.setMenu()
	a.refreshTray()
	a.redraw()
}

// view draws the desktop lyrics: the line sung, its translation, and the
// line after it, over a backdrop if one is wanted, with a toolbar while
// unlocked.
func (d *desktopLyrics) view(c *ui.Context) {
	a := d.a
	s := &a.settings
	tr := a.pl.Current()
	col := desktopColor(s.DesktopLyricsColor)
	align, textAlign := desktopAlign(s.DesktopLyricsAlign)

	root := c.Root().Background(ui.Transparent)
	root.Children(func() {
		if s.DesktopLyricsBackdrop > 0 {
			ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).
				Background(ui.RGBA(0, 0, 0, float32(clampFloat(s.DesktopLyricsBackdrop, 0, 0.85)))).
				Radius(18)
		}
		content := ui.Column(c).Fill().Padding(18, 28).Gap(6).Justify(ui.Center).AlignItems(align)
		content.DragWindow()
		if content.WindowDoubleClicked() {
			a.showMain()
			a.nowPlaying = true
			return
		}
		content.Children(func() {
			lines, _ := a.pl.Lyrics()
			pos := a.pl.Position()
			snap := lyrics.At(lines, pos)
			if tr == nil {
				return
			}
			if len(lines) == 0 {
				d.trackLine(c, tr, col, align)
				return
			}
			// Before the first line the first one shows, unlit.
			d.line(c, snap, col, textAlign)
			if s.DesktopLyricsTranslation && snap.Index >= 0 && snap.Current.Translation != "" {
				d.small(c, snap.Current.Translation, desktopTranslationSize, 0.72, col, textAlign)
			}
			if s.DesktopLyricsNext && snap.Next.Text != "" {
				d.small(c, snap.Next.Text, desktopNextSize, 0.32, col, textAlign)
			}
			// Follow the line sung, or the words of it, while it plays.
			if a.pl.Playing() {
				switch {
				case s.DesktopLyricsKaraoke && len(snap.Current.Words) > 0:
					c.After(40 * time.Millisecond)
				case snap.Index+1 < len(lines):
					if wait := lines[snap.Index+1].At - pos + 20*time.Millisecond; wait > 0 {
						c.After(wait)
					}
				}
			}
		})
		if !s.DesktopLyricsLocked && root.Hovered() {
			d.toolbar(c)
		}
	})
}

// line draws the line sung: lit word by word when karaoke is on, and
// otherwise whole. Before the first line, it shows it unlit.
func (d *desktopLyrics) line(c *ui.Context, snap lyrics.Snapshot, col ui.Color, textAlign ui.Align) {
	s := &d.a.settings
	size := desktopSize(s.DesktopLyricsSize)
	font := d.font()
	lang := lyrics.Lang([]lyrics.Line{snap.Current})
	if s.DesktopLyricsKaraoke && len(snap.Current.Words) > 0 {
		d.karaokeLine(c, snap, lang, font, size, col, textAlign)
		return
	}
	alpha := float32(1)
	c1 := col
	if snap.Index < 0 {
		alpha, c1 = 0.45, col.Alpha(0.45)
	}
	if s.DesktopLyricsGradient {
		d.gradientLine(c, snap.Current.Text, lang, size, 800, col, textAlign, alpha, false)
		return
	}
	e := ui.Text(c, snap.Current.Text).Lang(lang).Font(font).FontSize(size).FontWeight(800).
		LineHeight(1.2).TextColor(c1).TextAlign(textAlign).Width(d.textWidth())
	d.effects(e, col)
}

func (d *desktopLyrics) karaokeLine(c *ui.Context, snap lyrics.Snapshot, lang, font string, size float32, col ui.Color, textAlign ui.Align) {
	s := &d.a.settings
	if s.DesktopLyricsGradient {
		total := 0
		for _, w := range snap.Current.Words {
			total += len([]rune(w.Text))
		}
		if total == 0 {
			total = 1
		}
		var spans []ui.Span
		at := 0
		for wi, w := range snap.Current.Words {
			lit := float32(0.34 + 0.66*snap.Words[wi])
			for _, r := range w.Text {
				spans = append(spans, ui.Span{Text: string(r), Color: d.gradientColor(col, at, total).Alpha(lit)})
				at++
			}
		}
		e := ui.RichText(c, spans...).Lang(lang).Font(font).FontSize(size).FontWeight(800).LineHeight(1.2).
			TextAlign(textAlign).Width(d.textWidth())
		d.effects(e, col)
		return
	}
	e := ui.RichText(c).Lang(lang).Font(font).FontSize(size).FontWeight(800).LineHeight(1.2).
		TextAlign(textAlign).Width(d.textWidth())
	d.effects(e, col)
	e.Children(func() {
		for wi, w := range snap.Current.Words {
			ui.Text(c.Key(wi), w.Text).TextColor(col.Alpha(float32(0.34 + 0.66*snap.Words[wi])))
		}
	})
}

func (d *desktopLyrics) gradientLine(c *ui.Context, text, lang string, size float32, weight int, col ui.Color, textAlign ui.Align, alpha float32, single bool) {
	runes := []rune(text)
	spans := make([]ui.Span, len(runes))
	for i, r := range runes {
		spans[i] = ui.Span{Text: string(r), Color: d.gradientColor(col, i, len(runes)).Alpha(alpha)}
	}
	e := ui.RichText(c, spans...).Lang(lang).Font(d.font()).FontSize(size).FontWeight(weight).LineHeight(1.2).
		TextAlign(textAlign).Width(d.textWidth())
	if single {
		e = e.SingleLine()
	}
	d.effects(e, col)
}

// trackLine shows the song and who sings it, when there are no lyrics.
func (d *desktopLyrics) trackLine(c *ui.Context, tr *music.Track, col ui.Color, align ui.Align) {
	if d.a.settings.DesktopLyricsGradient {
		d.gradientLine(c, tr.Name, lyrics.Lang([]lyrics.Line{{Text: tr.Name}}), desktopSize(d.a.settings.DesktopLyricsSize), 700, col, align, 1, true)
	} else {
		e := ui.Text(c, tr.Name).Font(d.font()).FontSize(desktopSize(d.a.settings.DesktopLyricsSize)).FontWeight(700).
			TextColor(col).Width(d.textWidth()).SingleLine()
		d.effects(e, col)
	}
	if who := tr.ArtistNames(); who != "" {
		d.small(c, who, desktopTranslationSize, 0.55, col, ui.Center)
	}
}

// small is a line of the desktop lyrics under the one sung.
func (d *desktopLyrics) small(c *ui.Context, text string, size float32, alpha float32, col ui.Color, textAlign ui.Align) {
	if d.a.settings.DesktopLyricsGradient {
		d.gradientLine(c, text, lyrics.Lang([]lyrics.Line{{Text: text}}), size, 600, col, textAlign, alpha, true)
		return
	}
	e := ui.Text(c, text).Font(d.font()).FontSize(size).FontWeight(600).
		TextColor(col.Alpha(alpha)).TextAlign(textAlign).Width(d.textWidth()).SingleLine()
	d.effects(e, col)
}

// effects outlines and shades the type, as the settings say, so it stays
// readable over a bright or a dark wallpaper.
func (d *desktopLyrics) effects(e ui.Element, col ui.Color) ui.Element {
	s := &d.a.settings
	if s.DesktopLyricsStroke {
		e = e.TextStroke(2, ui.RGBA(0, 0, 0, 0.55))
	}
	if s.DesktopLyricsShadow {
		e = e.TextShadow(0, 2, 8, ui.RGBA(0, 0, 0, 0.45))
	}
	return e
}

// font is the family of the desktop lyrics: their own, or the app's.
func (d *desktopLyrics) font() string {
	if f := d.a.settings.DesktopLyricsFont; f != "" {
		return f
	}
	return d.a.settings.FontFamily
}

// textWidth is the room a line has in the window.
func (d *desktopLyrics) textWidth() float32 {
	w, _ := desktopLyricsWindowSize(&d.a.settings)
	return float32(w - 56)
}

// toolbar draws the lock, settings and close buttons of the unlocked
// window, over the lyrics.
func (d *desktopLyrics) toolbar(c *ui.Context) {
	ui.Row(c).Absolute().Top(8).Right(8).Padding(4).Gap(2).Radius(999).
		Background(ui.RGBA(0, 0, 0, 0.35)).Children(func() {
		b := iconButton(c, iconLock, 14, ui.RGBA(255, 255, 255, 0.9), T("Lock Desktop Lyrics"))
		if b.Clicked() {
			d.setLocked(true)
		}
		b = iconButton(c, iconSettings, 14, ui.RGBA(255, 255, 255, 0.9), T("Desktop Lyrics Settings…"))
		if b.Clicked() {
			d.openSettings()
		}
		b = iconButton(c, iconX, 14, ui.RGBA(255, 255, 255, 0.9), T("Hide Desktop Lyrics"))
		if b.Clicked() {
			d.setEnabled(false)
		}
	})
}

const (
	desktopTranslationSize = 20
	desktopNextSize        = 15
)

// desktopSizes are the sizes the lyrics can show at.
var desktopSizes = []struct {
	size  float64
	label string
}{
	{20, "20"},
	{24, "24"},
	{28, "28"},
	{34, "34"},
	{40, "40"},
	{48, "48"},
	{56, "56"},
}

// desktopColors are the colors the lyrics can show in.
var desktopColors = []struct {
	value string
	label string
}{
	{"#ffffff", "White"},
	{"#ffe066", "Yellow"},
	{"#7ee0ff", "Cyan"},
	{"#ff9ecb", "Pink"},
}

// desktopSize keeps the type of the lyrics within what the window holds.
func desktopSize(v float64) float32 {
	if v <= 0 {
		return 34
	}
	return float32(clampFloat(v, 16, 64))
}

// desktopAlign maps the setting to the layout's and the type's alignment.
func desktopAlign(v string) (ui.Align, ui.Align) {
	switch v {
	case "left":
		return ui.Start, ui.Start
	case "right":
		return ui.End, ui.End
	default:
		return ui.Center, ui.Center
	}
}

// desktopColor is the color of the lyrics, white if the setting isn't one.
func desktopColor(v string) ui.Color {
	if hexColor(v) {
		return ui.Hex(v)
	}
	return ui.Hex("#ffffff")
}

func desktopColor2(v string) ui.Color {
	if hexColor(v) {
		return ui.Hex(v)
	}
	return ui.Hex("#7ee0ff")
}

func colorHex(c ui.Color) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

func (d *desktopLyrics) gradientColor(col ui.Color, at, n int) ui.Color {
	if !d.a.settings.DesktopLyricsGradient {
		return col
	}
	return desktopGradientColor(col, desktopColor2(d.a.settings.DesktopLyricsColor2), at, n)
}

func desktopGradientColor(from, to ui.Color, at, n int) ui.Color {
	if n <= 1 {
		return from
	}
	t := clampFloat(float64(at)/float64(n-1), 0, 1)
	return from.MixOklab(to, float32(t))
}

func hexColor(v string) bool {
	h := strings.TrimPrefix(strings.TrimSpace(v), "#")
	if len(h) != 3 && len(h) != 4 && len(h) != 6 && len(h) != 8 {
		return false
	}
	for _, r := range h {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f', r >= 'A' && r <= 'F':
		default:
			return false
		}
	}
	return true
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
