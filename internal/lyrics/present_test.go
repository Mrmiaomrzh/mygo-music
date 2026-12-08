package lyrics

import (
	"testing"
	"time"
)

// TestAtFollowsTheLineAndItsWords checks the line a moment is in, the one
// after it, and how lit its words are.
func TestAtFollowsTheLineAndItsWords(t *testing.T) {
	lines := []Line{
		{At: 0, End: 2 * time.Second, Text: "one", Words: []Word{{Text: "o", Start: 0, End: time.Second}, {Text: "ne", Start: time.Second, End: 2 * time.Second}}},
		{At: 2 * time.Second, End: 4 * time.Second, Text: "two"},
	}
	s := At(lines, 1500*time.Millisecond)
	if s.Index != 0 || s.Current.Text != "one" || s.Next.Text != "two" || s.Progress != 0.75 {
		t.Fatalf("at 1.5s: %+v", s)
	}
	if len(s.Words) != 2 || s.Words[0] != 1 || s.Words[1] != 0.5 {
		t.Fatalf("words at 1.5s: %v", s.Words)
	}
	if s := At(lines, -time.Second); s.Index != -1 || s.Current.Text != "one" || len(s.Words) != 2 || s.Words[0] != 0 || s.Words[1] != 0 {
		t.Fatalf("before the first: %+v", s)
	}
	if s := At(nil, 0); s.Index != -1 {
		t.Fatalf("no lyrics: %+v", s)
	}
}

// TestAtBeforeTheFirstLineLightsNoWord checks the coming line shows with all
// its words unlit: a nil list here panicked the karaoke view with an index out
// of range over the intro of a song.
func TestAtBeforeTheFirstLineLightsNoWord(t *testing.T) {
	lines := []Line{{At: 5 * time.Second, End: 7 * time.Second, Text: "one", Words: []Word{
		{Text: "o", Start: 5 * time.Second, End: 6 * time.Second},
		{Text: "ne", Start: 6 * time.Second, End: 7 * time.Second},
	}}}
	s := At(lines, time.Second)
	if s.Index != -1 || s.Current.Text != "one" || len(s.Words) != 2 || s.Words[0] != 0 || s.Words[1] != 0 {
		t.Fatalf("before the first: %+v", s)
	}
}
