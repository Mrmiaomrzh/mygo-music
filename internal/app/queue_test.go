package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
	"mygo-music/internal/player"
)

// playIDs returns the queue's IDs in play order.
func playIDs(p *player.Player) []string {
	order, _ := p.PlayOrder()
	q := p.Queue()
	ids := make([]string, len(order))
	for i, k := range order {
		ids[i] = q[k].ID
	}
	return ids
}

// A song's menu adds it to the end of the queue or plays it next, and
// offers each only where it does something.
func TestAddSongToQueue(t *testing.T) {
	a := editTestApp()
	a.playlists["10"].Tracks = append(a.playlists["10"].Tracks, song("3", "晴天", "周杰伦"))
	a.pl.Cue([]music.Track{song("1", "一张相片", "林宥嘉")})
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Add to Queue"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	if err := tt.RightClick("晴天"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Play Next"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	if got := playIDs(a.pl); !slices.Equal(got, []string{"1", "3", "2"}) {
		t.Fatalf("the queue plays %v", got)
	}
	// A song already queued can go next, but isn't added again.
	if err := tt.RightClick("晴天"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Add to Queue"); err == nil {
		t.Error("offered to add a queued song")
	}
	if err := tt.ChooseMenuItem("Play Next"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	if got := playIDs(a.pl); !slices.Equal(got, []string{"1", "3", "2"}) {
		t.Fatalf("queued again: the queue plays %v", got)
	}
	// Nothing puts the song playing next or after itself.
	if err := tt.RightClick("一张相片"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Play Next"); err == nil {
		t.Error("offered to play the song playing next")
	}
}

// Dragging a row of the queue, or moving it from its menu, changes the
// order the queue plays in and leaves the song playing where it is.
func TestReorderTheQueue(t *testing.T) {
	a := newTestApp()
	a.pl.Cue([]music.Track{song("1", "一", "甲"), song("2", "二", "甲"), song("3", "三", "甲")})
	a.nowPlaying.Set(true)
	a.npPane.Set(paneQueue)
	tt := ui.NewTester(a.view, 1200, 800)
	settled(tt)
	three, ok := tt.Find("三")
	if !ok {
		t.Fatal("the queue doesn't list the song")
	}
	two, ok := tt.Find("二")
	if !ok {
		t.Fatal("the queue doesn't list the second song")
	}
	tt.Drag(ui.Point{X: three.X + three.W/2, Y: three.Y + three.H/2}, ui.Point{X: two.X + two.W/2, Y: two.Y + 4})
	settled(tt)
	if got := playIDs(a.pl); !slices.Equal(got, []string{"1", "3", "2"}) {
		t.Fatalf("dragging made the queue play %v", got)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "1" {
		t.Fatalf("dragging changed the song playing to %+v", cur)
	}
	if err := tt.RightClick("三"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Move Down"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	settled(tt)
	if got := playIDs(a.pl); !slices.Equal(got, []string{"1", "2", "3"}) {
		t.Fatalf("moving a song down made the queue play %v", got)
	}
	if err := tt.RightClick("三"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("Move Up"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Menu())
	}
	settled(tt)
	if got := playIDs(a.pl); !slices.Equal(got, []string{"1", "3", "2"}) {
		t.Fatalf("moving a song up made the queue play %v", got)
	}
}
