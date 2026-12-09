package reader

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf16"

	xhtml "golang.org/x/net/html"
)

// A chapter with text that is more than one UTF-16 unit a character (an emoji, a mathematical letter), an accent written as a
// base letter and a combining mark, an entity, text split by inline elements, and text in head and script that is not part of
// the body.
const unicodeChapter = `<?xml version="1.0" encoding="UTF-8"?>
<html xmlns="http://www.w3.org/1999/xhtml"><head><title>Ünï</title><style>p{color:red}</style></head>
<body><h1>Chapitre</h1>
<p>Début 😀 de l’été: <em>𝔊race</em> &amp; e&#769;lan abounds in the new age, and the faith of Abraham stood firm.</p>
<script>var gone = "hidden";</script>
<p>Second 😀😀 paragraph: the faith of Abraham is the faith of Abraham’s sons, so grace upon grace.</p>
</body></html>`

func unicodeEPUB(t *testing.T) []byte {
	return zipBytes(t, [][2]string{
		{"mimetype", "application/epub+zip"},
		{"META-INF/container.xml", `<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`},
		{"OEBPS/content.opf", `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0" unique-identifier="uid"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
<dc:identifier id="uid">urn:uuid:2</dc:identifier><dc:title>Unicode Book</dc:title><dc:creator>A. Writer</dc:creator></metadata>
<manifest><item id="a" href="a.xhtml" media-type="application/xhtml+xml"/><item id="b" href="b.xhtml" media-type="application/xhtml+xml"/></manifest>
<spine><itemref idref="a"/><itemref idref="b"/></spine></package>`},
		{"OEBPS/a.xhtml", `<html xmlns="http://www.w3.org/1999/xhtml"><body><p>First chapter, nothing to see.</p></body></html>`},
		{"OEBPS/b.xhtml", unicodeChapter},
	})
}

// bodyUnits is the chapter's body text as UTF-16 units, read with a different parser from the one under test: the HTML5 tree
// builder, then every text node under <body> in document order, joined with nothing between.
func bodyUnits(t *testing.T, doc string) []uint16 {
	t.Helper()
	root, err := xhtml.Parse(strings.NewReader(doc))
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	var in func(n *xhtml.Node)
	in = func(n *xhtml.Node) {
		if n.Type == xhtml.TextNode {
			sb.WriteString(n.Data)
		}
		if n.Type == xhtml.ElementNode && (n.Data == "script" || n.Data == "style") {
			return
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			in(c)
		}
	}
	var find func(n *xhtml.Node) *xhtml.Node
	find = func(n *xhtml.Node) *xhtml.Node {
		if n.Type == xhtml.ElementNode && n.Data == "body" {
			return n
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			if b := find(c); b != nil {
				return b
			}
		}
		return nil
	}
	in(find(root))
	return utf16.Encode([]rune(sb.String()))
}

func unitsOf(s string) int { return len(utf16.Encode([]rune(s))) }

func TestChapterOffsetsCountUTF16AndRoundTrip(t *testing.T) {
	e := setupWith(t, map[string][]byte{"unicode.epub": unicodeEPUB(t)})
	book := e.titles["Unicode Book"]
	para1 := "Début 😀 de l’été: 𝔊race & élan abounds in the new age, and the faith of Abraham stood firm."
	words := "𝔊race & élan abounds"
	off := unitsOf(para1[:strings.Index(para1, words)])
	e.must("highlight.create", map[string]any{"item_id": book, "style": "blue", "locator": Anchor{Section: 2, Para: 2, Offset: off, EndPara: 2, EndOffset: off + unitsOf(words), Text: words}}, nil)
	words2 := "faith of Abraham’s sons"
	p2 := "Second 😀😀 paragraph: the faith of Abraham is the faith of Abraham’s sons, so grace upon grace."
	off2 := unitsOf(p2[:strings.Index(p2, words2)])
	e.must("highlight.create", map[string]any{"item_id": book, "style": "green", "locator": Anchor{Section: 2, Para: 3, Offset: off2, EndPara: 3, EndOffset: off2 + unitsOf(words2), Text: words2}}, nil)
	before := bookList(e, book)
	if len(before) != 2 {
		t.Fatalf("made %d highlights", len(before))
	}

	_, doc := exportOf(e, map[string]any{"item_id": book})
	body := bodyUnits(t, unicodeChapter)
	for i, a := range items(doc) {
		sel := selectorsOf(a, "glossa:ChapterSelector")
		if len(sel) != 1 {
			t.Fatalf("annotation %d has %d chapter selectors: %v", i, len(sel), a["target"])
		}
		spine, start, end := int(sel[0]["spine"].(float64)), int(sel[0]["startOffset"].(float64)), int(sel[0]["endOffset"].(float64))
		quote := selectorsOf(a, "TextQuoteSelector")[0]["exact"].(string)
		if spine != 1 {
			t.Errorf("spine %d, want 1 (0-based)", spine)
		}
		// The offsets are in UTF-16 units into the body text, whatever the characters are.
		if got := string(utf16.Decode(body[start:end])); got != quote {
			t.Errorf("annotation %d: body[%d:%d] is %q, the quote is %q", i, start, end, got, quote)
		}
		if end-start != unitsOf(quote) {
			t.Errorf("annotation %d: %d units for a quote of %d", i, end-start, unitsOf(quote))
		}
	}
	// A count in code points or bytes would be off by the astral characters before the first quote.
	first := selectorsOf(items(doc)[0], "glossa:ChapterSelector")[0]
	if r := []rune(string(utf16.Decode(body[:int(first["startOffset"].(float64))]))); len(r) == int(first["startOffset"].(float64)) {
		t.Errorf("the fixture has no character beyond the first plane before the quote, so it does not test UTF-16")
	}

	// Back from the file with only the chapter's place: no quote, no CFI, no progression.
	only := func(keepQuote bool, shift int) string {
		var d map[string]any
		mustJSON(t, asData(t, doc), &d)
		for _, a := range items(d) {
			tg := a["target"].(map[string]any)
			var keep []any
			for _, s := range tg["selector"].([]any) {
				m := s.(map[string]any)
				switch m["type"] {
				case "glossa:ChapterSelector":
					m["startOffset"] = m["startOffset"].(float64) + float64(shift)
					m["endOffset"] = m["endOffset"].(float64) + float64(shift)
					keep = append(keep, m)
				case "TextQuoteSelector":
					if keepQuote {
						keep = append(keep, m)
					}
				}
			}
			tg["selector"] = keep
			tg["source"] = "elsewhere"
		}
		return asData(t, d)
	}
	deleteAll(e, before)
	r := importOf(e, map[string]any{"data": only(false, 0), "item_id": book})
	if r.Added != 2 || r.Unplaced != 0 {
		t.Fatalf("import by offsets alone %+v", r)
	}
	sameShapes(t, shapes(bookList(e, book)), shapes(before))

	// Offsets that no longer fit the words: the words decide.
	deleteAll(e, bookList(e, book))
	r = importOf(e, map[string]any{"data": only(true, 7), "item_id": book})
	if r.Added != 2 || r.Unplaced != 0 {
		t.Fatalf("import with wrong offsets %+v", r)
	}
	sameShapes(t, shapes(bookList(e, book)), shapes(before))

	// Offsets with no words and nothing else that fit nowhere are not guessed.
	deleteAll(e, bookList(e, book))
	r = importOf(e, map[string]any{"data": only(false, 100000), "item_id": book})
	if r.Added != 0 || r.Unplaced != 2 {
		t.Fatalf("import with offsets outside the chapter %+v", r)
	}
}

func TestPDFPlaceRoundTripsThroughPageAndCorners(t *testing.T) {
	e := setup(t)
	book := e.items["pdf"]
	e.must("highlight.create", map[string]any{"item_id": book, "style": "pink", "locator": Anchor{Section: 2, Page: 2, Text: "propitiation", Rects: [][4]float64{{0.125, 0.25, 0.25, 0.02}}}}, nil)
	before := bookList(e, book)
	_, doc := exportOf(e, map[string]any{"item_id": book})
	sel := selectorsOf(items(doc)[0], "glossa:PageSelector")
	if len(sel) != 1 || sel[0]["page"].(float64) != 1 {
		t.Fatalf("page selector %v: want page 1, the second page counted from 0", sel)
	}
	box := sel[0]["boxes"].([]any)[0].([]any)
	for i, want := range []float64{0.125, 0.25, 0.375, 0.27} { // left, top, right, bottom
		if d := box[i].(float64) - want; d > 1e-5 || d < -1e-5 {
			t.Errorf("corner %d is %v, want %v", i, box[i], want)
		}
	}
	// Back from the file with only that place.
	deleteAll(e, before)
	for _, a := range items(doc) {
		tg := a["target"].(map[string]any)
		var keep []any
		for _, s := range tg["selector"].([]any) {
			if s.(map[string]any)["type"] == "glossa:PageSelector" {
				keep = append(keep, s)
			}
		}
		tg["selector"] = keep
		tg["source"] = "elsewhere"
		delete(tg, "meta")
	}
	r := importOf(e, map[string]any{"data": asData(t, doc), "item_id": book})
	if r.Added != 1 || r.Unplaced != 0 {
		t.Fatalf("import by page and corners %+v", r)
	}
	got := bookList(e, book)
	if len(got) != 1 || got[0].Locator.Page != 2 || len(got[0].Locator.Rects) != 1 {
		t.Fatalf("after import %+v", got)
	}
	for j, v := range got[0].Locator.Rects[0] {
		if d := v - before[0].Locator.Rects[0][j]; d > 0.0005 || d < -0.0005 {
			t.Errorf("box %v, was %v", got[0].Locator.Rects[0], before[0].Locator.Rects[0])
			break
		}
	}
}

func mustJSON(t *testing.T, s string, into any) {
	t.Helper()
	if err := json.Unmarshal([]byte(s), into); err != nil {
		t.Fatal(err)
	}
}
