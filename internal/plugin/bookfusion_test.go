package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/Perlsowisdom/glossa/internal/connect"
	"github.com/Perlsowisdom/glossa/internal/reader"
)

// The BookFusion plugin against a fake BookFusion (T68b): signing in, adding and matching books, highlights both ways, the reading
// position, reading time, and what happens when BookFusion can't be reached.

func joined(notes []string) string { return strings.Join(notes, " | ") }

func TestBookFusionSignInWaitsForTheCodeToBeApprovedAndKeepsTheTokenOnlyInThePasswordStore(t *testing.T) {
	f := newFakeBF(t)
	f.pending = 2
	g := newBFRig(t, f)
	if s := g.status(); !strings.Contains(s, "Not signed in") {
		t.Fatal(s)
	}
	notes, err := g.signIn()
	if err != nil || !strings.Contains(joined(notes), "Signed in to BookFusion.") {
		t.Fatalf("%v %v", notes, err)
	}
	// Two "not yet" answers, then the token: the dialog came back each time with the address and the code.
	if len(g.dialogs) != 3 || f.polls != 3 {
		t.Fatalf("%d dialogs, %d polls", len(g.dialogs), f.polls)
	}
	if in := g.dialogs[0].Intro; !strings.Contains(in, "https://www.bookfusion.com/device") || !strings.Contains(in, "ABCD-EFGH") {
		t.Fatal(in)
	}
	if !strings.Contains(g.dialogs[1].Intro, "hasn’t confirmed yet") {
		t.Fatal(g.dialogs[1].Intro)
	}
	// The client id is Glossa's own, every time.
	for _, id := range f.clientIDs {
		if id != "glossa" {
			t.Fatalf("client id %q", id)
		}
	}
	if v, err := g.keys.Get(SecretName("bookfusion")); err != nil || v != bfToken {
		t.Fatalf("the token is not in the password store: %q %v", v, err)
	}
	// It is never in a setting or on the card.
	raw, _ := json.Marshal(g.card())
	if strings.Contains(string(raw), bfToken) {
		t.Fatal("the token is on the card")
	}
	if s := g.status(); !strings.Contains(s, "Signed in to BookFusion as reader@example.com.") || !strings.Contains(s, "No book is linked") || !strings.Contains(s, "reading time is not sent") && !strings.Contains(s, "Your reading time is not sent") {
		t.Fatal(s)
	}

	// Sign out clears it.
	if _, err := g.call("button", map[string]any{"id": "signout"}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := g.keys.Get(SecretName("bookfusion")); err == nil {
		t.Fatal("the token is still kept after signing out")
	}
	if s := g.status(); !strings.Contains(s, "Not signed in") {
		t.Fatal(s)
	}
}

func TestBookFusionSignInSaysPlainlyWhenTheCodeIsRefusedExpiredOrClosed(t *testing.T) {
	for mode, want := range map[string]string{"refused": "BookFusion said no", "expired": "ran out of time"} {
		f := newFakeBF(t)
		f.mode = mode
		g := newBFRig(t, f)
		notes, err := g.signIn()
		if err != nil || !strings.Contains(joined(notes), want) {
			t.Fatalf("%s: %v %v", mode, notes, err)
		}
		if _, err := g.keys.Get(SecretName("bookfusion")); err == nil {
			t.Fatalf("%s: a token was kept", mode)
		}
	}
	// Closing the dialog asks nothing more.
	f := newFakeBF(t)
	g := newBFRig(t, f)
	if _, err := g.call("button", map[string]any{"id": "signin"}, nil); err != nil || f.polls != 0 {
		t.Fatalf("%v %d polls", err, f.polls)
	}
}

func TestBookFusionSignInSaysSoWhenBookFusionHasNotEnabledGlossa(t *testing.T) {
	f := newFakeBF(t)
	f.mode = "noclient"
	g := newBFRig(t, f)
	_, err := g.signIn()
	if err == nil || !strings.Contains(err.Error(), "BookFusion hasn’t enabled Glossa yet") {
		t.Fatalf("%v", err)
	}
	if s := g.status(); !strings.Contains(s, "BookFusion hasn’t enabled Glossa yet") {
		t.Fatal(s)
	}
}

func TestBookFusionSignInAsksNoSoonerThanBookFusionsInterval(t *testing.T) {
	f := newFakeBF(t)
	f.interval = 30
	f.pending = 1
	g := newBFRig(t, f)
	presses := 0
	notes, err := g.call("button", map[string]any{"id": "signin"}, func(DialogSpec) map[string]any {
		presses++
		if presses > 2 {
			return nil // the person closes it
		}
		return map[string]any{"typed": true}
	})
	if err != nil || strings.Contains(joined(notes), "Signed in") {
		t.Fatalf("%v %v", notes, err)
	}
	// The second press came at once: Glossa did not ask again, and said why.
	if f.polls != 1 || !strings.Contains(g.dialogs[2].Intro, "no more than every 30 seconds") {
		t.Fatalf("%d polls; %q", f.polls, g.dialogs[2].Intro)
	}
}

// ---- the books and the fixtures ---------------------------------------------------------------------------------------------

// The chapter has non-ASCII text and characters beyond the first plane (two UTF-16 units each), so a count in code points or bytes would be
// wrong before most quotes.
const (
	bfP1 = "Début 😀 de l’été: grace upon grace."
	bfP2 = "Faith comes by hearing, and 😀 hearing by the word."
	bfP3 = "alpha bravo charlie delta echo foxtrot golf hotel india juliet kilo lima mike november oscar papa"
)

func bfChapterText() string { return "Chapter One" + bfP1 + bfP2 + bfP3 }

func bfEPUB() []byte { return testEPUB("Romans", "Paul", bfP1, bfP2, bfP3) }

func units(s string) int { return len(utf16.Encode([]rune(s))) }

// span is where the n-th occurrence of quote starts and ends in the chapter's text, in UTF-16 code units.
func bfSpan(quote string, nth int) (int, int) {
	text, from := bfChapterText(), 0
	for i := 0; ; i++ {
		at := strings.Index(text[from:], quote)
		if at < 0 {
			panic("no such quote")
		}
		if i == nth {
			start := units(text[:from+at])
			return start, start + units(quote)
		}
		from += at + len(quote)
	}
}

func bfAround(quote string, nth int) (string, string) {
	text, from := bfChapterText(), 0
	for i := 0; ; i++ {
		at := from + strings.Index(text[from:], quote)
		if i == nth {
			pre, post := []rune(text[:at]), []rune(text[at+len(quote):])
			if len(pre) > 16 {
				pre = pre[len(pre)-16:]
			}
			if len(post) > 16 {
				post = post[:16]
			}
			return string(pre), string(post)
		}
		from = at + len(quote)
	}
}

// A highlight as BookFusion has it, on the n-th occurrence of quote in the chapter.
func bfHighlightOn(quote string, nth int, color, note string) map[string]any {
	start, end := bfSpan(quote, nth)
	pre, post := bfAround(quote, nth)
	return map[string]any{"quote_text": quote, "quote_prefix": pre, "quote_suffix": post, "chapter_index": 0, "start_offset": start, "end_offset": end, "color": color, "note": note, "chapter_title": "Chapter One"}
}

// The same highlight as a Readium annotation, for putting it on the book in Glossa as if it had been made there.
func bfAnnotation(id, quote string, nth int, color, note string) map[string]any {
	start, end := bfSpan(quote, nth)
	pre, post := bfAround(quote, nth)
	return map[string]any{
		"type": "Annotation", "id": id, "motivation": "highlighting",
		"target": map[string]any{"source": "text/ch1.xhtml", "selector": []any{
			map[string]any{"type": "TextQuoteSelector", "exact": quote, "prefix": pre, "suffix": post},
			map[string]any{"type": "glossa:ChapterSelector", "spine": 0, "startOffset": start, "endOffset": end},
		}},
		"body": map[string]any{"type": "TextualBody", "value": note, "format": "text/markdown", "color": color, "highlight": "solid"},
	}
}

func (g *bfRig) place(book string, anns ...map[string]any) {
	g.t.Helper()
	var items []any
	for _, a := range anns {
		items = append(items, a)
	}
	data, _ := json.Marshal(map[string]any{"type": "AnnotationSet", "items": items})
	g.run("highlight.import", map[string]any{"item_id": book, "data": string(data)}, nil)
}

// export is the book's highlights as the plugin sees them: the Readium annotations.
func (g *bfRig) export(book string) []map[string]any {
	g.t.Helper()
	var out struct{ Data string }
	g.run("highlight.export", map[string]any{"item_id": book}, &out)
	var set struct{ Items []map[string]any }
	if err := json.Unmarshal([]byte(out.Data), &set); err != nil {
		g.t.Fatal(err)
	}
	return set.Items
}

func selectorOf(a map[string]any, kind string) map[string]any {
	for _, s := range a["target"].(map[string]any)["selector"].([]any) {
		if m := s.(map[string]any); m["type"] == kind {
			return m
		}
	}
	return nil
}

// bfWorld is a signed-in plugin, a BookFusion with Romans (book 7) and a book with no file Glossa can use, and Romans in the library.
func bfWorld(t *testing.T, gap ...string) (*bfRig, *fakeBF, string) {
	t.Helper()
	f := newFakeBF(t)
	f.books = []bfBook{
		{ID: 7, Title: "Romans", Authors: []string{"Paul"}, Formats: []string{"epub"}, Files: map[string][]byte{"epub": bfEPUB()}},
		{ID: 8, Title: "The Bondage of the Will", Authors: []string{"Martin Luther"}, Formats: []string{"mobi"}},
	}
	if len(gap) == 0 {
		gap = []string{"6e4"} // the plugin's own once-a-minute rule stays on, so only the test's own syncs run
	}
	g := newBFRig(t, f, gap...)
	g.on()
	return g, f, g.libraryBook("Romans.epub", bfEPUB())
}

// find is "Find in BookFusion…" on a book: it keeps the title as the search and picks the BookFusion book with this id ("none" for none).
func (g *bfRig) find(book, pick string) ([]string, error) {
	g.t.Helper()
	return g.call("menu", map[string]any{"id": "find", "where": "book", "itemId": book}, func(spec DialogSpec) map[string]any {
		out := map[string]any{}
		for _, f := range spec.Fields {
			switch f.ID {
			case "query":
				out["query"] = f.Default
			case "match":
				out["match"] = pick
			}
		}
		return out
	})
}

// linked is a library book matched to BookFusion's book 7, after whatever BookFusion already had for it was brought across.
func (g *bfRig) linked(book string) {
	g.t.Helper()
	if _, err := g.find(book, "7"); err != nil {
		g.t.Fatal(err)
	}
	if l := g.link("book", book); l == nil || l.OutsideID != "7" {
		g.t.Fatalf("not linked: %+v", l)
	}
}

func (g *bfRig) styles(book string) map[string]string {
	out := map[string]string{}
	for _, h := range g.highlights(book) {
		out[h.Text] = h.Style
	}
	return out
}

// writes counts what changed highlights in BookFusion.
func (f *fakeBF) writes() int {
	n := 0
	for _, r := range f.requests() {
		if r == "POST /api/user/highlights" || strings.HasPrefix(r, "PATCH ") || strings.HasPrefix(r, "DELETE ") {
			n++
		}
	}
	return n
}

// ---- adding and matching books -----------------------------------------------------------------------------------------------

func (g *bfRig) add(query string, pick map[string]string, more int) ([]string, error) {
	g.t.Helper()
	turns := 0
	return g.call("menu", map[string]any{"id": "add", "where": "work"}, func(spec DialogSpec) map[string]any {
		out := map[string]any{}
		for _, f := range spec.Fields {
			switch f.Type {
			case "text":
				out[f.ID] = query
			case "checkbox":
				turns++
				out[f.ID] = turns <= more // "show the next books" this many times
			case "mapping":
				rows := map[string]string{}
				for _, r := range f.Rows {
					for words, format := range pick {
						if strings.Contains(r.Label, words) {
							rows[r.ID] = format
						}
					}
				}
				out[f.ID] = rows
			}
		}
		return out
	})
}

func TestBookFusionBooksAreSearchedPagedAndAddedAndLinked(t *testing.T) {
	f := newFakeBF(t)
	f.books = []bfBook{
		{ID: 7, Title: "Romans", Authors: []string{"Paul"}, Formats: []string{"epub", "pdf"}, Files: map[string][]byte{"epub": bfEPUB()}},
		{ID: 8, Title: "The Bondage of the Will", Authors: []string{"Martin Luther"}, Formats: []string{"mobi"}},
	}
	for i := 0; i < 24; i++ {
		f.books = append(f.books, bfBook{ID: 20 + i, Title: "Filler " + strconv.Itoa(i), Authors: []string{"Nobody"}, Formats: []string{"epub"}})
	}
	g := newBFRig(t, f)
	g.on()

	// The list says plainly which book cannot be added, and offers the files BookFusion has.
	if _, err := g.add("", nil, 0); err != nil {
		t.Fatal(err)
	}
	rows := map[string]string{}
	for _, r := range g.dialogs[1].Fields[0].Rows {
		var opts []string
		for _, o := range r.Options {
			opts = append(opts, o.Label)
		}
		rows[r.Label] = strings.Join(opts, "/")
	}
	if rows["Romans by Paul"] != "Add the EPUB/Add the PDF" || rows["The Bondage of the Will by Martin Luther"] != "No EPUB or PDF, so it can’t be added" || len(rows) != 20 {
		t.Fatalf("%d rows: %v", len(rows), rows)
	}
	if g.bookCount() != 0 {
		t.Fatal("nothing was chosen, so nothing was added")
	}
	// A page of 20, and the next page on request.
	g.dialogs = nil
	if _, err := g.add("", nil, 1); err != nil {
		t.Fatal(err)
	}
	if n := len(g.dialogs[len(g.dialogs)-1].Fields[0].Rows); len(g.dialogs) < 3 || n != 6 {
		t.Fatalf("%d dialogs, %d rows on the second page", len(g.dialogs), n)
	}
	// A search narrows it.
	g.dialogs = nil
	if _, err := g.add("paul", nil, 0); err != nil || len(g.dialogs[1].Fields[0].Rows) != 1 {
		t.Fatalf("%v %+v", err, g.dialogs)
	}
	if notes, err := g.add("zzzz nothing", nil, 0); err != nil || !strings.Contains(joined(notes), "BookFusion has no books for that search.") {
		t.Fatalf("%v %v", notes, err)
	}

	// Choosing the EPUB downloads it from BookFusion and adds it the way any book is added, with BookFusion's details; it is linked.
	notes, err := g.add("", map[string]string{"Romans": "epub"}, 0)
	if err != nil || !strings.Contains(joined(notes), "1 book was added to Glossa") {
		t.Fatalf("%v %v", notes, err)
	}
	book := g.bookID("Romans")
	if g.bookCount() != 1 {
		t.Fatal(g.bookCount())
	}
	if l := g.link("book", book); l == nil || l.OutsideID != "7" {
		t.Fatalf("link %+v", l)
	}
	if entries, _ := filepath.Glob(filepath.Join(g.into, "*.epub")); len(entries) != 1 {
		t.Fatalf("the file is not in the library folder: %v", entries)
	}
	if f.count("POST /api/user/books/7/download") != 1 || f.count("GET /files/7.epub") != 1 {
		t.Fatalf("%v", f.requests())
	}
	// It is not offered again, and is not added twice.
	g.dialogs = nil
	if _, err := g.add("paul", map[string]string{"Romans": "epub"}, 0); err != nil {
		t.Fatal(err)
	}
	if got := g.dialogs[1].Fields[0].Rows[0].Options[0].Label; got != "Already in Glossa" || g.bookCount() != 1 {
		t.Fatalf("%q %d", got, g.bookCount())
	}
}

func TestBookFusionFilesComeOnlyFromTheHostThePluginDeclared(t *testing.T) {
	f := newFakeBF(t)
	f.books = []bfBook{{ID: 7, Title: "Romans", Authors: []string{"Paul"}, Formats: []string{"epub"}, Files: map[string][]byte{"epub": bfEPUB()}}}
	f.otherHost = "files.example.net"
	g := newBFRig(t, f)
	g.on()
	_, err := g.add("", map[string]string{"Romans": "epub"}, 0)
	if err == nil || !strings.Contains(err.Error(), "files.example.net, which this plugin hasn’t been allowed to use") || g.bookCount() != 0 || g.linkCount("book") != 0 {
		t.Fatalf("%v %d books", err, g.bookCount())
	}
	// The plugin declares one host, and no other permission can reach the network.
	var m Manifest
	raw, _ := fs.ReadFile(BuiltIn(), "bookfusion/plugin.json")
	_ = json.Unmarshal(raw, &m)
	var nets []string
	for _, p := range m.Permissions {
		if strings.HasPrefix(p, "net") {
			nets = append(nets, p)
		}
	}
	if len(nets) != 1 || nets[0] != "net:www.bookfusion.com" {
		t.Fatalf("%v", nets)
	}
}

func TestBookFusionMatchingNeverGuessesAndTheBookMustBePickedByThePerson(t *testing.T) {
	g, f, book := bfWorld(t)
	// Not linked, so nothing syncs: no request about highlights or position was made for it.
	out, err := g.sync(connect.SyncNow)
	if err != nil || !strings.Contains(out.Skipped, "No book in Glossa is linked to BookFusion yet") || f.count("POST /api/user/highlights/search") != 0 {
		t.Fatalf("%+v %v", out, err)
	}
	// The title is the search, and the first choice is "None of these"; choosing it links nothing.
	notes, err := g.find(book, "none")
	if err != nil || !strings.Contains(joined(notes), "Nothing was linked.") || g.linkCount("book") != 0 {
		t.Fatalf("%v %v", notes, err)
	}
	var search, pick DialogSpec
	for _, d := range g.dialogs {
		if d.Title == "Find this book in BookFusion" {
			search = d
		}
		if d.Title == "Which one is it?" {
			pick = d
		}
	}
	if search.Fields[0].Default != "Romans" || pick.Fields[0].Options[0].Label != "None of these" || pick.Fields[0].Default != "none" {
		t.Fatalf("%+v %+v", search, pick)
	}
	// Closing the dialog links nothing either.
	if _, err := g.call("menu", map[string]any{"id": "find", "where": "book", "itemId": book}, nil); err != nil || g.linkCount("book") != 0 {
		t.Fatal(err)
	}
	// Picking the match links it.
	if notes, err = g.find(book, "7"); err != nil || !strings.Contains(joined(notes), "This book is linked to BookFusion.") {
		t.Fatalf("%v %v", notes, err)
	}
	if l := g.link("book", book); l == nil || l.OutsideID != "7" {
		t.Fatalf("%+v", l)
	}
	// Linked: the same menu offers to stop, and stopping removes the links and nothing else.
	g.dialogs = nil
	if _, err := g.call("menu", map[string]any{"id": "find", "where": "book", "itemId": book}, func(DialogSpec) map[string]any { return map[string]any{"unlink": true} }); err != nil {
		t.Fatal(err)
	}
	if g.link("book", book) != nil || g.bookCount() != 1 {
		t.Fatal("unlinking removed more than the link")
	}
	// A BookFusion book that is linked to one Glossa book is not linked to a second.
	g.linked(book)
	other := g.libraryBook("Romans Two.epub", testEPUB("Romans Two", "Paul", "x"))
	if notes, err = g.call("menu", map[string]any{"id": "find", "where": "book", "itemId": other}, func(spec DialogSpec) map[string]any {
		return map[string]any{"query": "Romans", "match": "7"}
	}); err != nil || !strings.Contains(joined(notes), "already linked to another book") || g.link("book", other) != nil {
		t.Fatalf("%v %v", notes, err)
	}
	_ = f
}

// ---- highlights --------------------------------------------------------------------------------------------------------------

func TestBookFusionHighlightsComeInWithTheirPlaceInUTF16UnitsAndAreNotBroughtTwice(t *testing.T) {
	g, f, book := bfWorld(t)
	// Two highlights in BookFusion: one after an emoji and accents (its offsets only fit if UTF-16 units are counted), one with a note.
	a := f.highlight(7, bfHighlightOn("grace upon grace", 0, "#FF6699", "Luther's comfort"))
	b := f.highlight(7, bfHighlightOn("hearing", 1, "#33FF66", ""))
	g.linked(book)
	hs := g.highlights(book)
	if len(hs) != 2 {
		t.Fatalf("%+v", hs)
	}
	x, y := g.glossaHighlight(book, "grace upon grace"), g.glossaHighlight(book, "hearing")
	if x.Style != "pink" || x.Note != "Luther's comfort" || y.Style != "green" {
		t.Fatalf("%+v %+v", x, y)
	}
	// Placed where BookFusion said, in the same units: the chapter selector Glossa now writes says the same.
	for _, an := range g.export(book) {
		sel := selectorOf(an, "glossa:ChapterSelector")
		quote := selectorOf(an, "TextQuoteSelector")["exact"].(string)
		n := 0
		if quote == "hearing" {
			n = 1
		}
		start, end := bfSpan(quote, n)
		if int(sel["startOffset"].(float64)) != start || int(sel["endOffset"].(float64)) != end || int(sel["spine"].(float64)) != 0 {
			t.Errorf("%s: %v, want %d-%d", quote, sel, start, end)
		}
	}
	if l := g.link("highlight", book+"/"+strconv.Itoa(a)); l == nil || l.OutsideID != "7/"+strconv.Itoa(a) {
		t.Fatalf("%+v", l)
	}
	_ = b
	// Nothing was sent, and the next sync neither brings them again nor sends anything.
	if f.writes() != 0 {
		t.Fatal(f.requests())
	}
	out := g.mustSync()
	if out.UpdatedHere != 0 || out.UpdatedThere != 0 || len(g.highlights(book)) != 2 || f.writes() != 0 {
		t.Fatalf("%+v %v", out, f.requests())
	}
}

func TestBookFusionHighlightsPagedByTheHeadersAreAllRead(t *testing.T) {
	g, f, book := bfWorld(t)
	f.perPage = 1
	f.highlight(7, bfHighlightOn("alpha", 0, "#FFFF33", ""))
	f.highlight(7, bfHighlightOn("bravo", 0, "#FFFF33", ""))
	f.highlight(7, bfHighlightOn("charlie", 0, "#FFFF33", ""))
	g.linked(book)
	if len(g.highlights(book)) != 3 || f.count("POST /api/user/highlights/search") < 3 {
		t.Fatalf("%d highlights; %v", len(g.highlights(book)), f.requests())
	}
}

func TestBookFusionColoursAreMatchedToTheNearestOfSixByHueAndGlossasSixComeBackTheSame(t *testing.T) {
	g, f, book := bfWorld(t)
	want := map[string]string{
		"alpha": "#FFFF33", "bravo": "#FFA500", "charlie": "#FF0000", "delta": "#00A000", "echo": "#0000FF", "foxtrot": "#800080",
		"golf": "#CCCCCC", "hotel": "#000000", "india": "#1E90FF",
	}
	exp := map[string]string{"alpha": "yellow", "bravo": "orange", "charlie": "pink", "delta": "green", "echo": "blue", "foxtrot": "purple", "golf": "yellow", "hotel": "yellow", "india": "blue"}
	for word, hex := range want {
		f.highlight(7, bfHighlightOn(word, 0, hex, ""))
	}
	g.linked(book)
	got := g.styles(book)
	for word, colour := range exp {
		if got[word] != colour {
			t.Errorf("%s (%s) became %q, want %q", word, want[word], got[word], colour)
		}
	}
	// Glossa's own six go to BookFusion as one colour each, and come back as the same colour without being sent again.
	for _, tc := range []struct{ word, colour, hex string }{{"juliet", "orange", "#FF9933"}} {
		g.place(book, bfAnnotation("urn:test:"+tc.word, tc.word, 0, tc.colour, ""))
	}
	g.mustSync()
	var sent map[string]any
	for _, h := range f.all(7) {
		if h["quote_text"] == "juliet" {
			sent = h
		}
	}
	if sent == nil || sent["color"] != "#FF9933" {
		t.Fatalf("%v", sent)
	}
	before := f.writes()
	g.mustSync()
	if f.writes() != before {
		t.Fatalf("a colour that came back was sent again: %v", f.requests())
	}
	// Each of the six hexes Glossa sends maps back to its own colour.
	words := []string{"kilo", "lima", "mike", "november", "oscar", "papa"}
	for i, colour := range []string{"yellow", "orange", "green", "blue", "purple", "pink"} {
		f.highlight(7, bfHighlightOn(words[i], 0, hexFor[colour], ""))
	}
	g.mustSync()
	for i, colour := range []string{"yellow", "orange", "green", "blue", "purple", "pink"} {
		if got := g.styles(book)[words[i]]; got != colour {
			t.Errorf("%s came back as %s", hexFor[colour], got)
		}
	}
}

var hexFor = map[string]string{"yellow": "#FFFF33", "orange": "#FF9933", "green": "#33FF66", "blue": "#3399FF", "purple": "#9966FF", "pink": "#FF6699"}

func TestBookFusionHighlightsMadeInGlossaGoToBookFusionWithUTF16OffsetsAndContext(t *testing.T) {
	g, f, book := bfWorld(t)
	g.linked(book)
	g.place(book, bfAnnotation("urn:test:one", "hearing", 1, "blue", "my note"))
	out := g.mustSync()
	if out.UpdatedThere != 1 || f.count("POST /api/user/highlights") < 1 {
		t.Fatalf("%+v %v", out, f.requests())
	}
	sent := f.sent("POST /api/user/highlights")
	if len(sent) != 1 {
		t.Fatalf("%v", sent)
	}
	s := sent[0]
	start, end := bfSpan("hearing", 1)
	pre, post := bfAround("hearing", 1)
	if s["quote_text"] != "hearing" || int(s["start_offset"].(float64)) != start || int(s["end_offset"].(float64)) != end || s["chapter_index"].(float64) != 0 || s["note"] != "my note" || s["color"] != "#3399FF" || s["book_id"].(float64) != 7 {
		t.Fatalf("%v", s)
	}
	// Glossa writes about 32 characters of context; what it has is sent as it is, and the quote's own words are found in it.
	if got, _ := s["quote_prefix"].(string); got == "" || !strings.HasSuffix(got, pre[len(pre)-4:]) {
		t.Fatalf("prefix %q", s["quote_prefix"])
	}
	if got, _ := s["quote_suffix"].(string); got == "" || !strings.HasPrefix(got, post[:4]) {
		t.Fatalf("suffix %q", s["quote_suffix"])
	}
	// The highlight is linked, and is not sent again.
	if g.linkCount("highlight") != 1 {
		t.Fatal(g.linkCount("highlight"))
	}
	g.mustSync()
	if len(f.sent("POST /api/user/highlights")) != 1 {
		t.Fatal("sent again")
	}
}

func (g *bfRig) deletedAt(id string) any {
	g.t.Helper()
	var at any
	if err := g.env.Store.QueryRow(context.Background(), `SELECT deleted_at FROM highlights WHERE id = ?`, id).Scan(&at); err != nil {
		g.t.Fatal(err)
	}
	return at
}

func TestBookFusionChangesToANoteAndColourGoBothWaysAndAnUnchangedHighlightIsNotSentAgain(t *testing.T) {
	g, f, book := bfWorld(t)
	id := f.highlight(7, bfHighlightOn("grace upon grace", 0, "#FFFF33", "first"))
	g.linked(book)
	h := g.glossaHighlight(book, "grace upon grace")

	// Changed in BookFusion: the note and the colour come into Glossa.
	f.edit(7, id, map[string]any{"note": "from BookFusion", "color": "#FF6699", "updated_at": "2026-12-08T10:00:00Z"})
	out := g.mustSync()
	h = g.glossaHighlight(book, "grace upon grace")
	if out.UpdatedHere != 1 || h.Style != "pink" || h.Note != "from BookFusion" {
		t.Fatalf("%+v %+v", out, h)
	}
	if f.writes() != 0 {
		t.Fatalf("a change that came in was sent back: %v", f.requests())
	}

	// Changed in Glossa: the note and the colour go to BookFusion, and nothing else in the highlight is touched.
	g.run("highlight.set_note", map[string]any{"id": h.ID, "note": "from Glossa"}, nil)
	g.run("highlight.update", map[string]any{"id": h.ID, "style": "green"}, nil)
	out = g.mustSync()
	got := f.all(7)[0]
	if out.UpdatedThere != 1 || got["note"] != "from Glossa" || got["color"] != "#33FF66" || got["quote_text"] != "grace upon grace" {
		t.Fatalf("%+v %v", out, got)
	}
	patches := f.sent("PATCH /api/user/highlights/" + strconv.Itoa(id))
	if len(patches) != 1 || len(patches[0]) != 2 {
		t.Fatalf("%v", patches)
	}
	// Only the note when only the note changed.
	g.run("highlight.set_note", map[string]any{"id": h.ID, "note": "second thoughts"}, nil)
	g.mustSync()
	patches = f.sent("PATCH /api/user/highlights/" + strconv.Itoa(id))
	if len(patches) != 2 || len(patches[1]) != 1 || patches[1]["note"] != "second thoughts" {
		t.Fatalf("%v", patches)
	}
	// Then nothing at all.
	before := len(f.requests())
	if out = g.mustSync(); out.UpdatedHere+out.UpdatedThere != 0 || f.writes() != 2 {
		t.Fatalf("%+v %d writes (%d requests before)", out, f.writes(), before)
	}
}

func TestBookFusionDeletesGoToTheBinInGlossaAndAreDeletedInBookFusionButNeverOverAChange(t *testing.T) {
	g, f, book := bfWorld(t)
	one := f.highlight(7, bfHighlightOn("alpha", 0, "#FFFF33", ""))
	two := f.highlight(7, bfHighlightOn("bravo", 0, "#FFFF33", ""))
	three := f.highlight(7, bfHighlightOn("charlie", 0, "#FFFF33", ""))
	four := f.highlight(7, bfHighlightOn("delta", 0, "#FFFF33", ""))
	five := f.highlight(7, bfHighlightOn("echo", 0, "#FFFF33", ""))
	g.linked(book)
	if len(g.highlights(book)) != 5 {
		t.Fatalf("%+v", g.highlights(book))
	}
	alpha := g.glossaHighlight(book, "alpha")

	// Deleted in BookFusion: it goes to Glossa's bin (not erased), and its link goes.
	f.remove(7, one)
	out := g.mustSync()
	if out.UpdatedHere != 1 || len(g.highlights(book)) != 4 || g.deletedAt(alpha.ID) == nil || g.link("highlight", book+"/"+strconv.Itoa(one)) != nil {
		t.Fatalf("%+v %d %v", out, len(g.highlights(book)), g.deletedAt(alpha.ID))
	}
	if f.writes() != 0 {
		t.Fatalf("a delete that came in went back out: %v", f.requests())
	}

	// Deleted (binned) in Glossa: deleted in BookFusion.
	g.run("highlight.delete", map[string]any{"id": g.glossaHighlight(book, "bravo").ID}, nil)
	out = g.mustSync()
	if out.UpdatedThere != 1 || f.count("DELETE /api/user/highlights/"+strconv.Itoa(two)) != 1 || len(f.all(7)) != 3 {
		t.Fatalf("%+v %v", out, f.requests())
	}

	// Gone from both sides: not an error, and the link goes.
	f.remove(7, three)
	g.run("highlight.delete", map[string]any{"id": g.glossaHighlight(book, "charlie").ID}, nil)
	if _, err := g.sync(connect.SyncNow); err != nil || g.link("highlight", book+"/"+strconv.Itoa(three)) != nil {
		t.Fatal(err)
	}

	// Deleted in BookFusion but changed in Glossa since: it stays, and goes to BookFusion again.
	f.remove(7, four)
	g.run("highlight.set_note", map[string]any{"id": g.glossaHighlight(book, "delta").ID, "note": "I kept thinking about this"}, nil)
	out = g.mustSync()
	var again map[string]any
	for _, h := range f.all(7) {
		if h["quote_text"] == "delta" {
			again = h
		}
	}
	if again == nil || again["note"] != "I kept thinking about this" || len(g.highlights(book)) != 2 {
		t.Fatalf("%+v %v", out, again)
	}

	// Deleted in Glossa but changed in BookFusion since: BookFusion's stays, and Glossa's does not come back.
	g.run("highlight.delete", map[string]any{"id": g.glossaHighlight(book, "echo").ID}, nil)
	f.edit(7, five, map[string]any{"note": "changed over there"})
	before := f.count("DELETE ")
	g.mustSync()
	g.mustSync()
	if f.count("DELETE ") != before || len(g.highlights(book)) != 1 {
		t.Fatalf("%v; %d highlights", f.requests(), len(g.highlights(book)))
	}
	found := false
	for _, h := range f.all(7) {
		found = found || h["quote_text"] == "echo"
	}
	if !found {
		t.Fatal("BookFusion's changed highlight was deleted")
	}
}

func TestBookFusionIsNotBelievedWhenAllItsHighlightsVanishAtOnce(t *testing.T) {
	g, f, book := bfWorld(t)
	words := []string{"alpha", "bravo", "charlie", "delta", "echo", "foxtrot", "golf"}
	var ids []int
	for _, w := range words {
		ids = append(ids, f.highlight(7, bfHighlightOn(w, 0, "#FFFF33", "")))
	}
	g.linked(book)
	for _, id := range ids {
		f.remove(7, id)
	}
	g.mustSync()
	if len(g.highlights(book)) != 7 {
		t.Fatalf("%d highlights were binned at once", 7-len(g.highlights(book)))
	}
}

func TestBookFusionBothSidesChangingANoteTheNewerWinsAndTheOlderTextIsKept(t *testing.T) {
	g, f, book := bfWorld(t)
	one := f.highlight(7, bfHighlightOn("alpha", 0, "#FFFF33", "base one"))
	two := f.highlight(7, bfHighlightOn("bravo", 0, "#FFFF33", "base two"))
	g.linked(book)
	a, b := g.glossaHighlight(book, "alpha"), g.glossaHighlight(book, "bravo")

	// BookFusion's change is newer for the first: Glossa takes it, and its own text stays in the note's history.
	g.run("highlight.set_note", map[string]any{"id": a.ID, "note": "Glossa's older words"}, nil)
	f.edit(7, one, map[string]any{"note": "BookFusion's newer words", "updated_at": "2099-01-01T00:00:00Z"})
	// Glossa's change is newer for the second: BookFusion gets it, and its own text is kept on the link.
	g.run("highlight.set_note", map[string]any{"id": b.ID, "note": "Glossa's newer words"}, nil)
	f.edit(7, two, map[string]any{"note": "BookFusion's older words", "updated_at": "2000-01-01T00:00:00Z"})
	out := g.mustSync()
	if out.UpdatedHere != 1 || out.UpdatedThere != 1 {
		t.Fatalf("%+v", out)
	}
	if got := g.glossaHighlight(book, "alpha").Note; got != "BookFusion's newer words" {
		t.Fatalf("%q", got)
	}
	var before string
	if err := g.env.Store.QueryRow(context.Background(), `SELECT before_json FROM changes WHERE command = 'highlight.set_note' AND field = 'note_md' AND before_json LIKE ? ORDER BY rowid DESC LIMIT 1`, "%Glossa's older words%").Scan(&before); err != nil || !strings.Contains(before, "Glossa's older words") {
		t.Fatalf("history %q %v", before, err)
	}
	for _, h := range f.all(7) {
		if h["quote_text"] == "bravo" && h["note"] != "Glossa's newer words" {
			t.Fatalf("%v", h)
		}
	}
	l := g.link("highlight", book+"/"+strconv.Itoa(two))
	raw, _ := json.Marshal(l.Extra)
	if !strings.Contains(string(raw), "BookFusion's older words") {
		t.Fatalf("the older text is not kept: %s", raw)
	}
}

// ---- position, reading time, and when it syncs -------------------------------------------------------------------------------

func (g *bfRig) place1(book string) reader.Place {
	g.t.Helper()
	var p reader.Place
	g.run("book.place", map[string]any{"item_id": book}, &p)
	return p
}

func TestBookFusionTheNewerReadingPositionWinsAndNothingEchoes(t *testing.T) {
	g, f, book := bfWorld(t)
	g.linked(book)
	if f.count("GET /api/user/books/7/reading_position") != 1 || f.count("POST /api/user/books/7/reading_position") != 0 {
		t.Fatalf("a book with no position on either side: %v", f.requests())
	}

	// Glossa's position goes to BookFusion, with the chapter, the CFI and the time it was saved.
	g.run("book.set_position", map[string]any{"item_id": book, "section": 1, "para": 2}, nil)
	mine := g.place1(book)
	out := g.mustSync()
	pos := f.position(7)
	if out.UpdatedThere != 1 || pos == nil || pos["chapter_index"].(float64) != 0 || pos["cfi"] != mine.CFI || pos["cfi"] == "" {
		t.Fatalf("%+v %v (mine %+v)", out, pos, mine)
	}
	if want := time.UnixMilli(mine.UpdatedAt).UTC().Format("2006-01-02T15:04:05.000Z"); pos["updated_at"] != want {
		t.Fatalf("%v, want %s", pos["updated_at"], want)
	}
	posts := f.count("POST /api/user/books/7/reading_position")
	g.mustSync()
	if f.count("POST /api/user/books/7/reading_position") != posts {
		t.Fatal("the same position was sent again")
	}

	// BookFusion moved later: Glossa follows (through the reader's own move), and does not send it straight back.
	f.setPos(7, map[string]any{"chapter_index": 0, "cfi": "epubcfi(/6/2!/4/6/1:0)", "updated_at": time.Now().Add(time.Hour).UTC().Format(time.RFC3339)})
	out = g.mustSync()
	now := g.place1(book)
	if out.UpdatedHere != 1 || now.Para != 3 || !strings.Contains(now.CFI, "/4/6") {
		t.Fatalf("%+v %+v", out, now)
	}
	g.mustSync()
	if f.count("POST /api/user/books/7/reading_position") != posts {
		t.Fatal("a position that came in was sent back")
	}

	// An older position in BookFusion does not move Glossa, and Glossa's newer one replaces it.
	f.setPos(7, map[string]any{"chapter_index": 0, "cfi": "epubcfi(/6/2!/4/2/1:0)", "updated_at": "2020-01-01T00:00:00Z"})
	g.run("book.set_position", map[string]any{"item_id": book, "section": 1, "para": 4}, nil)
	g.mustSync()
	if got := g.place1(book); got.Para != 4 {
		t.Fatalf("an older position moved Glossa: %+v", got)
	}
	if f.position(7)["cfi"] != g.place1(book).CFI {
		t.Fatalf("%v", f.position(7))
	}
}

func TestBookFusionReadingTimeIsOffUntilTurnedOnAndThenCountsOnlyLinkedBooksAndWhatIsNew(t *testing.T) {
	g, f, book := bfWorld(t)
	other := g.libraryBook("Other.epub", testEPUB("Other", "Someone", "x"))
	g.linked(book)

	// Reading before the switch is on is never sent, and while it is off nothing is.
	g.readSession(book, "s-old", 300)
	g.mustSync()
	if len(f.tracked()) != 0 || f.count("POST /api/user/reading/track") != 0 {
		t.Fatalf("%v", f.requests())
	}
	if st := g.status(); !strings.Contains(st, "Your reading time is not sent to BookFusion.") {
		t.Fatal(st)
	}
	// The card says what is sent, and the switch is off by default.
	var field *CardField
	for i, fl := range g.card().Fields {
		if fl.ID == "readingTime" {
			field = &g.card().Fields[i]
		}
	}
	if field == nil || field.Type != "checkbox" || field.Value == true || !strings.Contains(field.Help, "Off until you turn it on") || !strings.Contains(field.Help, "start, end and seconds") {
		t.Fatalf("%+v", field)
	}

	time.Sleep(20 * time.Millisecond)
	g.setting("readingTime", true)
	g.readSession(book, "s-new", 120)
	g.readSession(other, "s-other", 60) // not linked to BookFusion
	g.mustSync()
	got := f.tracked()
	if len(got) != 1 || got[0]["book_id"].(float64) != 7 || got[0]["duration"].(float64) != 120 || got[0]["started_at"] == nil || got[0]["ended_at"] == nil {
		t.Fatalf("%v", got)
	}
	if st := g.status(); !strings.Contains(st, "Your reading time is sent to BookFusion for linked books.") {
		t.Fatal(st)
	}
	// The session grew: only the new part is sent. A second sync with nothing new sends nothing.
	g.readSession(book, "s-new", 200)
	g.mustSync()
	got = f.tracked()
	if len(got) != 2 || got[1]["duration"].(float64) != 80 {
		t.Fatalf("%v", got)
	}
	g.mustSync()
	if len(f.tracked()) != 2 {
		t.Fatalf("%v", f.tracked())
	}
	// Turned off again: nothing more goes, and what happens while it is off is never sent later.
	g.setting("readingTime", false)
	g.mustSync()
	g.readSession(book, "s-off", 90)
	g.mustSync()
	g.setting("readingTime", true)
	g.mustSync()
	if len(f.tracked()) != 2 {
		t.Fatalf("%v", f.tracked())
	}
}

func TestBookFusionReadingTimeNotTakenIsSentAgainNextTime(t *testing.T) {
	g, f, book := bfWorld(t)
	g.linked(book)
	g.mustSync()
	time.Sleep(20 * time.Millisecond)
	g.setting("readingTime", true)
	g.readSession(book, "s1", 100)
	f.trackStatus = 500
	if _, err := g.sync(connect.SyncNow); err != nil {
		t.Fatal(err)
	}
	if len(f.tracked()) != 0 {
		t.Fatal("recorded")
	}
	f.trackStatus = 0
	g.mustSync()
	if got := f.tracked(); len(got) != 1 || got[0]["duration"].(float64) != 100 {
		t.Fatalf("%v", got)
	}
}

func TestBookFusionWhenItCannotBeReachedItSaysSoQuietlyAndTriesAgainAtTheNextTrigger(t *testing.T) {
	g, f, book := bfWorld(t, "0")
	g.linked(book)
	f.setOffline(true)

	// Sync now says so in plain words; when Glossa opens it is skipped without a fuss.
	_, err := g.sync(connect.SyncNow)
	if err == nil || !strings.Contains(err.Error(), "Glossa couldn’t reach BookFusion") {
		t.Fatalf("%v", err)
	}
	out, err := g.sync(connect.SyncStart)
	if err != nil || !strings.Contains(out.Skipped, "couldn’t be reached") {
		t.Fatalf("%+v %v", out, err)
	}
	// A move in the reader says "position changed": the plugin tries, fails quietly, and nothing is lost.
	g.run("book.set_position", map[string]any{"item_id": book, "section": 1, "para": 3}, nil)
	if f.position(7) != nil {
		t.Fatal("sent while offline")
	}
	f.setOffline(false)
	g.run("book.set_position", map[string]any{"item_id": book, "section": 1, "para": 4}, nil)
	g.advance(2 * time.Minute)
	if p := f.position(7); p == nil || p["cfi"] != g.place1(book).CFI {
		t.Fatalf("not retried at the next trigger: %v", p)
	}
	if !strings.Contains(g.status(), "Signed in") {
		t.Fatal(g.status())
	}
}

func TestBookFusionSyncsWhenABookIsReadAndNeverMoreThanOnceAMinutePerBook(t *testing.T) {
	g, f, book := bfWorld(t) // the plugin's own once-a-minute rule is on
	g.linked(book)
	searches := f.count("POST /api/user/highlights/search")

	// A change of position: Glossa tells the plugin, and the plugin looked at this book a moment ago (when it was linked): not again.
	g.run("book.set_position", map[string]any{"item_id": book, "section": 1, "para": 2}, nil)
	g.advance(0)
	if f.count("POST /api/user/highlights/search") != searches {
		t.Fatal("looked at the book twice within a minute")
	}
	// Sync now is the person asking, so it looks, and the start-up sync keeps to the rule.
	g.mustSync()
	if f.count("POST /api/user/highlights/search") != searches+1 {
		t.Fatalf("%v", f.requests())
	}
	if out, err := g.sync(connect.SyncStart); err != nil || out.Checked != 0 || f.count("POST /api/user/highlights/search") != searches+1 {
		t.Fatalf("%+v %v", out, err)
	}

	// With the rule at nothing, closing the book (a position change) syncs at once and the position goes to BookFusion.
	g2, f2, book2 := bfWorld(t, "0")
	g2.linked(book2)
	g2.run("book.set_position", map[string]any{"item_id": book2, "section": 1, "para": 3}, nil)
	if p := f2.position(7); p == nil || p["cfi"] != g2.place1(book2).CFI {
		t.Fatalf("the change was not synced: %v", f2.position(7))
	}
	// A book that is not linked is never looked at.
	stray := g2.libraryBook("Stray.epub", testEPUB("Stray", "Nobody", "x"))
	n := len(f2.requests())
	g2.run("book.set_position", map[string]any{"item_id": stray, "section": 1, "para": 2}, nil)
	if len(f2.requests()) != n {
		t.Fatalf("%v", f2.requests()[n:])
	}
}

func TestBookFusionDoesNothingUntilSignedIn(t *testing.T) {
	f := newFakeBF(t)
	g := newBFRig(t, f)
	out, err := g.sync(connect.SyncNow)
	if err != nil || !strings.Contains(out.Skipped, "Sign in to BookFusion") || len(f.requests()) != 0 {
		t.Fatalf("%+v %v %v", out, err, f.requests())
	}
	// The menu entries wait for a sign-in too.
	rt, _ := g.m.runtime(g.env, "bookfusion")
	if raw, err := rt.Call(context.Background(), "ready", nil); err != nil || string(raw) != "false" {
		t.Fatalf("%s %v", raw, err)
	}
}

func TestBookFusionPDFHighlightsKeepTheirPageAndCorners(t *testing.T) {
	f := newFakeBF(t)
	f.books = []bfBook{{ID: 9, Title: "Commentary", Authors: []string{"Calvin"}, Formats: []string{"pdf"}}}
	g := newBFRig(t, f, "6e4")
	g.on()
	book := g.libraryBook("Commentary.pdf", bfPDF("Justification by faith alone.", "Page two speaks of propitiation and love."))
	if _, err := g.find(book, "9"); err != nil {
		t.Fatal(err)
	}
	if l := g.link("book", book); l == nil || !strings.Contains(string(l.Extra), `"fmt":"pdf"`) {
		t.Fatalf("%+v", l)
	}
	// From BookFusion: page 1 (the second page, counted from 0) and two corners.
	f.highlight(9, map[string]any{"quote_text": "propitiation", "chapter_index": 1, "start_x": 0.125, "start_y": 0.25, "end_x": 0.375, "end_y": 0.27, "color": "#FF6699"})
	g.mustSync()
	var out struct{ Data string }
	g.run("highlight.export", map[string]any{"item_id": book}, &out)
	var set struct{ Items []map[string]any }
	_ = json.Unmarshal([]byte(out.Data), &set)
	if len(set.Items) != 1 {
		t.Fatalf("%s", out.Data)
	}
	sel := selectorOf(set.Items[0], "glossa:PageSelector")
	box := sel["boxes"].([]any)[0].([]any)
	if sel["page"].(float64) != 1 || box[0].(float64) != 0.125 || box[3].(float64) != 0.27 {
		t.Fatalf("%v", sel)
	}
	// And one made in Glossa goes with its page and corners.
	g.run("highlight.create", map[string]any{"item_id": book, "style": "blue", "locator": map[string]any{"section": 1, "page": 1, "text": "Justification", "rects": [][4]float64{{0.1, 0.2, 0.3, 0.02}}}}, nil)
	g.mustSync()
	var made map[string]any
	for _, h := range f.all(9) {
		if h["quote_text"] == "Justification" {
			made = h
		}
	}
	if made == nil || made["chapter_index"].(float64) != 0 || made["start_x"].(float64) != 0.1 || made["end_x"].(float64) != 0.4 {
		t.Fatalf("%v", made)
	}
}

func bfPDF(pages ...string) []byte {
	var b bytes.Buffer
	offsets := []int{}
	obj := func(body string) {
		offsets = append(offsets, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", len(offsets), body)
	}
	b.WriteString("%PDF-1.4\n")
	kids := ""
	for i := range pages {
		kids += fmt.Sprintf("%d 0 R ", 4+2*i)
	}
	obj("<< /Type /Catalog /Pages 2 0 R >>")
	obj(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d /MediaBox [0 0 612 792] >>", kids, len(pages)))
	obj("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	for i, text := range pages {
		content := "BT /F1 12 Tf 72 720 Td (" + text + ") Tj ET"
		obj(fmt.Sprintf("<< /Type /Page /Parent 2 0 R /Resources << /Font << /F1 3 0 R >> >> /Contents %d 0 R >>", 5+2*i))
		obj(fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content))
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(offsets)+1)
	for _, o := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", o)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xref)
	return b.Bytes()
}

// The client id is in one place, and the plugin is not another app: no source line names KOReader's id, and nothing but the one constant says "glossa".
func TestBookFusionTheClientIdIsOneConstantAndNeverKoreaders(t *testing.T) {
	dir := filepath.Join("..", "..", "plugins", "bookfusion", "src")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	constants := 0
	for _, e := range entries {
		raw, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		for _, line := range strings.Split(string(raw), "\n") {
			code, _, _ := strings.Cut(line, "//")
			if strings.Contains(strings.ToLower(code), "koreader") {
				t.Errorf("%s names koreader in code: %s", e.Name(), line)
			}
			if strings.Contains(code, `"glossa"`) {
				constants++
				if !strings.Contains(code, `CLIENT_ID = "glossa"`) {
					t.Errorf("%s: the client id written out in more than one place: %s", e.Name(), line)
				}
			}
		}
	}
	if constants != 1 {
		t.Fatalf("%d places write the client id", constants)
	}
}
