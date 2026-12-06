package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"mygo-music/internal/music"
)

func TestTogetherPublishesTheQueueTheRoomStartsFrom(t *testing.T) {
	a := newTestApp()
	a.together = newTogether(a)
	a.settingsPage = "together"
	posted := posts(a)
	type published struct {
		roomID  string
		version int64
		ids     []string
	}
	got := make(chan published, 1)
	fake(a).togetherCreate = func() (*music.TogetherRoom, error) {
		return &music.TogetherRoom{ID: "321", CreatorID: "7", Members: []music.TogetherMember{{ID: "7", Name: "Me"}}}, nil
	}
	fake(a).togetherPlaylist = func(roomID string, version int64, ids []string) error {
		got <- published{roomID, version, ids}
		return nil
	}
	tt := ui.NewTester(a.settingsView, 780, 1200)
	tt.Frame()
	if err := tt.Click("Create"); err != nil {
		t.Fatal(err)
	}
	runPost(t, posted)
	select {
	case room := <-got:
		if room.roomID != "321" || room.version != 1 {
			t.Fatalf("published %q version %d", room.roomID, room.version)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the room's queue was never published")
	}
	a.together.stop()
}

func TestTogetherCreatesAndLeavesARoom(t *testing.T) {
	a := newTestApp()
	a.together = newTogether(a)
	a.settingsPage = "together"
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
