package app

import (
	"slices"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

// copyText puts text on the clipboard; tests replace it.
var copyText = func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) }

// songMenu is three dots that open the menu of tr.
func (a *app) songMenu(tr *music.Track, size float32, color s.Color) ui.Element {
	b := iconButton(iconMore, size, color, T("More"))
	b.Menu(a.songItems(tr, ""))
	return b
}

// songItems builds the menu of what can be done with tr, behind its dots
// or a right click on its row: copying its title, its title with its
// artists, or the link to its page, downloading it, opening its artists',
// album's or show's, and adding it to a playlist or taking it out of pid, the
// playlist it is listed in, if set, or queuing it next or at the end of the
// queue; as far as its source can.
func (a *app) songItems(tr *music.Track, pid string) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		lib := a.trackLib(tr)
		m.Item(T("Copy Title")).OnClick(func() {
			copyText(tr.Name)
		})
		if names := tr.ArtistNames(); names != "" {
			m.Item(T("Copy Title and Artists")).OnClick(func() {
				copyText(tr.Name + " - " + names)
			})
		}
		if tr.URL != "" {
			m.Separator()
			m.Item(T("Copy Link")).OnClick(func() {
				copyText(tr.URL)
			})
		}
		if a.canDownload(tr) {
			m.Separator()
			m.Item(T("Download…")).OnClick(func() {
				a.download(*tr)
			})
		}
		// Into the queue playing, or right after the song playing.
		cur := a.pl.Current()
		playing := cur != nil && cur.Source == tr.Source && cur.ID == tr.ID
		if !playing || !a.pl.InQueue(*tr) {
			m.Separator()
		}
		if !playing {
			m.Item(T("Play Next")).OnClick(func() {
				a.pl.PlayNext([]music.Track{*tr})
				a.toast.Set(T("Playing next"))
			})
		}
		if !a.pl.InQueue(*tr) {
			m.Item(T("Add to Queue")).OnClick(func() {
				a.pl.AddToQueue([]music.Track{*tr})
				a.toast.Set(T("Added to the queue"))
			})
		}
		// Its artists', album's and show's pages, those the source has.
		linked := tr.Album.ID != "" && lib.can("album") || tr.ShowID != "" && lib.can("show")
		for _, ar := range tr.Artists {
			linked = linked || ar.ID != "" && lib.can("artist")
		}
		if linked {
			m.Separator()
		}
		if tr.ShowID != "" && lib.can("show") {
			m.Item(T("Go to Podcast")).OnClick(func() {
				a.openPage(route{page: pageShow, src: lib.id, id: tr.ShowID})
			})
		}
		for _, ar := range tr.Artists {
			ar := ar
			if ar.ID != "" && lib.can("artist") {
				m.Item(Tf("Go to Artist: %s", ar.Name)).OnClick(func() {
					a.openArtist(lib.id, ar.ID)
				})
			}
		}
		if tr.Album.ID != "" && lib.can("album") {
			m.Item(Tf("Go to Album: %s", tr.Album.Name)).OnClick(func() {
				a.openPage(route{page: pageAlbum, src: lib.id, id: tr.Album.ID})
			})
		}
		a.playlistItems(m, tr, pid)
	}
}

// queueItems builds the menu of a row of the queue at queue index idx:
// moving it up or down the play order, and what songItems offers.
func (a *app) queueItems(tr *music.Track, idx int) func(m *ui.Menu) {
	return func(m *ui.Menu) {
		order, _ := a.pl.PlayOrder()
		at := slices.Index(order, idx)
		moved := false
		if at > 0 {
			m.Item(T("Move Up")).OnClick(func() {
				next := slices.Clone(order)
				next[at-1], next[at] = next[at], next[at-1]
				a.pl.SetPlayOrder(next)
			})
			moved = true
		}
		if at >= 0 && at+1 < len(order) {
			m.Item(T("Move Down")).OnClick(func() {
				next := slices.Clone(order)
				next[at], next[at+1] = next[at+1], next[at]
				a.pl.SetPlayOrder(next)
			})
			moved = true
		}
		if moved {
			m.Separator()
		}
		a.songItems(tr, "")(m)
	}
}
