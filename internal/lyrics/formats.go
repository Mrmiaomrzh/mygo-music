package lyrics

import (
	"encoding/xml"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"mygo-music/internal/music"
)

// ParseTTML reads timed lines and words from an AMLL TTML document.
func ParseTTML(data string) (*music.Lyrics, error) {
	d := xml.NewDecoder(strings.NewReader(data))
	result := &music.Lyrics{}
	var line *music.LyricLine
	var depth int
	type span struct {
		role       string
		start, end int64
		text       strings.Builder
		words      []music.LyricWord
	}
	var spans []*span
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if t.Name.Local == "p" {
				if line != nil {
					return nil, errors.New("nested lyric line")
				}
				line = &music.LyricLine{}
				depth = 0
				var timeErr error
				line.Start, timeErr = ttmlTime(attr(t.Attr, "begin"))
				if timeErr != nil {
					return nil, timeErr
				}
				line.End, _ = ttmlTime(attr(t.Attr, "end"))
				line.Agent = attr(t.Attr, "agent")
			} else if line != nil {
				depth++
				if t.Name.Local == "span" {
					s := &span{role: attr(t.Attr, "role")}
					s.start, _ = ttmlTime(attr(t.Attr, "begin"))
					s.end, _ = ttmlTime(attr(t.Attr, "end"))
					spans = append(spans, s)
				}
			}
		case xml.CharData:
			if line == nil {
				continue
			}
			if strings.TrimSpace(string(t)) == "" && strings.ContainsAny(string(t), "\r\n") {
				continue
			}
			if len(spans) > 0 {
				spans[len(spans)-1].text.Write([]byte(t))
			} else if depth == 0 {
				line.Text += string(t)
				if len(line.Words) > 0 && strings.TrimSpace(string(t)) == "" {
					line.Words[len(line.Words)-1].Text += string(t)
				}
			}
		case xml.EndElement:
			if line == nil {
				continue
			}
			if t.Name.Local == "p" {
				line.Text = strings.TrimSpace(line.Text)
				if line.Text != "" {
					result.Lines = append(result.Lines, *line)
				}
				line = nil
				spans = nil
			} else {
				if t.Name.Local == "span" && len(spans) > 0 {
					s := spans[len(spans)-1]
					spans = spans[:len(spans)-1]
					text := s.text.String()
					role := s.role
					if len(spans) > 0 && role == "" {
						role = spans[len(spans)-1].role
					}
					switch role {
					case "x-translation":
						line.Translation += text
					case "x-roman":
						line.Romanization += text
					case "x-bg":
						if len(spans) > 0 {
							spans[len(spans)-1].text.WriteString(text)
							if s.end > s.start {
								spans[len(spans)-1].words = append(spans[len(spans)-1].words, music.LyricWord{Start: s.start, End: s.end, Text: text})
							}
						} else if strings.TrimSpace(text) != "" {
							start, end := s.start, s.end
							if end <= start {
								start, end = line.Start, line.End
							}
							line.Backing = append(line.Backing, music.LyricLine{Start: start, End: end, Text: text, Agent: line.Agent, Background: true, Words: s.words})
						}
					default:
						if len(spans) > 0 {
							spans[len(spans)-1].text.WriteString(text)
						} else {
							line.Text += text
							if s.end > s.start {
								line.Words = append(line.Words, music.LyricWord{Start: s.start, End: s.end, Text: text})
							}
						}
					}
				}
				depth--
			}
		}
	}
	if len(result.Lines) == 0 {
		return nil, errors.New("no timed lyrics")
	}
	return result, nil
}

func attr(attrs []xml.Attr, name string) string {
	for _, a := range attrs {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func ttmlTime(s string) (int64, error) {
	s = strings.TrimSuffix(strings.TrimSpace(s), "s")
	if s == "" {
		return 0, errors.New("missing time")
	}
	parts := strings.Split(s, ":")
	if len(parts) > 3 {
		return 0, errors.New("invalid time")
	}
	var n float64
	for _, p := range parts {
		v, e := strconv.ParseFloat(p, 64)
		if e != nil || v < 0 {
			return 0, errors.New("invalid time")
		}
		n = n*60 + v
	}
	return int64(n*1000 + 0.5), nil
}

// ParseTimedLRC preserves the word timestamps in LDDC enhanced and verbatim LRC.
func ParseTimedLRC(text string) *music.Lyrics {
	result := &music.Lyrics{}
	lddc := strings.Contains(text, "[tool:LDDC ")
	for _, raw := range strings.Split(strings.TrimPrefix(text, "\ufeff"), "\n") {
		matches := lrcTime.FindAllStringSubmatchIndex(raw, -1)
		if len(matches) == 0 || matches[0][0] != 0 {
			continue
		}
		first := matches[0]
		start, err := lrcStamp(raw[first[0]+1 : first[1]-1])
		if err != nil {
			continue
		}
		body := strings.TrimSpace(raw[first[1]:])
		var markers = lrcTime.FindAllStringIndex(body, -1)
		if strings.Contains(body, "<") {
			markers = enhancedTime.FindAllStringIndex(body, -1)
		}
		line := music.LyricLine{Start: start}
		at := start
		prev := 0
		for _, m := range markers {
			piece := body[prev:m[0]]
			next, e := lrcStamp(body[m[0]+1 : m[1]-1])
			if e != nil {
				continue
			}
			if piece != "" {
				line.Text += piece
				if next >= at {
					line.Words = append(line.Words, music.LyricWord{Start: at, End: next, Text: piece})
				}
			}
			at = next
			prev = m[1]
		}
		if rest := body[prev:]; rest != "" {
			line.Text += rest
		}
		line.End = at
		line.Text = strings.TrimSpace(line.Text)
		if line.Text != "" {
			if n := len(result.Lines); n > 0 && result.Lines[n-1].Start == line.Start && len(result.Lines[n-1].Words) > 0 && (lddc || len(line.Words) == 0) && result.Lines[n-1].Translation == "" {
				result.Lines[n-1].Translation = line.Text
			} else if n > 0 && lddc && result.Lines[n-1].Start == line.Start && result.Lines[n-1].Romanization == "" {
				result.Lines[n-1].Romanization = line.Text
			} else {
				result.Lines = append(result.Lines, line)
			}
		}
	}
	if !strings.ContainsAny(text, "<[") {
		return &music.Lyrics{LRC: text}
	}
	wordTimed := false
	for _, line := range result.Lines {
		if len(line.Words) > 0 {
			wordTimed = true
			break
		}
	}
	if !wordTimed {
		return &music.Lyrics{LRC: text}
	}
	return result
}

var enhancedTime = regexp.MustCompile(`<\d+:\d+(?:[.:]\d+)?>`)

func lrcStamp(s string) (int64, error) {
	parts := strings.SplitN(s, ":", 2)
	if len(parts) != 2 {
		return 0, errors.New("invalid LRC time")
	}
	m, e := strconv.ParseInt(parts[0], 10, 64)
	if e != nil {
		return 0, e
	}
	v, e := strconv.ParseFloat(strings.ReplaceAll(parts[1], ":", "."), 64)
	if e != nil {
		return 0, e
	}
	return m*int64(time.Minute/time.Millisecond) + int64(v*1000+0.5), nil
}
