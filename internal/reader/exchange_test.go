package reader

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/bible"
	"github.com/Perlsowisdom/glossa/internal/licence"
)

// The tests here use only the books made in reader_test.go and a tiny Bible written to a temporary folder.

func exportOf(e *env, params map[string]any) (ExportResult, map[string]any) {
	e.t.Helper()
	var res ExportResult
	e.must("highlight.export", params, &res)
	var doc map[string]any
	if err := json.Unmarshal([]byte(res.Data), &doc); err != nil {
		e.t.Fatalf("the file is not JSON: %v\n%s", err, res.Data)
	}
	return res, doc
}

func importOf(e *env, params map[string]any) ImportResult {
	e.t.Helper()
	var res ImportResult
	e.must("highlight.import", params, &res)
	return res
}

func asData(t *testing.T, doc any) string {
	t.Helper()
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func items(doc map[string]any) []map[string]any {
	var out []map[string]any
	for _, x := range doc["items"].([]any) {
		out = append(out, x.(map[string]any))
	}
	return out
}

// selectors of one type in an annotation.
func selectorsOf(a map[string]any, typ string) []map[string]any {
	var out []map[string]any
	for _, x := range a["target"].(map[string]any)["selector"].([]any) {
		if s := x.(map[string]any); s["type"] == typ {
			out = append(out, s)
		}
	}
	return out
}

// shape is what a highlight keeps, without its id and date.
type shape struct {
	Style, Text, Ref string
	Loc              Anchor
	Note             string
	Tags             string
}

func shapes(list []Highlight) []shape {
	out := make([]shape, len(list))
	for i, h := range list {
		s := shape{Style: h.Style, Text: h.Text, Ref: h.Ref, Note: h.Note, Tags: strings.Join(h.Tags, ",")}
		if h.Locator != nil {
			s.Loc = *h.Locator
			s.Loc.CFI = ""
		}
		if h.Range != nil {
			s.Ref += "|" + asDataString(h.Range)
		}
		out[i] = s
	}
	return out
}

func asDataString(v any) string { b, _ := json.Marshal(v); return string(b) }

func deleteAll(e *env, list []Highlight) {
	for _, h := range list {
		e.must("highlight.delete", map[string]any{"id": h.ID}, nil)
	}
}

func sameShapes(t *testing.T, got, want []shape) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d highlights, want %d:\n%+v\n%+v", len(got), len(want), got, want)
	}
	for i := range got {
		if asDataString(got[i]) != asDataString(want[i]) {
			t.Errorf("highlight %d:\n got %+v\nwant %+v", i, got[i], want[i])
		}
	}
}

// Chapter two's second paragraph is "All things work together for good (Romans 8:28–30)."
func TestExchangeEPUBRoundTrip(t *testing.T) {
	e := setup(t)
	book := e.items["epub"]
	e.must("highlight.create", map[string]any{"item_id": book, "style": "green-underline",
		"locator": Anchor{Section: 2, Para: 2, Offset: 4, EndPara: 2, EndOffset: 33, Text: "things work together for good"}}, nil)
	e.must("highlight.create", map[string]any{"item_id": book, "style": "orange-outline",
		"locator": Anchor{Section: 1, Para: 2, Offset: 4, EndPara: 2, EndOffset: 24, Text: "righteous shall live"}}, nil)
	before := bookList(e, book)
	if len(before) != 2 {
		t.Fatalf("made %d highlights", len(before))
	}
	_, doc := exportOf(e, map[string]any{"item_id": book})
	its := items(doc)
	if len(its) != 2 {
		t.Fatalf("the file holds %d annotations", len(its))
	}
	for _, a := range its {
		if len(selectorsOf(a, "TextQuoteSelector")) != 1 || len(selectorsOf(a, "EPUBCFISelector")) != 1 || len(selectorsOf(a, "ProgressionSelector")) != 1 {
			t.Fatalf("an EPUB annotation needs a quote, a CFI and a progression: %v", a["target"])
		}
	}
	// The colour and the look are the body's.
	body := its[0]["body"].(map[string]any)
	if body["color"] == "" || body["highlight"] == "" {
		t.Fatalf("body %v", body)
	}

	// Back from the file, by every selector.
	deleteAll(e, before)
	r := importOf(e, map[string]any{"data": asData(t, doc), "item_id": book})
	if r.Added != 2 || r.Unplaced != 0 {
		t.Fatalf("import %+v", r)
	}
	sameShapes(t, shapes(bookList(e, book)), shapes(before))

	// The CFI alone places it too: take the quotes out and do it again.
	deleteAll(e, bookList(e, book))
	for _, a := range its {
		t := a["target"].(map[string]any)
		var keep []any
		for _, s := range t["selector"].([]any) {
			if s.(map[string]any)["type"] != "TextQuoteSelector" {
				keep = append(keep, s)
			}
		}
		t["selector"] = keep
	}
	r = importOf(e, map[string]any{"data": asData(t, doc), "item_id": book})
	if r.Added != 2 || r.Unplaced != 0 {
		t.Fatalf("import by CFI %+v", r)
	}
	got := shapes(bookList(e, book))
	for i := range got {
		got[i].Text = before[i].Text // the text comes from the book, so it must match anyway
	}
	sameShapes(t, got, shapes(before))
}

func TestExchangePDFRoundTrip(t *testing.T) {
	e := setup(t)
	book := e.items["pdf"]
	e.must("highlight.create", map[string]any{"item_id": book, "style": "blue-strikethrough",
		"locator": Anchor{Section: 2, Page: 2, Text: "propitiation", Rects: [][4]float64{{0.125, 0.25, 0.25, 0.02}, {0.125, 0.28, 0.1, 0.02}}}}, nil)
	before := bookList(e, book)
	_, doc := exportOf(e, map[string]any{"item_id": book})
	its := items(doc)
	if len(its) != 1 || len(selectorsOf(its[0], "SpatialSelector")) != 2 {
		t.Fatalf("a PDF annotation has one spatial selector for each box: %v", doc)
	}
	if src := its[0]["target"].(map[string]any)["source"].(string); !strings.Contains(src, "page=2") {
		t.Fatalf("source %q does not name the page", src)
	}
	deleteAll(e, before)
	r := importOf(e, map[string]any{"data": asData(t, doc), "item_id": book})
	if r.Added != 1 || r.Unplaced != 0 {
		t.Fatalf("import %+v", r)
	}
	got := bookList(e, book)
	if len(got) != 1 || got[0].Style != "blue-strikethrough" || got[0].Locator.Page != 2 || len(got[0].Locator.Rects) != 2 {
		t.Fatalf("after import %+v", got)
	}
	for i, r := range got[0].Locator.Rects {
		for j, v := range r {
			if d := v - before[0].Locator.Rects[i][j]; d > 0.0005 || d < -0.0005 {
				t.Errorf("box %d is %v, was %v", i, r, before[0].Locator.Rects[i])
			}
		}
	}
}

const tinyOSIS = `<?xml version="1.0" encoding="UTF-8"?>
<osis xmlns="http://www.bibletechnologies.net/2003/OSIS/namespace"><osisText osisIDWork="T" xml:lang="en">
<header><work osisWork="T"><title>Test Bible</title></work></header>
<div type="book" osisID="John"><chapter osisID="John.3">
<verse osisID="John.3.16">For God so loved the world, that he gave his only begotten Son.</verse>
<verse osisID="John.3.17">For God sent not his Son into the world to condemn the world.</verse>
</chapter></div>
<div type="book" osisID="Rom"><chapter osisID="Rom.8">
<verse osisID="Rom.8.28">And we know that all things work together for good to them that love God.</verse>
</chapter></div></osisText></osis>`

func installBible(e *env) {
	e.t.Helper()
	lib := bible.NewLibrary(filepath.Join(e.data, "modules"))
	e.t.Cleanup(lib.Close)
	bible.RegisterLibrary(e.reg, lib)
	path := filepath.Join(e.data, "t.xml")
	if err := os.WriteFile(path, []byte(tinyOSIS), 0o644); err != nil {
		e.t.Fatal(err)
	}
	pd, _ := licence.Defaults(licence.PublicDomain, "")
	if _, _, err := lib.Install(context.Background(), bible.InstallOptions{Path: path, ID: "tb", Name: "Test Bible", Abbreviation: "TB", Licence: pd}); err != nil {
		e.t.Fatal(err)
	}
}

func bibleList(e *env) []Highlight {
	var list []Highlight
	e.must("highlight.list", map[string]any{"module": "tb"}, &list)
	var out []Highlight
	for _, h := range list {
		if h.ItemID == "" {
			out = append(out, h)
		}
	}
	return out
}

func TestExchangeBibleRoundTrip(t *testing.T) {
	e := setup(t)
	installBible(e)
	e.must("highlight.create", map[string]any{"ref": "John 3:16-17", "style": "pink-underline"}, nil)
	e.must("highlight.create", map[string]any{"ref": "Romans 8:28", "style": "orange", "module": "tb",
		"range": VerseRange{Start: TextPoint{Verse: 45008028, Offset: 20}, End: TextPoint{Verse: 45008028, Offset: 45}}, "quote": "all things work together"}, nil)
	before := bibleList(e)
	if len(before) != 2 {
		t.Fatalf("made %+v", before)
	}
	_, doc := exportOf(e, map[string]any{"module": "tb"})
	its := items(doc)
	if len(its) != 2 {
		t.Fatalf("the file holds %d annotations", len(its))
	}
	for _, a := range its {
		if len(selectorsOf(a, "glossa:VerseSelector")) != 1 {
			t.Fatalf("a Bible annotation has a verse selector: %v", a["target"])
		}
	}
	deleteAll(e, before)
	r := importOf(e, map[string]any{"data": asData(t, doc), "module": "tb"})
	if r.Kind != "bible" || r.Added != 2 || r.Unplaced != 0 {
		t.Fatalf("import %+v", r)
	}
	got := bibleList(e)
	sameShapes(t, shapes(got), shapes(before))
}

// A file from another app: a note, tags, a fragment CFI, a selector and fields Glossa does not know.
func otherApp(source string, sel ...any) map[string]any {
	return map[string]any{
		"@context": "http://www.w3.org/ns/anno.jsonld", "id": "urn:uuid:11111111-1111-4111-8111-111111111111", "type": "AnnotationSet",
		"x-reader": map[string]any{"profile": "teacher"},
		"about":    map[string]any{"dc:title": "Lectures on Romans", "dc:creator": []string{"Martin Luther"}, "x-reader:edition": "second"},
		"items": []any{map[string]any{
			"id": "urn:uuid:aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "type": "Annotation", "motivation": "commenting", "created": "2026-09-20T08:30:00Z",
			"x-reader-flag": "keep me",
			"target":        map[string]any{"source": source, "selector": sel, "meta": map[string]any{"page": "12", "x-reader-meta": "yes"}},
			"body":          map[string]any{"type": "TextualBody", "value": "Remember **this**", "format": "text/markdown", "color": "orange", "highlight": "strikethrough", "tags": []string{"faith", "law"}},
		}},
	}
}

func TestExchangeKeepsNotesTagsAndWhatItDoesNotKnow(t *testing.T) {
	e := setup(t)
	book := e.items["epub"]
	// Chapter two's "things work together for good", by the older fragment CFI alone, and an unknown selector.
	doc := otherApp("text/ch2.xhtml",
		map[string]any{"type": "FragmentSelector", "conformsTo": "http://www.idpf.org/epub/linking/cfi/epub-cfi.html", "value": "epubcfi(/6/4!/2/4,/1:4,/1:33)"},
		map[string]any{"type": "x-reader:Region", "id": 7})
	r := importOf(e, map[string]any{"data": asData(t, doc), "item_id": book})
	if r.Added != 1 || r.Unplaced != 0 {
		t.Fatalf("import %+v", r)
	}
	list := bookList(e, book)
	if len(list) != 1 || list[0].Text != "things work together for good" || list[0].Style != "orange-strikethrough" ||
		list[0].Note != "Remember **this**" || strings.Join(list[0].Tags, ",") != "faith,law" {
		t.Fatalf("after import %+v", list)
	}
	_, out := exportOf(e, map[string]any{"item_id": book})
	a := items(out)[0]
	if a["x-reader-flag"] != "keep me" || a["id"] != "urn:uuid:aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa" {
		t.Fatalf("the annotation lost its own fields: %v", a)
	}
	if len(selectorsOf(a, "x-reader:Region")) != 1 {
		t.Fatalf("the unknown selector is gone: %v", a["target"])
	}
	body := a["body"].(map[string]any)
	if body["value"] != "Remember **this**" || body["color"] != "orange" || body["highlight"] != "strikethrough" || len(body["tags"].([]any)) != 2 {
		t.Fatalf("body %v", body)
	}
	if m := a["target"].(map[string]any)["meta"].(map[string]any); m["x-reader-meta"] != "yes" {
		t.Fatalf("meta %v", m)
	}

	// The same file again adds nothing, and an unplaced one is not listed twice.
	doc["items"] = append(doc["items"].([]any), map[string]any{
		"id": "urn:uuid:bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", "type": "Annotation", "created": "2026-09-21T08:30:00Z",
		"target": map[string]any{"source": "text/ch2.xhtml", "selector": []any{map[string]any{"type": "TextQuoteSelector", "exact": "words that are nowhere in the book"}}},
		"body":   map[string]any{"type": "TextualBody", "value": ""},
	})
	r = importOf(e, map[string]any{"data": asData(t, doc), "item_id": book})
	if r.Added != 0 || r.Unplaced != 1 {
		t.Fatalf("second import %+v", r)
	}
	r = importOf(e, map[string]any{"data": asData(t, doc), "item_id": book})
	if r.Added != 0 {
		t.Fatalf("third import %+v", r)
	}
	if got := bookList(e, book); len(got) != 1 {
		t.Fatalf("importing again changed the book: %+v", got)
	}
	var un []UnplacedHighlight
	e.must("highlight.unplaced", map[string]any{"item_id": book}, &un)
	if len(un) != 1 || un[0].Text != "words that are nowhere in the book" {
		t.Fatalf("couldn't place: %+v", un)
	}
	// Removing it from the list leaves the highlights alone.
	e.must("highlight.unplaced.remove", map[string]any{"id": un[0].ID}, nil)
	e.must("highlight.unplaced", map[string]any{"item_id": book}, &un)
	if len(un) != 0 || len(bookList(e, book)) != 1 {
		t.Fatalf("after removing: %+v", un)
	}
}

func TestExchangeQuoteNeedsItsWordsAroundIt(t *testing.T) {
	e := setupWith(t, map[string][]byte{"echo.md": []byte("# Echo\n\nfirst: the same words end one\n\nsecond: the same words end two\n")})
	book := e.titles["Echo"]
	quote := func(id, prefix, exact, suffix string) map[string]any {
		return map[string]any{"id": id, "type": "Annotation", "created": "2026-07-01T12:00:00Z",
			"target": map[string]any{"source": "ignored.html", "selector": []any{map[string]any{"type": "TextQuoteSelector", "prefix": prefix, "exact": exact, "suffix": suffix}}},
			"body":   map[string]any{"type": "TextualBody", "value": "", "color": "blue"}}
	}
	doc := map[string]any{"type": "AnnotationSet", "about": map[string]any{"dc:title": "Echo"}, "items": []any{
		quote("urn:uuid:eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee", "second: ", "the same words", " end two"),
		quote("urn:uuid:ffffffff-ffff-4fff-8fff-ffffffffffff", "", "the same words", ""),
	}}
	r := importOf(e, map[string]any{"data": asData(t, doc), "item_id": book})
	if r.Added != 1 || r.Unplaced != 1 {
		t.Fatalf("import %+v", r)
	}
	list := bookList(e, book)
	if len(list) != 1 || list[0].Text != "the same words" || list[0].Locator.Offset != len("second: ") {
		t.Fatalf("the one with its words around it goes to the second paragraph: %+v", list)
	}
	var un []UnplacedHighlight
	e.must("highlight.unplaced", map[string]any{"item_id": book}, &un)
	if len(un) != 1 || un[0].Text != "the same words" {
		t.Fatalf("couldn't place: %+v", un)
	}
}

func TestExchangeNeverChangesWhatIsThere(t *testing.T) {
	e := setup(t)
	book := e.items["epub"]
	var mine Highlight
	e.must("highlight.create", map[string]any{"item_id": book, "style": "green",
		"locator": Anchor{Section: 2, Para: 2, Offset: 4, EndPara: 2, EndOffset: 20, Text: "things work toge"}}, &mine)
	// The file marks "work together for good", partly over it.
	doc := otherApp("text/ch2.xhtml", map[string]any{"type": "TextQuoteSelector", "exact": "work together for good", "prefix": "All things "})
	r := importOf(e, map[string]any{"data": asData(t, doc), "item_id": book})
	if r.Added != 1 {
		t.Fatalf("import %+v", r)
	}
	list := bookList(e, book)
	var kept bool
	for _, h := range list {
		if h.ID == mine.ID {
			kept = h.Style == "green" && h.Locator.Offset == 4 && h.Locator.EndOffset == 20 && h.Text == "things work toge"
		}
	}
	if !kept {
		t.Fatalf("your own highlight was changed: %+v", list)
	}
	for _, h := range list {
		if h.ID != mine.ID && (h.Locator.Offset < 20) {
			t.Fatalf("the new piece overlaps yours: %+v", h.Locator)
		}
	}
}

func TestExchangePreviewAddsNothingAndAsksForTheBook(t *testing.T) {
	e := setup(t)
	book := e.items["epub"]
	doc := otherApp("text/ch2.xhtml", map[string]any{"type": "TextQuoteSelector", "exact": "work together for good", "prefix": "All things "})
	r := importOf(e, map[string]any{"data": asData(t, doc), "item_id": book, "preview": true})
	if !r.Preview || r.Added != 1 || len(bookList(e, book)) != 0 {
		t.Fatalf("preview %+v", r)
	}
	// Without a book, the title and author name a guess, which is not used until it is confirmed.
	r = importOf(e, map[string]any{"data": asData(t, doc)})
	if !r.NeedsBook || r.Book == nil || r.Book.ItemID != book || len(bookList(e, book)) != 0 {
		t.Fatalf("a guess is confirmed first: %+v", r)
	}
	// Once confirmed and remembered, the file finds its book alone.
	importOf(e, map[string]any{"data": asData(t, doc), "item_id": book, "remember": true})
	deleteAll(e, bookList(e, book))
	doc["items"].([]any)[0].(map[string]any)["id"] = "urn:uuid:cccccccc-cccc-4ccc-8ccc-cccccccccccc"
	r = importOf(e, map[string]any{"data": asData(t, doc)})
	if r.NeedsBook || r.Added != 1 {
		t.Fatalf("a remembered book: %+v", r)
	}
}
