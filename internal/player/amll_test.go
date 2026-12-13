package player

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"mygo-music/internal/music"
)

type lyricTransport func(*http.Request) (*http.Response, error)

func (f lyricTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// AMLL uses only trusted source IDs and keeps successful timed lyrics in cache.
func TestAMLLLyrics(t *testing.T) {
	old := amllClient
	defer func() { amllClient = old }()
	calls := 0
	amllClient = &http.Client{Transport: lyricTransport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "raw.githubusercontent.com" || !strings.HasSuffix(r.URL.Path, "/ncm-lyrics/101126.ttml") {
			t.Errorf("URL %s", r.URL)
		}
		body := `<tt><body><div><p begin="1.0" end="2.0"><span begin="1.0" end="2.0">A</span></p></div></body></tt>`
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	track := music.Track{Source: "netease-plus", ID: "101126"}
	amllCache.Lock()
	delete(amllCache.entries, track.ID)
	amllCache.Unlock()
	if got := amllLyrics(track); len(got) != 1 || got[0].Text != "A" {
		t.Fatalf("lyrics %+v", got)
	}
	if got := amllLyrics(track); len(got) != 1 || calls != 1 {
		t.Fatalf("cache calls %d: %+v", calls, got)
	}
	track.ID = "../../bad"
	if amllLyrics(track) != nil || calls != 1 {
		t.Fatal("untrusted ID was fetched")
	}
	track.ID = "101126"
	track.Source = "local"
	if amllLyrics(track) != nil {
		t.Fatal("local track matched")
	}
}
