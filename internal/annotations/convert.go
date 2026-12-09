package annotations

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Mark is a Glossa highlight with everything the format can say about it, filled in by the caller (the caller
// knows the book and reads its text). ToAnnotation writes it as an annotation.
type Mark struct {
	// ID is the Glossa highlight's id; AnnotationID is the id it had in a file it came from, which it keeps.
	ID           string
	AnnotationID string
	Created      time.Time
	Colour, Look string // Glossa's own: one of the six colours, one of the four looks
	Note         string // Markdown
	Tags         []string
	Language     string
	Quote        Quote

	// A book: Source is the chapter's path inside the book (the page number, for a PDF).
	Source      string
	CFI         *CFIRange // EPUB
	Progression *float64  // EPUB, 0 to 1
	Boxes       []Box     // PDF
	Page        string
	Headings    []Heading
	// Chapter is an EPUB highlight's chapter and offsets, and PageIndex a PDF highlight's page (0-based), for the
	// glossa: selectors that other reading apps' places map to. Both are nil when unknown.
	Chapter   *ChapterRef
	PageIndex *int

	// A Bible: the verses and, for exact words, the characters in the first and last verse.
	Verse *VerseRef

	// Original is the annotation as a file gave it, when the highlight came from one. What Glossa does not
	// know in it is written back.
	Original json.RawMessage
}

// ChapterRef is a glossa:ChapterSelector: the chapter's place in the reading order (0-based) and the words in it, as
// UTF-16 code units into the chapter's text: every text node under <body> joined in document order, nothing added between them.
type ChapterRef struct {
	Spine      int
	Start, End int
}

// VerseRef is a glossa:VerseSelector.
type VerseRef struct {
	Start, End    string // OSIS: Isa.64.1
	Versification string
	StartOffset   *int
	EndOffset     *int
}

// NewID makes the id an annotation gets for a Glossa highlight: a urn:uuid derived from the highlight's id, so
// exporting twice gives the same ids and a file written here is recognised when it comes back.
func NewID(highlightID string) string {
	h := sha256.Sum256([]byte("glossa-highlight:" + highlightID))
	h[6] = h[6]&0x0f | 0x50 // version 5 style
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

// ToAnnotation writes a highlight as an annotation.
func ToAnnotation(m Mark) Annotation {
	var a Annotation
	if len(m.Original) > 0 {
		_ = json.Unmarshal(m.Original, &a)
	}
	a.Context = json.RawMessage(`"` + Context + `"`)
	a.Type = "Annotation"
	a.ID = m.AnnotationID
	if a.ID == "" {
		a.ID = NewID(m.ID)
	}
	if !m.Created.IsZero() {
		a.Created = stamp(m.Created)
	} else if a.Created == "" {
		a.Created = stamp(time.Unix(0, 0))
	}
	a.Motivation = "highlighting"
	if strings.TrimSpace(m.Note) != "" {
		a.Motivation = "commenting"
	}
	a.Target.Source = m.Source
	a.Target.Selector = mergeSelectors(a.Target.Selector, selectorsFor(m))
	if m.Page != "" || len(m.Headings) > 0 {
		if a.Target.Meta == nil {
			a.Target.Meta = &Meta{}
		}
		if m.Page != "" {
			a.Target.Meta.Page = m.Page
		}
		if len(m.Headings) > 0 {
			a.Target.Meta.Headings = m.Headings
		}
	}
	if a.Body == nil {
		a.Body = &Body{}
	}
	b := a.Body
	b.Type, b.Value = "TextualBody", m.Note
	if m.Note != "" {
		b.Format = "text/markdown"
	} else {
		b.Format = ""
	}
	b.Color, b.Highlight = NearestColour(m.Colour), Look(m.Look)
	b.Tags = m.Tags
	if m.Language != "" {
		b.Language = m.Language
	}
	return a
}

// selectorsFor writes the selectors Glossa knows for a highlight.
func selectorsFor(m Mark) []Selector {
	var out []Selector
	if m.Quote.Exact != "" {
		out = append(out, NewSelector(TextQuote, "exact", m.Quote.Exact, "prefix", m.Quote.Prefix, "suffix", m.Quote.Suffix))
	}
	if m.CFI != nil {
		out = append(out, NewSelector(CFI, "value", m.CFI.String()))
	}
	if m.Progression != nil {
		out = append(out, NewSelector(Progression, "value", float64(int64(*m.Progression*1e6+0.5))/1e6))
	}
	for _, b := range m.Boxes {
		out = append(out, NewSelector(Spatial, "value", b.String()))
	}
	if c := m.Chapter; c != nil {
		out = append(out, NewSelector(Chapter, "spine", c.Spine, "startOffset", c.Start, "endOffset", c.End))
	}
	if m.PageIndex != nil {
		s := NewSelector(Page, "page", *m.PageIndex)
		s.set("boxes", corners(m.Boxes))
		out = append(out, s)
	}
	if v := m.Verse; v != nil {
		s := NewSelector(Verse, "start", v.Start, "end", v.End, "versification", v.Versification)
		if v.StartOffset != nil && v.EndOffset != nil {
			s.set("startOffset", *v.StartOffset)
			s.set("endOffset", *v.EndOffset)
		}
		out = append(out, s)
	}
	return out
}

// writes are the selector types ToAnnotation writes itself; an original's selectors of these types are
// replaced by the new ones, and every other selector in it stays.
var writes = map[string]bool{TextQuote: true, CFI: true, Progression: true, Spatial: true, Verse: true, Chapter: true, Page: true}

func mergeSelectors(original, mine []Selector) []Selector {
	var out []Selector
	for _, s := range original {
		if !writes[s.Type()] {
			out = append(out, s)
		}
	}
	return append(mine, out...)
}

// NewSet wraps annotations as a file for a book.
func NewSet(about About, items []Annotation, title, appVersion string, now time.Time) Set {
	gen, _ := json.Marshal(map[string]string{"id": "https://github.com/Perlsowisdom/glossa", "type": "Software", "name": "Glossa " + appVersion,
		"homepage": "https://github.com/Perlsowisdom/glossa"})
	h := sha256.Sum256([]byte(fmt.Sprint(about.Title, about.Identifier, now.UnixNano())))
	return Set{Context: json.RawMessage(`"` + Context + `"`), ID: fmt.Sprintf("urn:uuid:%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16]),
		Type: "AnnotationSet", Generator: gen, Generated: stamp(now), Title: title, About: about, Items: items}
}

// Place is what an annotation says, read for placing it: the selectors Glossa understands, in the order it
// tries them, and the look and the note.
type Place struct {
	ID           string
	Created      time.Time
	Colour, Look string
	Note         string
	Tags         []string
	Language     string
	Source       string
	Page         string
	Headings     []Heading

	Verse *VerseRef
	CFI   *CFIRange
	Boxes []Box
	// Chapter and PageIndex are what the glossa: selectors say (PageIndex is -1 when there is none); PageBoxes are the
	// corners of a PageSelector as boxes, for when the annotation has no SpatialSelector.
	Chapter     *ChapterRef
	PageIndex   int
	PageBoxes   []Box
	Quote       Quote
	HasQuote    bool
	Progression float64 // -1 when the annotation has none

	// Bookmark is true when the annotation selects no words, so it is not a highlight.
	Bookmark bool
	// Problems lists selectors that were there and could not be read; the annotation can still be placed by the rest.
	Problems []string
	Original json.RawMessage
}

// Read reads one annotation for placing.
func Read(a Annotation) Place {
	p := Place{ID: a.ID, Source: a.Target.Source, Progression: -1, PageIndex: -1, Colour: "yellow", Look: "solid"}
	if t, err := time.Parse(time.RFC3339, a.Created); err == nil {
		p.Created = t
	}
	if a.Target.Meta != nil {
		p.Page, p.Headings = a.Target.Meta.Page, a.Target.Meta.Headings
	}
	if b := a.Body; b != nil {
		p.Note, p.Tags, p.Language = b.Value, b.Tags, b.Language
		if b.Color != "" {
			p.Colour = NearestColour(b.Color)
		}
		p.Look = Look(b.Highlight)
	}
	for _, s := range a.Target.Selector {
		switch s.Type() {
		case TextQuote:
			if s.Str("exact") != "" {
				p.Quote = Quote{Prefix: s.Str("prefix"), Exact: s.Str("exact"), Suffix: s.Str("suffix")}
				p.HasQuote = true
			}
		case CFI:
			readCFI(&p, s.Str("value"))
		case Fragment:
			if strings.Contains(s.Str("conformsTo"), "epub-cfi") && p.CFI == nil {
				readCFI(&p, s.Str("value"))
			}
		case Progression:
			if v, ok := s.Num("value"); ok && v >= 0 && v <= 1 {
				p.Progression = v
			}
		case Spatial:
			if b, err := ParseBox(s.Str("value")); err != nil {
				p.Problems = append(p.Problems, "a box on the page that could not be read")
			} else {
				p.Boxes = append(p.Boxes, b)
			}
		case Chapter:
			sp, okS := s.Num("spine")
			a, okA := s.Num("startOffset")
			b, okB := s.Num("endOffset")
			if okS && okA && okB && sp >= 0 && a >= 0 && b > a {
				p.Chapter = &ChapterRef{Spine: int(sp), Start: int(a), End: int(b)}
			} else {
				p.Problems = append(p.Problems, "a chapter place that could not be read")
			}
		case Page:
			if n, ok := s.Num("page"); ok && n >= 0 {
				p.PageIndex = int(n)
			}
			p.PageBoxes = append(p.PageBoxes, boxesFromCorners(s["boxes"])...)
		case Verse:
			p.Verse = &VerseRef{Start: s.Str("start"), End: s.Str("end"), Versification: s.Str("versification")}
			a, okA := s.Num("startOffset")
			b, okB := s.Num("endOffset")
			if okA && okB && a >= 0 && b >= 0 {
				x, y := int(a), int(b)
				p.Verse.StartOffset, p.Verse.EndOffset = &x, &y
			}
		}
	}
	p.Bookmark = !p.HasQuote && p.CFI == nil && len(p.Boxes) == 0 && p.Verse == nil && p.Chapter == nil && len(p.PageBoxes) == 0
	if raw, err := json.Marshal(a); err == nil {
		p.Original = raw
	}
	return p
}

func readCFI(p *Place, value string) {
	r, err := ParseCFI(value)
	if err != nil {
		p.Problems = append(p.Problems, "a position in the book that could not be read")
		return
	}
	p.CFI = &r
}

// corners writes boxes as [left, top, right, bottom], each a fraction of the page from 0 to 1.
func corners(boxes []Box) [][4]float64 {
	r6 := func(v float64) float64 { return float64(int64(v*1e6+0.5)) / 1e6 }
	out := make([][4]float64, 0, len(boxes))
	for _, b := range boxes {
		if !b.Percent {
			continue
		}
		out = append(out, [4]float64{r6(b.X / 100), r6(b.Y / 100), r6((b.X + b.W) / 100), r6((b.Y + b.H) / 100)})
	}
	return out
}

// boxesFromCorners reads a PageSelector's "boxes": a list of [left, top, right, bottom] fractions of the page. A box that
// is not four numbers in order from 0 to 1 is left out.
func boxesFromCorners(raw json.RawMessage) []Box {
	var list [][]float64
	if json.Unmarshal(raw, &list) != nil {
		return nil
	}
	var out []Box
	for _, c := range list {
		if len(c) != 4 || c[0] < 0 || c[1] < 0 || c[2] > 1.01 || c[3] > 1.01 || c[2] <= c[0] || c[3] <= c[1] {
			continue
		}
		out = append(out, Box{X: c[0] * 100, Y: c[1] * 100, W: (c[2] - c[0]) * 100, H: (c[3] - c[1]) * 100, Percent: true})
	}
	return out
}
