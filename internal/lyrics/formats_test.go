package lyrics

import "testing"

// LDDC word timestamps must survive both supported bracket styles.
func TestTimedLRCFormats(t *testing.T) {
	for _, input := range []string{
		"[00:01.00]<00:01.00>Hello <00:01.50>world<00:02.00>",
		"[00:01.00]Hello [00:01.50]world[00:02.00]",
	} {
		l := ParseTimedLRC(input)
		if len(l.Lines) != 1 || l.Lines[0].Text != "Hello world" || len(l.Lines[0].Words) != 2 || l.Lines[0].Words[1].Start != 1500 || l.Lines[0].Words[1].End != 2000 {
			t.Fatalf("%q: %+v", input, l)
		}
	}
}

// LDDC can export the original and its auxiliary text at the same timestamp.
func TestLDDCAuxiliaryLines(t *testing.T) {
	l := ParseTimedLRC("[tool:LDDC 1.0]\n[00:01.00]<00:01.00>Original<00:02.00>\n[00:01.00]Translation<00:02.00>\n[00:01.00]Romanization<00:02.00>")
	if len(l.Lines) != 1 || l.Lines[0].Translation != "Translation" || l.Lines[0].Romanization != "Romanization" {
		t.Fatalf("%+v", l)
	}
}

// AMLL words, translations and singer IDs are kept when decoding TTML.
func TestParseTTML(t *testing.T) {
	l, err := ParseTTML(`<tt xmlns:ttm="urn:ttm"><body><div><p begin="1:02.100" end="1:03.200" ttm:agent="v1"><span begin="1:02.100" end="1:02.600">Hello </span><span begin="1:02.600" end="1:03.200">world</span><span ttm:role="x-translation">Hi</span></p></div></body></tt>`)
	if err != nil || len(l.Lines) != 1 {
		t.Fatalf("%+v %v", l, err)
	}
	x := l.Lines[0]
	if x.Start != 62100 || x.End != 63200 || x.Agent != "v1" || x.Text != "Hello world" || x.Translation != "Hi" || len(x.Words) != 2 || x.Words[1].Start != 62600 {
		t.Fatalf("%+v", x)
	}
}

// Background vocals retain their own text and word timings.
func TestTTMLBacking(t *testing.T) {
	l, err := ParseTTML(`<tt xmlns:ttm="urn:ttm"><body><p begin="1" end="3"><span begin="1" end="2">Lead</span><span ttm:role="x-bg"><span begin="1.5" end="2.5">Echo</span></span><span ttm:role="x-roman">R</span></p></body></tt>`)
	if err != nil || len(l.Lines) != 1 {
		t.Fatalf("%+v %v", l, err)
	}
	x := l.Lines[0]
	if x.Text != "Lead" || x.Romanization != "R" || len(x.Backing) != 1 || x.Backing[0].Text != "Echo" || len(x.Backing[0].Words) != 1 || x.Backing[0].Words[0].Start != 1500 {
		t.Fatalf("%+v", x)
	}
}
