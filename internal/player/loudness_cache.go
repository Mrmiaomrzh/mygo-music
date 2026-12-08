package player

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// A Measurement is how loud a track was, measured here: its integrated
// loudness in LUFS, and its sample peak.
type Measurement struct {
	LUFS float64 `json:"lufs"`
	Peak float64 `json:"peak"`
}

// loudnessMaxEntries is how many tracks the cache remembers: the ones
// measured longest ago give way to new ones once it is full.
const loudnessMaxEntries = 50000

// LoudnessCache remembers the loudness measured here, in a file in the user
// data directory, so that a song is measured once rather than on every play.
type LoudnessCache struct {
	mu      sync.Mutex
	path    string
	max     int
	entries map[string]Measurement
	order   []string
	dirty   bool
	timer   *time.Timer

	saveMu sync.Mutex
}

type loudnessFile struct {
	Version int                    `json:"version"`
	Entries map[string]Measurement `json:"entries"`
}

// NewLoudnessCache reads the measurements kept at path, or starts an empty
// cache there. It returns nil without a path.
func NewLoudnessCache(path string) *LoudnessCache {
	return newLoudnessCache(path, loudnessMaxEntries)
}

func newLoudnessCache(path string, maxEntries int) *LoudnessCache {
	if path == "" {
		return nil
	}
	c := &LoudnessCache{path: path, max: max(1, maxEntries), entries: make(map[string]Measurement)}
	b, err := os.ReadFile(path)
	if err != nil {
		return c
	}
	var f loudnessFile
	if json.Unmarshal(b, &f) != nil {
		return c
	}
	for key, m := range f.Entries {
		if !m.valid() {
			continue
		}
		if len(c.entries) >= c.max {
			break
		}
		c.entries[key] = m
		c.order = append(c.order, key)
	}
	return c
}

func (m Measurement) valid() bool {
	return m.Peak > 0 &&
		!math.IsNaN(m.LUFS) && !math.IsInf(m.LUFS, 0) &&
		!math.IsNaN(m.Peak) && !math.IsInf(m.Peak, 0)
}

// Lookup returns what was measured of the track key names, if anything was.
func (c *LoudnessCache) Lookup(key string) (Measurement, bool) {
	if c == nil {
		return Measurement{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	m, ok := c.entries[key]
	return m, ok
}

// Set keeps what was measured of a track, and writes the cache out shortly.
func (c *LoudnessCache) Set(key string, m Measurement) {
	if c == nil || !m.valid() {
		return
	}
	c.mu.Lock()
	if _, ok := c.entries[key]; !ok {
		c.order = append(c.order, key)
		for len(c.order) > c.max {
			delete(c.entries, c.order[0])
			c.order = c.order[1:]
		}
	}
	c.entries[key] = m
	c.dirty = true
	if c.timer == nil {
		c.timer = time.AfterFunc(time.Second, c.save)
	}
	c.mu.Unlock()
}

// Flush writes the measurements out now, for the app on its way out.
func (c *LoudnessCache) Flush() {
	if c == nil {
		return
	}
	c.mu.Lock()
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
	c.mu.Unlock()
	c.save()
}

func (c *LoudnessCache) save() {
	if c == nil {
		return
	}
	// One write at a time: Flush waits for the one on its way, and writes
	// what it was told after.
	c.saveMu.Lock()
	defer c.saveMu.Unlock()
	c.mu.Lock()
	c.timer = nil
	if !c.dirty {
		c.mu.Unlock()
		return
	}
	entries := make(map[string]Measurement, len(c.entries))
	for key, m := range c.entries {
		entries[key] = m
	}
	c.dirty = false
	c.mu.Unlock()

	b, err := json.Marshal(loudnessFile{Version: 1, Entries: entries})
	if err != nil {
		return
	}
	dir := filepath.Dir(c.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	f, err := os.CreateTemp(dir, ".loudness-")
	if err != nil {
		return
	}
	name := f.Name()
	defer os.Remove(name)
	if _, err := f.Write(b); err != nil {
		f.Close()
		return
	}
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return
	}
	if err := f.Close(); err != nil {
		return
	}
	os.Rename(name, c.path)
}

// loudnessKey names a track's measurement by what it is and how it streams:
// another quality is another measurement.
func loudnessKey(source, id, quality, kind string, size int64) string {
	return source + "\x00" + id + "\x00" + quality + "\x00" + kind + "\x00" + strconv.FormatInt(size, 10)
}
