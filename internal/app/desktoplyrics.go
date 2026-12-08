package app

import (
	"fmt"
	"runtime"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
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
	// sung is the position the karaoke colors follow. The view keeps it in
	// step with playback; a test moves it to move the song on.
	sung *ui.Signal[time.Duration]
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
	bump(d.a.settingsRev)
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
	d.a.settingsPage.Set("desktop-lyrics")
	d.a.openSettings()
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
// unlocked. It runs once: what it shows follows the signals the player keeps.
func (d *desktopLyrics) view() {
	c := ui.Current()
	a := d.a
	root := c.Root().Style(style.Background(style.Transparent))
	hovered := ui.NewSignal(false)
	root.OnHover(func(in bool) { hovered.Set(in) })
	root.OnWindowDoubleClick(func() {
		a.showMain()
		a.nowPlaying.Set(true)
	})
	// pos follows playback closely, and line changes when the line sung does,
	// so the karaoke colors light word by word without the line being rebuilt,
	// and the view only waits on line to rebuild it.
	pos := ui.NewSignal(a.pl.Position())
	d.sung = pos
	line := ui.NewSignal(-1)
	refresh := func() {
		p := a.pl.Position()
		lines, _ := a.pl.Lyrics()
		pos.Set(p)
		line.Set(lyrics.Index(lines, p))
	}
	// stopClock cancels the tick, if one waits.
	var stopClock func()
	stop := func() {
		if stopClock != nil {
			stopClock()
			stopClock = nil
		}
	}
	ui.Watch(func() bool {
		a.settingsRev.Get()
		return a.ps.playing.Get() && a.settings.DesktopLyrics
	}, func(live, _ bool) {
		refresh()
		stop()
		if !live {
			return
		}
		var schedule func()
		schedule = func() {
			refresh()
			if !a.pl.Playing() {
				return
			}
			stopClock = c.After(50*time.Millisecond, schedule)
		}
		schedule()
	})
	ui.OnCleanup(stop)
	// A seek while paused moves the line sung too.
	ui.Watch(func() int { return a.ps.seekRev.Get() }, func(int, int) {
		refresh()
	})
	root.Children(func() {
		// The backdrop and the lyrics follow the settings and the song.
		ui.Dynamic(func() {
			a.settingsRev.Get()
			// Lyrics that load after the window shows must reach it, so read
			// the revision before their lines are looked at.
			_ = a.ps.lyricsRev.Get()
			_ = line.Get()
			s := &a.settings
			if s.DesktopLyricsBackdrop > 0 {
				ui.Box().Style(
					style.Position(style.Absolute), style.Top(0), style.Left(0), style.Right(0), style.Bottom(0),
					style.Background(style.RGBA(0, 0, 0, float32(clampFloat(s.DesktopLyricsBackdrop, 0, 0.85)))),
					style.Radius(18),
				)
			}
			align, textAlign := desktopAlign(s.DesktopLyricsAlign)
			content := ui.Column().Style(
				style.Width(style.Fill), style.Height(style.Fill),
				style.Padding(18, 28), style.Gap(6),
				style.Justify(style.Center), style.Align(align),
			)
			content.DragWindow()
			content.Children(func() {
				tr := a.ps.track.Get()
				if tr == nil {
					return
				}
				col := desktopColor(s.DesktopLyricsColor)
				lines, _ := a.pl.Lyrics()
				if len(lines) == 0 {
					d.trackLine(tr, col, textAlign)
					return
				}
				snap := lyrics.At(lines, pos.Peek())
				// Before the first line the first one shows, unlit.
				d.line(snap, pos, col, textAlign)
				if s.DesktopLyricsTranslation && snap.Index >= 0 && snap.Current.Translation != "" {
					d.small(snap.Current.Translation, desktopTranslationSize, 0.72, col, textAlign)
				}
				if s.DesktopLyricsNext && snap.Next.Text != "" {
					d.small(snap.Next.Text, desktopNextSize, 0.32, col, textAlign)
				}
			})
		})
		// The toolbar shows while the pointer is over the lyrics, unlocked.
		ui.Dynamic(func() {
			a.settingsRev.Get()
			if hovered.Get() && !a.settings.DesktopLyricsLocked {
				d.toolbar()
			}
		})
	})
}

// line draws the line sung: lit word by word when karaoke is on, and
// otherwise whole. Before the first line, it shows it unlit.
func (d *desktopLyrics) line(snap lyrics.Snapshot, pos *ui.Signal[time.Duration], col style.Color, textAlign style.Alignment) {
	s := &d.a.settings
	size := desktopSize(s.DesktopLyricsSize)
	font := d.font()
	lang := lyrics.Lang([]lyrics.Line{snap.Current})
	if s.DesktopLyricsKaraoke && len(snap.Current.Words) > 0 {
		d.karaokeLine(snap, pos, lang, font, size, col, textAlign)
		return
	}
	alpha := float32(1)
	c1 := col
	if snap.Index < 0 {
		alpha, c1 = 0.45, col.Alpha(0.45)
	}
	if s.DesktopLyricsGradient {
		d.gradientLine(snap.Current.Text, lang, size, 800, col, textAlign, alpha, false)
		return
	}
	e := ui.Text(snap.Current.Text).Lang(lang).Style(
		style.Font(font), style.FontSize(size), style.FontWeight(800),
		style.LineHeight(1.2), style.TextColor(c1), style.TextAlign(textAlign), style.Width(style.Fill),
	)
	d.effects(e)
}

// karaokeWord is how lit a word of the line sung is at pos, 0 to 1.
func karaokeWord(w lyrics.Word, pos time.Duration) float32 {
	if d := w.End - w.Start; d > 0 {
		return float32(clampFloat(float64(pos-w.Start)/float64(d), 0, 1))
	}
	if pos >= w.Start {
		return 1
	}
	return 0
}

// karaokeLine draws the line sung with each word lit as it is sung: the
// colors follow pos, so the line lights smoothly without being rebuilt.
func (d *desktopLyrics) karaokeLine(snap lyrics.Snapshot, pos *ui.Signal[time.Duration], lang, font string, size float32, col style.Color, textAlign style.Alignment) {
	s := &d.a.settings
	words := snap.Current.Words
	lit := func(w lyrics.Word) style.Color {
		return col.Alpha(0.34 + 0.66*karaokeWord(w, pos.Get()))
	}
	if s.DesktopLyricsGradient {
		total := 0
		for _, w := range words {
			total += len([]rune(w.Text))
		}
		if total == 0 {
			total = 1
		}
		// A span's style is data, which cannot hold a function, so the runs
		// are built again as pos moves. The text and its fonts stay the same,
		// so the runs only repaint, keeping the shape and the selection.
		spans := func() []ui.Span {
			p := pos.Get()
			out := make([]ui.Span, 0, total)
			at := 0
			for _, w := range words {
				for _, r := range w.Text {
					out = append(out, ui.Span{Text: string(r), Style: style.TextColor(d.gradientColor(col, at, total).Alpha(0.34 + 0.66*karaokeWord(w, p)))})
					at++
				}
			}
			return out
		}
		e := ui.Spans(spans).Lang(lang).Style(
			style.Font(font), style.FontSize(size), style.FontWeight(800),
			style.LineHeight(1.2), style.TextAlign(textAlign), style.Width(style.Fill),
		)
		d.effects(e)
		return
	}
	e := ui.RichText(func() {
		for _, w := range words {
			word := w
			ui.Text(word.Text).Style(style.TextColor(func() style.Color {
				return lit(word)
			}))
		}
	}).Lang(lang).Style(
		style.Font(font), style.FontSize(size), style.FontWeight(800),
		style.LineHeight(1.2), style.TextAlign(textAlign), style.Width(style.Fill),
	)
	d.effects(e)
}

func (d *desktopLyrics) gradientLine(text, lang string, size float32, weight int, col style.Color, textAlign style.Alignment, alpha float32, single bool) {
	runes := []rune(text)
	spans := make([]ui.Span, len(runes))
	for i, r := range runes {
		spans[i] = ui.Span{Text: string(r), Style: style.TextColor(d.gradientColor(col, i, len(runes)).Alpha(alpha))}
	}
	e := ui.Spans(spans).Lang(lang).Style(
		style.Font(d.font()), style.FontSize(size), style.FontWeight(style.Weight(weight)),
		style.LineHeight(1.2), style.TextAlign(textAlign), style.Width(style.Fill),
		style.SingleLine(single),
	)
	d.effects(e)
}

// trackLine shows the song and who sings it, when there are no lyrics.
func (d *desktopLyrics) trackLine(tr *music.Track, col style.Color, textAlign style.Alignment) {
	s := &d.a.settings
	size := desktopSize(s.DesktopLyricsSize)
	if s.DesktopLyricsGradient {
		d.gradientLine(tr.Name, lyrics.Lang([]lyrics.Line{{Text: tr.Name}}), size, 700, col, textAlign, 1, true)
	} else {
		e := ui.Text(tr.Name).Style(
			style.Font(d.font()), style.FontSize(size), style.FontWeight(700),
			style.TextColor(col), style.Width(style.Fill), style.SingleLine(true),
		)
		d.effects(e)
	}
	if who := tr.ArtistNames(); who != "" {
		d.small(who, desktopTranslationSize, 0.55, col, style.Center)
	}
}

// small is a line of the desktop lyrics under the one sung.
func (d *desktopLyrics) small(text string, size float32, alpha float32, col style.Color, textAlign style.Alignment) {
	if d.a.settings.DesktopLyricsGradient {
		d.gradientLine(text, lyrics.Lang([]lyrics.Line{{Text: text}}), size, 600, col, textAlign, alpha, true)
		return
	}
	e := ui.Text(text).Style(
		style.Font(d.font()), style.FontSize(size), style.FontWeight(600),
		style.TextColor(col.Alpha(alpha)), style.TextAlign(textAlign),
		style.Width(style.Fill), style.SingleLine(true),
	)
	d.effects(e)
}

// effects outlines and shades the type, as the settings say, so it stays
// readable over a bright or a dark wallpaper.
func (d *desktopLyrics) effects(e ui.Element) {
	s := &d.a.settings
	if s.DesktopLyricsStroke {
		e.Style(ui.TextStroke(2, style.RGBA(0, 0, 0, 0.55)))
	}
	if s.DesktopLyricsShadow {
		e.Style(ui.TextShadow(0, 2, 8, style.RGBA(0, 0, 0, 0.45)))
	}
}

// font is the family of the desktop lyrics: their own, or the app's.
func (d *desktopLyrics) font() string {
	if f := d.a.settings.DesktopLyricsFont; f != "" {
		return f
	}
	return d.a.settings.FontFamily
}

// toolbar draws the lock, settings and close buttons of the unlocked
// window, over the lyrics.
func (d *desktopLyrics) toolbar() {
	ui.Row().Style(style.Position(style.Absolute), style.Top(8), style.Right(8), style.Padding(4), style.Gap(2), style.Radius(999), style.Background(style.RGBA(0, 0, 0, 0.35))).Children(func() {
		b := iconButton(iconLock, 14, style.RGBA(255, 255, 255, 0.9), T("Lock Desktop Lyrics"))
		b.OnClick(func() {
			d.setLocked(true)
		})
		b = iconButton(iconSettings, 14, style.RGBA(255, 255, 255, 0.9), T("Desktop Lyrics Settings…"))
		b.OnClick(func() {
			d.openSettings()
		})
		b = iconButton(iconX, 14, style.RGBA(255, 255, 255, 0.9), T("Hide Desktop Lyrics"))
		b.OnClick(func() {
			d.setEnabled(false)
		})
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
func desktopAlign(v string) (style.Alignment, style.Alignment) {
	switch v {
	case "left":
		return style.Start, style.Start
	case "right":
		return style.End, style.End
	default:
		return style.Center, style.Center
	}
}

// desktopColor is the color of the lyrics, white if the setting isn't one.
func desktopColor(v string) style.Color {
	if hexColor(v) {
		return style.Hex(v)
	}
	return style.Hex("#ffffff")
}

func desktopColor2(v string) style.Color {
	if hexColor(v) {
		return style.Hex(v)
	}
	return style.Hex("#7ee0ff")
}

func colorHex(c style.Color) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

func (d *desktopLyrics) gradientColor(col style.Color, at, n int) style.Color {
	if !d.a.settings.DesktopLyricsGradient {
		return col
	}
	return desktopGradientColor(col, desktopColor2(d.a.settings.DesktopLyricsColor2), at, n)
}

func desktopGradientColor(from, to style.Color, at, n int) style.Color {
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
