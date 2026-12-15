package app

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

func TestTogetherPublishesTheQueueTheRoomStartsFrom(t *testing.T) {
	a := newTestApp()
	a.together = newTogether(a)
	a.settingsPage.Set("together")
	posted := posts(a)
	type published struct {
		roomID  string
		version int64
		mode    string
		ids     []string
	}
	got := make(chan published, 1)
	fake(a).togetherCreate = func() (*music.TogetherRoom, error) {
		return &music.TogetherRoom{ID: "321", CreatorID: "7", Members: []music.TogetherMember{{ID: "7", Name: "Me"}}}, nil
	}
	fake(a).togetherReport = func(roomID string, command music.TogetherCommand) error { return nil }
	fake(a).togetherPlaylist = func(roomID string, version int64, playMode string, ids []string) error {
		got <- published{roomID, version, playMode, ids}
		return nil
	}
	tt := ui.NewTester(a.settingsView, 780, 1200)
	tt.Frame()
	if err := tt.Click("Create"); err != nil {
		t.Fatal(err)
	}
	deadline := time.After(2 * time.Second)
	for {
		select {
		case room := <-got:
			if room.roomID != "321" || room.version != 1 || room.mode != "ORDER_LOOP" {
				t.Fatalf("published %q version %d mode %q", room.roomID, room.version, room.mode)
			}
			a.together.stop()
			return
		case <-deadline:
			t.Fatal("the room's queue was never published")
		case fn := <-posted:
			fn()
		}
	}
}

func TestTogetherProgressFollowsTheServerClock(t *testing.T) {
	now := time.UnixMilli(1_700_000_005_000)
	cmd := music.TogetherCommand{Type: "GOTO", PlayStatus: "PLAY", Progress: 1000, ServerSeq: now.UnixMilli() - 2000}
	if pos := togetherProgress(cmd, now); pos != 3*time.Second {
		t.Fatalf("playing for 2s put the track at %v", pos)
	}
	cmd.PlayStatus = "PAUSE"
	if pos := togetherProgress(cmd, now); pos != time.Second {
		t.Fatalf("a paused command moved to %v", pos)
	}
	cmd.PlayStatus = "PLAY"
	cmd.ServerSeq = now.UnixMilli() - 700_000
	if pos := togetherProgress(cmd, now); pos != time.Second {
		t.Fatalf("a stale server time moved to %v", pos)
	}
}

func TestTogetherCreatesAndLeavesARoom(t *testing.T) {
	a := newTestApp()
	a.together = newTogether(a)
	a.settingsPage.Set("together")
	posted := posts(a)
	left := make(chan string, 1)
	fake(a).togetherCreate = func() (*music.TogetherRoom, error) {
		return &music.TogetherRoom{
			ID: "123", CreatorID: "7",
			Members: []music.TogetherMember{{ID: "7", Name: "Me"}, {ID: "8", Name: "You"}},
		}, nil
	}
	fake(a).togetherLeave = func(roomID string) error {
		left <- roomID
		return nil
	}
	fake(a).togetherReport = func(roomID string, command music.TogetherCommand) error { return nil }
	tt := ui.NewTester(a.settingsView, 780, 1200)
	tt.Frame()
	if err := tt.Click("Create"); err != nil {
		t.Fatal(err)
	}
	runPost(t, posted)
	tt.Frame()
	if a.together.room == nil || a.together.room.ID != "123" {
		t.Fatalf("room is %#v", a.together.room)
	}
	for _, text := range []string{"123", "Me, You", "Invite Link"} {
		if _, ok := tt.Find(text); !ok {
			t.Errorf("the room doesn't show %q", text)
		}
	}
	if err := tt.Click("Leave"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.together.active() {
		t.Fatal("still in the room")
	}
	select {
	case roomID := <-left:
		if roomID != "123" {
			t.Fatalf("left room %q", roomID)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the room wasn't left")
	}
	if _, ok := tt.Find("Create"); !ok {
		t.Error("no way to make another room")
	}
	a.together.stop()
}

func TestTogetherResumesTheRoomTheAppQuitIn(t *testing.T) {
	a := newTestApp()
	a.together = newTogether(a)
	a.settings.TogetherRoom, a.settings.TogetherSource, a.settings.TogetherUser = "room_1", "fake", "7"
	fake(a).account = func() (*music.Account, error) {
		return &music.Account{ID: "7"}, nil
	}
	fake(a).togetherStatus = func() (*music.TogetherRoom, error) {
		return &music.TogetherRoom{ID: "room_1", CreatorID: "8"}, nil
	}
	posted := posts(a)
	a.loadAccount(a.library)
	until(t, posted, func() bool { return a.together.active() })
	if a.together.host {
		t.Error("took a room it was invited to as its own")
	}
	if a.settings.TogetherRoom != "room_1" {
		t.Error("forgot the room while still in it")
	}
	a.together.stop()
}

func TestTogetherForgetsARoomTheServerEnded(t *testing.T) {
	a := newTestApp()
	a.together = newTogether(a)
	a.library.account = &music.Account{ID: "7"}
	a.settings.TogetherRoom, a.settings.TogetherSource, a.settings.TogetherUser = "room_1", "fake", "7"
	fake(a).togetherStatus = func() (*music.TogetherRoom, error) { return nil, nil }
	posted := posts(a)
	a.together.resume()
	runPost(t, posted)
	if a.together.active() {
		t.Fatal("joined a room the server doesn't have")
	}
	if a.settings.TogetherRoom != "" {
		t.Errorf("kept room %q the server doesn't have", a.settings.TogetherRoom)
	}
}

func TestTogetherQuittingKeepsTheRoom(t *testing.T) {
	a := newTestApp()
	a.together = newTogether(a)
	left := make(chan string, 1)
	fake(a).togetherLeave = func(roomID string) error {
		left <- roomID
		return nil
	}
	fake(a).togetherSync = func(string) (*music.TogetherSync, error) { return &music.TogetherSync{}, nil }
	a.together.begin(&music.TogetherRoom{ID: "room_1", CreatorID: "8"}, false, "7")
	a.together.close()
	if a.together.active() {
		t.Fatal("still listening together after quitting")
	}
	if a.settings.TogetherRoom != "room_1" || a.settings.TogetherUser != "7" ||
		a.settings.TogetherSource != "fake" || a.settings.TogetherHost {
		t.Errorf("settings kept room %q, host %v, for %q on %q",
			a.settings.TogetherRoom, a.settings.TogetherHost, a.settings.TogetherUser, a.settings.TogetherSource)
	}
	select {
	case roomID := <-left:
		t.Fatalf("quitting ended room %q for everyone there", roomID)
	case <-time.After(100 * time.Millisecond):
	}
}

// Rejoining a paused room loads its queue and stops at the progress it was
// left on, even though that command was this listener's own.
func TestTogetherRejoinRestoresAPausedRoom(t *testing.T) {
	a := newTestApp()
	a.together = newTogether(a)
	fake(a).togetherSync = func(string) (*music.TogetherSync, error) {
		return &music.TogetherSync{
			Tracks: []music.Track{{ID: "1", Source: "fake"}, {ID: "2", Source: "fake"}},
			Command: music.TogetherCommand{
				Type: "GOTO", PlayStatus: "PAUSE", Progress: 61000,
				TargetSongID: "2", ServerSeq: 9, UserID: "7",
			},
		}, nil
	}
	posted := posts(a)
	a.together.rejoin(&music.TogetherRoom{ID: "room_1", CreatorID: "8"}, false, "7")
	until(t, posted, func() bool { return len(a.pl.Queue()) == 2 })
	if cur := a.pl.Current(); cur == nil || cur.ID != "2" {
		t.Fatalf("the room's queue is at %+v", cur)
	}
	if pos := a.pl.Position(); pos != 61*time.Second {
		t.Errorf("the room played on for %v", pos)
	}
	if a.pl.Playing() {
		t.Error("a paused room started playing")
	}
	a.together.stop()
}

// Rejoining follows a room that is playing, and a room with no command keeps
// this app's track and progress, paused.
func TestTogetherRestorePlan(t *testing.T) {
	now := time.UnixMilli(1_700_000_005_000)
	tracks := []music.Track{{ID: "1", Source: "fake"}, {ID: "2", Source: "fake"}}
	plan := planTogetherRestore(tracks, music.TogetherCommand{
		Type: "GOTO", PlayStatus: "PLAY", Progress: 1000,
		TargetSongID: "1", ServerSeq: now.UnixMilli() - 2000,
	}, now, nil, 0)
	if !plan.playing || plan.pos != 3*time.Second || plan.index != 0 {
		t.Fatalf("a playing room came back as %+v", plan)
	}
	plan = planTogetherRestore(tracks, music.TogetherCommand{
		Type: "GOTO", PlayStatus: "PAUSE", Progress: 4200, TargetSongID: "2",
	}, now, nil, 0)
	if plan.playing || plan.pos != 4200*time.Millisecond || plan.index != 1 {
		t.Fatalf("a paused room came back as %+v", plan)
	}
	current := &music.Track{ID: "2", Source: "fake"}
	plan = planTogetherRestore(tracks, music.TogetherCommand{}, now, current, 17*time.Second)
	if plan.playing || plan.pos != 17*time.Second || plan.index != 1 || plan.target != "2" {
		t.Fatalf("a room with no command came back as %+v", plan)
	}
	plan = planTogetherRestore(tracks, music.TogetherCommand{}, now, &music.Track{ID: "gone"}, time.Minute)
	if plan.playing || plan.pos != 0 || plan.index != 0 || plan.target != "1" {
		t.Fatalf("a room without our track came back as %+v", plan)
	}
}

// A room follows an edit any member makes to the queue: the edit goes out in
// play order, and the room's list takes over the queue with the song playing
// kept where it now sits.
func TestTogetherFollowsQueueEdits(t *testing.T) {
	a := newTestApp()
	a.together = newTogether(a)
	a.pl.Cue([]music.Track{song("1", "一"), song("2", "二")})
	fake(a).togetherSync = func(string) (*music.TogetherSync, error) { return &music.TogetherSync{}, nil }
	got := make(chan []string, 1)
	fake(a).togetherPlaylist = func(roomID string, version int64, mode string, ids []string) error {
		got <- ids
		return nil
	}
	a.together.begin(&music.TogetherRoom{ID: "room_1", CreatorID: "8"}, false, "7")
	a.pl.PlayNext([]music.Track{song("3", "三")})
	a.together.monitor(time.Now())
	select {
	case ids := <-got:
		if !slices.Equal(ids, []string{"1", "3", "2"}) {
			t.Fatalf("published %v", ids)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("an edit to the queue was never published")
	}
	a.together.applySync(&music.TogetherSync{Tracks: []music.Track{song("2", "二"), song("1", "一"), song("3", "三")}})
	if got := playIDs(a.pl); !slices.Equal(got, []string{"2", "1", "3"}) {
		t.Fatalf("the room's list made the queue play %v", got)
	}
	if cur := a.pl.Current(); cur == nil || cur.ID != "1" {
		t.Fatalf("the room's list changed the song playing to %+v", cur)
	}
	if _, at := a.pl.PlayOrder(); at != 1 {
		t.Errorf("the song playing is at %d", at)
	}
	a.together.stop()
}
