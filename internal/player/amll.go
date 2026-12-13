package player

import (
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sync"
	"time"

	"mygo-music/internal/lyrics"
	"mygo-music/internal/music"
)

// AMLL indexes tracks by source-specific IDs; never guess from a title.
var amllID = regexp.MustCompile(`^[0-9]+$`)
var amllClient = &http.Client{Timeout: 3 * time.Second}
var amllCache = struct {
	sync.Mutex
	entries map[string][]lyrics.Line
}{entries: make(map[string][]lyrics.Line)}

func amllLyrics(t music.Track) []lyrics.Line {
	if t.Source != "netease-plus" || !amllID.MatchString(t.ID) {
		return nil
	}
	amllCache.Lock()
	cached, ok := amllCache.entries[t.ID]
	amllCache.Unlock()
	if ok {
		return cached
	}
	url := fmt.Sprintf("https://raw.githubusercontent.com/amll-dev/amll-ttml-db/main/ncm-lyrics/%s.ttml", t.ID)
	resp, err := amllClient.Get(url)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil || len(data) == 2<<20 {
		return nil
	}
	doc, err := lyrics.ParseTTML(string(data))
	if err != nil {
		return nil
	}
	lines := lyrics.FromSource(doc)
	if len(lines) == 0 {
		return nil
	}
	amllCache.Lock()
	if len(amllCache.entries) >= 128 {
		amllCache.entries = make(map[string][]lyrics.Line)
	}
	amllCache.entries[t.ID] = lines
	amllCache.Unlock()
	return lines
}
