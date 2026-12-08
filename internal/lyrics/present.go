package lyrics

import "time"

// A Snapshot is what lyrics show at a moment: the line sung, the one
// after it, how far through it is, and how lit each of its words is.
type Snapshot struct {
	// Index is the line sung, or -1 before the first.
	Index int
	// Current is the line sung; before the first, the one coming.
	Current Line
	// Next is the line after Current, if any.
	Next Line
	// Progress is how far through Current the moment is, 0 to 1.
	Progress float64
	// Words is how lit each word of Current is, 0 to 1, if it has words.
	Words []float64
}

// At returns what the lines show at pos: the line sung, the next, and the
// progress through both the line and its words. Before the first line,
// Current is the first, unlit.
func At(lines []Line, pos time.Duration) Snapshot {
	if len(lines) == 0 {
		return Snapshot{Index: -1}
	}
	i := Index(lines, pos)
	if i < 0 {
		// Before the first line it shows unlit, words and all; a nil Words
		// would leave the karaoke view indexing an empty slice.
		s := Snapshot{Index: -1, Current: lines[0], Next: lineAt(lines, 1)}
		if n := len(lines[0].Words); n > 0 {
			s.Words = make([]float64, n)
		}
		return s
	}
	cur := lines[i]
	s := Snapshot{Index: i, Current: cur, Next: lineAt(lines, i+1)}
	span := cur.End - cur.At
	if span > 0 {
		s.Progress = clamp01(float64(pos-cur.At) / float64(span))
	}
	if len(cur.Words) > 0 {
		s.Words = make([]float64, len(cur.Words))
		for wi, w := range cur.Words {
			d := w.End - w.Start
			if d > 0 {
				s.Words[wi] = clamp01(float64(pos-w.Start) / float64(d))
			} else if pos >= w.Start {
				s.Words[wi] = 1
			}
		}
	}
	return s
}

func lineAt(lines []Line, i int) Line {
	if i >= 0 && i < len(lines) {
		return lines[i]
	}
	return Line{}
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
