package reader

import (
	"bytes"
	"strings"

	xhtml "golang.org/x/net/html"
)

// An EPUB CFI names a place by steps down the document's own elements (see internal/annotations). The sanitiser
// drops elements and numbers paragraphs, so the path of a piece of text is followed here, from the same tokens, and
// kept next to the paragraph position the reader uses.

// textRun is one run of text: where it is in the paragraph numbering, and where it is in the element tree.
type textRun struct {
	Para, Off int   // the paragraph, and UTF-16 units into it where the run starts
	Len       int   // UTF-16 units
	Path      []int // the steps down from the chapter's root element's children, the last one the text's own (odd)
	Chunk     int   // UTF-16 units into that text where the run starts (CFI counts text between elements as one)
	Raw       int   // UTF-16 units into the chapter's body text (every text node under <body> joined) where the run starts
}

type pathFrame struct {
	step     int // this element's own step
	elems    int // element children so far
	lastText bool
	textStep int
	chunk    int // UTF-16 units of text so far in the current text chunk
}

type pathTracker struct {
	frames []pathFrame // frames[0] is the document; frames[i] the open elements
	names  []string
	found  []textRun
	// the text just seen
	step, chunk int

	// The chapter's body text, counted as other reading apps count it: every text node under <body> in document order,
	// nothing between them, in UTF-16 code units. Text in script, style, head and title is not part of it. A document with
	// no <body> element counts all its text outside those.
	inBody   bool
	rawSkip  int
	rawLen   int
	rawStart int // where the text just seen starts in it, or -1 when it is not part of it
}

// newPathTracker starts a tracker for a document; bodyTag says whether the document has a <body> element.
func newPathTracker(doc []byte) *pathTracker {
	return &pathTracker{frames: []pathFrame{{}}, inBody: !bytes.Contains(bytes.ToLower(doc), []byte("<body"))}
}

func (p *pathTracker) rawTrack(tt xhtml.TokenType, t xhtml.Token) {
	switch tt {
	case xhtml.StartTagToken:
		switch strings.ToLower(t.Data) {
		case "body":
			p.inBody = true
		case "script", "style", "head", "title":
			p.rawSkip++
		}
	case xhtml.EndTagToken:
		switch strings.ToLower(t.Data) {
		case "body":
			p.inBody = false
		case "script", "style", "head", "title":
			p.rawSkip = max(p.rawSkip-1, 0)
		}
	case xhtml.TextToken:
		p.rawStart = -1
		if p.inBody && p.rawSkip == 0 {
			p.rawStart = p.rawLen
			p.rawLen += utf16Len(t.Data)
		}
	}
}

var htmlVoid = map[string]bool{"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true,
	"link": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true}

func (p *pathTracker) track(tt xhtml.TokenType, t xhtml.Token) {
	p.rawTrack(tt, t)
	top := &p.frames[len(p.frames)-1]
	switch tt {
	case xhtml.StartTagToken, xhtml.SelfClosingTagToken:
		top.elems++
		top.lastText = false
		if tt == xhtml.StartTagToken && !htmlVoid[strings.ToLower(t.Data)] {
			p.frames = append(p.frames, pathFrame{step: 2 * top.elems})
			p.names = append(p.names, strings.ToLower(t.Data))
		}
	case xhtml.EndTagToken:
		name := strings.ToLower(t.Data)
		for i := len(p.names) - 1; i >= 0; i-- {
			if p.names[i] == name {
				p.frames, p.names = p.frames[:i+1], p.names[:i]
				return
			}
		}
	case xhtml.TextToken:
		if !top.lastText {
			top.lastText, top.textStep, top.chunk = true, 2*top.elems+1, 0
		}
		p.step, p.chunk = top.textStep, top.chunk
		top.chunk += utf16Len(t.Data)
	}
}

// keep records the text just tracked, which the sanitiser has placed at para, off.
func (p *pathTracker) keep(para, off, n int) {
	var path []int
	from := 1
	if len(p.names) > 0 && p.names[0] == "html" {
		from = 2 // the root element's own step is not part of the CFI inside the chapter
	}
	for i := from; i < len(p.frames); i++ {
		path = append(path, p.frames[i].step)
	}
	path = append(path, p.step)
	p.found = append(p.found, textRun{Para: para, Off: off, Len: n, Path: path, Chunk: p.chunk, Raw: p.rawStart})
}

func samePath(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// cfiAt gives the place in the element tree of a paragraph position. For the end of a range (end true) a position
// at the very end of a run belongs to that run.
func cfiAt(runs []textRun, para, off int, end bool) (path []int, offset int, ok bool) {
	for _, r := range runs {
		if r.Para != para {
			continue
		}
		in := off >= r.Off && off < r.Off+r.Len
		if end {
			in = off > r.Off && off <= r.Off+r.Len
		}
		if in {
			return r.Path, r.Chunk + off - r.Off, true
		}
	}
	return nil, 0, false
}

// positionOf is the inverse: the paragraph position of a place in the element tree.
func positionOf(runs []textRun, path []int, offset int, end bool) (para, off int, ok bool) {
	for _, r := range runs {
		if !samePath(r.Path, path) {
			continue
		}
		in := offset >= r.Chunk && offset < r.Chunk+r.Len
		if end {
			in = offset > r.Chunk && offset <= r.Chunk+r.Len
		}
		if in {
			return r.Para, r.Off + offset - r.Chunk, true
		}
	}
	return 0, 0, false
}

// rawAt gives the place of a paragraph position in the chapter's body text, in UTF-16 units. For the end of a range (end
// true) a position at the very end of a run belongs to that run.
func rawAt(runs []textRun, para, off int, end bool) (int, bool) {
	for _, r := range runs {
		if r.Para != para || r.Raw < 0 {
			continue
		}
		in := off >= r.Off && off < r.Off+r.Len
		if end {
			in = off > r.Off && off <= r.Off+r.Len
		}
		if in {
			return r.Raw + off - r.Off, true
		}
	}
	return 0, false
}

// paraOfRaw is the inverse: the paragraph position of a place in the chapter's body text.
func paraOfRaw(runs []textRun, raw int, end bool) (para, off int, ok bool) {
	for _, r := range runs {
		if r.Raw < 0 {
			continue
		}
		in := raw >= r.Raw && raw < r.Raw+r.Len
		if end {
			in = raw > r.Raw && raw <= r.Raw+r.Len
		}
		if in {
			return r.Para, r.Off + raw - r.Raw, true
		}
	}
	return 0, 0, false
}
