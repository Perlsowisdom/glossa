package plugin

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/connect"
)

// The Calibre plugin against a fake content server (T56a): books, highlights both ways, and the plain sentences for what can go wrong.

const (
	romans1 = "All things work together for good."
	romans2 = "Who shall separate us from the love of Christ?"
	romans3 = "For I am persuaded that neither death nor life."
)

// calibreHighlight is a highlight the content server's viewer keeps for the Romans EPUB: the words, and the place as two paths inside
// the chapter (paragraph n of the chapter is the element /4/(2n+2); the heading before them is /4/2).
func calibreHighlight(uuid string, para int, words, note, colour string) map[string]any {
	path := fmt.Sprintf("/4/%d/1", 2*para+2)
	return map[string]any{
		"type": "highlight", "uuid": uuid, "timestamp": "2026-01-02T03:04:05.000Z", "highlighted_text": words, "notes": note,
		"start_cfi": path + ":0", "end_cfi": fmt.Sprintf("%s:%d", path, len([]rune(words))), "spine_name": "text/ch1.xhtml", "spine_index": 0,
		"style": map[string]any{"type": "builtin", "kind": "color", "which": colour}, "toc_family_titles": []string{"Chapter One"},
	}
}

func romansBook() calBook {
	return calBook{ID: 1, Title: "Lectures on Romans", Author: "Martin Luther", Files: map[string][]byte{"EPUB": testEPUB("Lectures on Romans", "Martin Luther", romans1, romans2, romans3)}}
}

func mobiOnly() calBook {
	return calBook{ID: 2, Title: "The Bondage of the Will", Author: "Martin Luther", Files: map[string][]byte{"MOBI": []byte("BOOKMOBI")}}
}

// calibreWithRomans is a server with the Romans EPUB, a book with no EPUB or PDF, and two highlights on the EPUB, and a rig with the
// Romans book already added from it.
func calibreWithRomans(t *testing.T) (*calRig, string) {
	t.Helper()
	f := newFakeCalibre(t, romansBook(), mobiOnly())
	f.setAnnotations(1, "EPUB", calibreHighlight("aaaa-1", 1, romans1, "Luther's comfort", "yellow"), calibreHighlight("bbbb-2", 2, romans2, "", "green"))
	g := newCalRig(t, f)
	if _, err := g.add("", map[string]string{"Lectures": "EPUB"}); err != nil {
		t.Fatal(err)
	}
	return g, g.bookID("Lectures on Romans")
}

func TestABookIsListedSearchedAndAddedAndItsCalibreHighlightsComeWithIt(t *testing.T) {
	f := newFakeCalibre(t, romansBook(), mobiOnly())
	f.setAnnotations(1, "EPUB", calibreHighlight("aaaa-1", 1, romans1, "Luther's comfort", "yellow"), calibreHighlight("bbbb-2", 2, romans2, "", "green"))
	g := newCalRig(t, f)

	// The list says plainly which book cannot be added.
	if _, err := g.add("", nil); err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, f := range g.dialogs[1].Fields {
		for _, r := range f.Rows {
			rows = append(rows, r.Label+" = "+r.Options[len(r.Options)-1].Label)
		}
	}
	got := strings.Join(rows, " | ")
	if !strings.Contains(got, "Lectures on Romans by Martin Luther = Add the EPUB") || !strings.Contains(got, "The Bondage of the Will by Martin Luther = No EPUB or PDF, so it can’t be added") {
		t.Fatal(got)
	}
	if g.bookCount() != 0 {
		t.Fatal("nothing was chosen, so nothing was added")
	}

	// A search narrows the list through the catalogue's own search link.
	g.dialogs = nil
	if _, err := g.add("romans", nil); err != nil {
		t.Fatal(err)
	}
	if n := len(g.dialogs[1].Fields[0].Rows); n != 1 || f.count("GET /opds/search?query=romans") != 1 {
		t.Fatalf("%d rows; requests %v", n, f.requests())
	}
	notes, err := g.add("zzzz nothing", nil)
	if err != nil || !strings.Contains(strings.Join(notes, " "), "Calibre has no books for that search.") {
		t.Fatalf("%v %v", notes, err)
	}

	// Choosing the EPUB adds it the way any book is added, with Calibre's details, and the book is remembered as Calibre's.
	notes, err = g.add("", map[string]string{"Lectures": "EPUB"})
	if err != nil || !strings.Contains(strings.Join(notes, " "), "1 book was added to Glossa") {
		t.Fatalf("%v %v", notes, err)
	}
	book := g.bookID("Lectures on Romans")
	if g.bookCount() != 1 {
		t.Fatalf("%d books", g.bookCount())
	}
	if l := g.link("book", book); l == nil || l.OutsideID != "Library/1" {
		t.Fatalf("link %+v", l)
	}
	if entries, _ := filepath.Glob(filepath.Join(g.into, "*.epub")); len(entries) != 1 {
		t.Fatalf("the file is not in the library folder: %v", entries)
	}
	// Calibre's highlights are on the book already, with their notes and colours.
	hs := g.highlights(book)
	if len(hs) != 2 {
		t.Fatalf("%+v", hs)
	}
	a, b := g.glossaHighlight(book, "work together"), g.glossaHighlight(book, "separate us")
	if a.Style != "yellow" || a.Note != "Luther's comfort" || b.Style != "green" {
		t.Fatalf("%+v %+v", a, b)
	}
	// Nothing was written to Calibre, and the plugin only ever read the books list and downloaded a file.
	if f.posts != 0 || f.count("POST") != 0 {
		t.Fatalf("requests %v", f.requests())
	}
	// Adding the same book again links it and adds nothing.
	if notes, err = g.add("", map[string]string{"Lectures": "EPUB"}); err != nil || !strings.Contains(strings.Join(notes, " "), "already there") || g.bookCount() != 1 {
		t.Fatalf("%v %v %d", notes, err, g.bookCount())
	}
}

func TestASecondSyncAddsNothingAndSendsNothing(t *testing.T) {
	g, book := calibreWithRomans(t)
	before := len(g.highlights(book))
	for i := 0; i < 2; i++ {
		out, err := g.sync(connect.SyncNow)
		if err != nil {
			t.Fatal(err)
		}
		if out.UpdatedHere != 0 || out.UpdatedThere != 0 || len(out.Conflicts) != 0 || out.Checked != 1 {
			t.Fatalf("sync %d: %+v", i, out)
		}
	}
	if len(g.highlights(book)) != before || g.fake.posts != 0 {
		t.Fatal("a sync with nothing new changed something")
	}
	// A highlight made in Calibre since comes in, once.
	g.fake.setAnnotations(1, "EPUB", append(g.fake.annotations(1, "EPUB"), calibreHighlight("cccc-3", 3, romans3, "", "purple"))...)
	out, err := g.sync(connect.SyncNow)
	if err != nil || out.UpdatedHere != 1 || len(g.highlights(book)) != before+1 {
		t.Fatalf("%+v %v", out, err)
	}
	if out, err = g.sync(connect.SyncNow); err != nil || out.UpdatedHere != 0 || len(g.highlights(book)) != before+1 {
		t.Fatalf("%+v %v", out, err)
	}
	// A highlight the person removed in Glossa is not brought back, and one removed in Calibre is not removed in Glossa.
	g.run("highlight.delete", map[string]any{"id": g.glossaHighlight(book, "work together").ID}, nil)
	g.fake.setAnnotations(1, "EPUB", calibreHighlight("aaaa-1", 1, romans1, "Luther's comfort", "yellow"))
	if out, err = g.sync(connect.SyncNow); err != nil || out.UpdatedHere != 0 || out.UpdatedThere != 0 || len(g.highlights(book)) != before {
		t.Fatalf("%+v %v %d", out, err, len(g.highlights(book)))
	}
}

func TestGlossaHighlightsGoToCalibreOnlyWhenTheyAreTurnedOn(t *testing.T) {
	g, book := calibreWithRomans(t)
	// A highlight made in Glossa, on the first words of the third paragraph.
	g.run("highlight.create", map[string]any{"item_id": book, "style": "blue", "locator": map[string]any{
		"section": 1, "para": 4, "offset": 0, "end_para": 4, "end_offset": 3, "text": "For"}}, nil)
	if out, err := g.sync(connect.SyncNow); err != nil || out.UpdatedThere != 0 || g.fake.posts != 0 {
		t.Fatalf("sent with highlights set to come in only: %+v %v", out, err)
	}
	g.setting("highlights", "both")
	out, err := g.sync(connect.SyncNow)
	if err != nil || out.UpdatedThere != 1 || g.fake.posts != 1 {
		t.Fatalf("%+v %v", out, err)
	}
	sent := g.fake.annotations(1, "EPUB")
	var mine map[string]any
	for _, h := range sent {
		if h["highlighted_text"] == "For" {
			mine = h
		}
	}
	if len(sent) != 3 || mine == nil {
		t.Fatalf("%v", sent)
	}
	style, _ := mine["style"].(map[string]any)
	if style["which"] != "blue" || mine["start_cfi"] != "/4/8/1:0" || mine["end_cfi"] != "/4/8/1:3" || mine["spine_name"] != "text/ch1.xhtml" {
		t.Fatalf("%v", mine)
	}
	// The first two (Calibre's own) were not sent back, and a second sync sends nothing and adds nothing.
	if out, err = g.sync(connect.SyncNow); err != nil || out.UpdatedThere != 0 || out.UpdatedHere != 0 || g.fake.posts != 1 || len(g.fake.annotations(1, "EPUB")) != 3 {
		t.Fatalf("%+v %v posts %d", out, err, g.fake.posts)
	}
	// Turning it all off syncs nothing and says so.
	g.setting("highlights", "off")
	if out, err = g.sync(connect.SyncNow); err != nil || !strings.Contains(out.Skipped, "turned off") {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestAChangeOnBothSidesGoesToTheConflictListAndTheChoiceSettlesIt(t *testing.T) {
	g, book := calibreWithRomans(t)
	g.setting("highlights", "both")
	a := g.glossaHighlight(book, "work together")
	// Glossa makes it blue; Calibre changes its note.
	g.run("highlight.update", map[string]any{"id": a.ID, "style": "blue"}, nil)
	g.fake.setAnnotations(1, "EPUB", calibreHighlight("aaaa-1", 1, romans1, "A new note", "yellow"), calibreHighlight("bbbb-2", 2, romans2, "", "green"))
	out, err := g.sync(connect.SyncNow)
	if err != nil || len(out.Conflicts) != 1 || out.UpdatedHere != 0 || out.UpdatedThere != 0 {
		t.Fatalf("%+v %v", out, err)
	}
	c := out.Conflicts[0]
	if c.Kind != "highlight" || c.ItemID != book+"/aaaa-1" || !strings.Contains(c.GlossaExcerpt, "blue") || !strings.Contains(c.TheirsExcerpt, "A new note") {
		t.Fatalf("%+v", c)
	}
	if c.Choices["glossa"].Label != "Keep Glossa’s" || c.Choices["theirs"].Label != "Keep Calibre’s" || c.Choices["both"].Label != "Keep both" {
		t.Fatalf("%+v", c.Choices)
	}
	// Until it is settled, nothing was changed on either side.
	if g.fake.posts != 0 || g.glossaHighlight(book, "work together").Style != "blue" {
		t.Fatal("a conflict changed something")
	}
	// Keep Glossa's: Calibre now has the blue highlight, and the next sync is quiet.
	if err := g.resolve(c.ItemID, "glossa"); err != nil {
		t.Fatal(err)
	}
	var now map[string]any
	for _, h := range g.fake.annotations(1, "EPUB") {
		if h["uuid"] == "aaaa-1" {
			now = h
		}
	}
	if st, _ := now["style"].(map[string]any); st["which"] != "blue" {
		t.Fatalf("%v", now)
	}
	if out, err = g.sync(connect.SyncNow); err != nil || len(out.Conflicts) != 0 || out.UpdatedThere != 0 {
		t.Fatalf("%+v %v", out, err)
	}
	// A change only Calibre made cannot be copied into a highlight Glossa has, so it is offered too; "Keep both" saves Calibre's note.
	list := g.fake.annotations(1, "EPUB")
	for _, h := range list {
		if h["uuid"] == "bbbb-2" {
			h["notes"] = "Second thoughts"
		}
	}
	g.fake.setAnnotations(1, "EPUB", list...)
	if out, err = g.sync(connect.SyncNow); err != nil || len(out.Conflicts) != 1 || out.Conflicts[0].ItemID != book+"/bbbb-2" {
		t.Fatalf("%+v %v", out, err)
	}
	if err := g.resolve(out.Conflicts[0].ItemID, "both"); err != nil {
		t.Fatal(err)
	}
	var notes []struct{ Title, Body string }
	g.run("note.list", map[string]any{"limit": 20}, &notes)
	if len(notes) != 1 || !strings.Contains(notes[0].Body, "Second thoughts") {
		t.Fatalf("%+v", notes)
	}
	if out, err = g.sync(connect.SyncNow); err != nil || len(out.Conflicts) != 0 {
		t.Fatalf("%+v %v", out, err)
	}
}

func TestPlainSentencesForCalibreNotRunningAServerThatAsksForAPasswordAndOneThatShowsNoHighlights(t *testing.T) {
	// Calibre is not running: nothing listens at the address.
	g := newCalRig(t, nil)
	g.setting("address", fmt.Sprintf("127.0.0.1:%d", g.dead))
	want := "Glossa couldn’t reach Calibre’s content server. Open Calibre, choose Connect/share, then Start the content server."
	if st := g.status(); !strings.Contains(st, want) {
		t.Fatal(st)
	}
	if _, err := g.add("", nil); err == nil || !strings.Contains(msgOf(err), want) {
		t.Fatalf("%v", err)
	}

	// The server asks for a user name and password.
	f := newFakeCalibre(t, romansBook())
	f.user, f.pass = "reader", "s3cret"
	g = newCalRig(t, f)
	if st := g.status(); !strings.Contains(st, "asks for a user name and password. Add them in this plugin’s settings.") {
		t.Fatal(st)
	}
	// A wrong password gets its own sentence; the right one (answered with the Digest sign-in the manual describes) opens the catalogue.
	g.keys.Set(SecretName("calibre"), "reader:wrong")
	if st := g.status(); !strings.Contains(st, "Calibre didn’t accept the user name and password.") {
		t.Fatal(st)
	}
	g.keys.Set(SecretName("calibre"), "reader:s3cret")
	if st := g.status(); !strings.Contains(st, "Connected to Calibre’s content server.") {
		t.Fatal(st)
	}
	if _, err := g.add("", map[string]string{"Lectures": "EPUB"}); err != nil || g.bookCount() != 1 {
		t.Fatalf("%v %d", err, g.bookCount())
	}
	// The same with Basic.
	f.basic = true
	g.keys.Set(SecretName("calibre"), "reader:wrong")
	if st := g.status(); !strings.Contains(st, "didn’t accept") {
		t.Fatal(st)
	}
	g.keys.Set(SecretName("calibre"), "reader:s3cret")
	if st := g.status(); !strings.Contains(st, "Connected") {
		t.Fatal(st)
	}

	// A server that does not share highlights: only books come across, and the sync says so.
	f2 := newFakeCalibre(t, romansBook())
	f2.noHighlight = true
	g = newCalRig(t, f2)
	if _, err := g.add("", map[string]string{"Lectures": "EPUB"}); err != nil {
		t.Fatal(err)
	}
	out, err := g.sync(connect.SyncNow)
	if err != nil || out.Skipped != "This Calibre content server doesn’t share highlights, so only books come across." {
		t.Fatalf("%+v %v", out, err)
	}
	if len(g.highlights(g.bookID("Lectures on Romans"))) != 0 {
		t.Fatal("highlights from nowhere")
	}
}

// fixtureLibrary is a Calibre library folder as Calibre lays it out: a folder for each author, a folder for each book named with its number,
// holding the book's files and a metadata.opf file.
func fixtureLibrary(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	put := func(rel string, data []byte) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	opf := func(title, author string) []byte {
		return []byte(`<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="2.0"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/" xmlns:opf="http://www.idpf.org/2007/opf"><dc:title>` + title + `</dc:title><dc:creator opf:role="aut">` + author + `</dc:creator><dc:publisher>Weimar</dc:publisher><dc:date>1515-01-01T00:00:00+00:00</dc:date><dc:identifier opf:scheme="ISBN">9780000000001</dc:identifier><dc:language>eng</dc:language><meta name="calibre:series" content="Lectures"/><meta name="calibre:series_index" content="2.0"/></metadata></package>`)
	}
	put("Martin Luther/Lectures on Romans (1)/Lectures on Romans - Martin Luther.epub", testEPUB("Lectures on Romans", "Martin Luther", romans1, romans2))
	put("Martin Luther/Lectures on Romans (1)/metadata.opf", opf("Lectures on Romans", "Martin Luther"))
	put("Martin Luther/The Bondage of the Will (2)/The Bondage of the Will - Martin Luther.mobi", []byte("BOOKMOBI"))
	put("Martin Luther/The Bondage of the Will (2)/metadata.opf", opf("The Bondage of the Will", "Martin Luther"))
	put("John Calvin/Institutes (3)/Institutes - John Calvin.pdf", []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF"))
	put("John Calvin/Institutes (3)/metadata.opf", opf("Institutes", "John Calvin"))
	put("metadata.db", []byte("not a real database"))
	return root
}

// snapshot is every file under a folder with its size and time, to prove nothing was written there.
func snapshot(t *testing.T, root string) string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() { // a folder's own time is updated lazily on some systems, so only its name counts
			out = append(out, p+" (folder)")
			return nil
		}
		out = append(out, fmt.Sprintf("%s %d %d", p, fi.Size(), fi.ModTime().UnixNano()))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}

func TestTheFolderWayListsAndAddsBooksAndWritesNothing(t *testing.T) {
	lib := fixtureLibrary(t)
	before := snapshot(t, lib)
	g := newCalRig(t, nil)
	g.setting("way", "folder")
	g.setting("folder", lib)

	if st := g.status(); !strings.Contains(st, "Highlights need Calibre’s content server, so only books come across this way.") {
		t.Fatal(st)
	}
	if _, err := g.add("luther", map[string]string{"Lectures": "EPUB"}); err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, r := range g.dialogs[1].Fields[0].Rows {
		rows = append(rows, r.Label+" = "+r.Options[len(r.Options)-1].Label)
	}
	if got := strings.Join(rows, " | "); !strings.Contains(got, "Lectures on Romans by Martin Luther = Add the EPUB") || !strings.Contains(got, "The Bondage of the Will by Martin Luther = No EPUB or PDF, so it can’t be added") || strings.Contains(got, "Institutes") {
		t.Fatal(got)
	}
	// The book was added with the details from Calibre's metadata.opf, and nothing in Calibre's folder changed.
	book := g.bookID("Lectures on Romans")
	var item struct {
		People    []struct{ Name string }
		Publisher string
		Series    string
		SeriesNo  string `json:"series_no"`
		Year      int
		ISBN      string
	}
	g.run("library.item", map[string]any{"id": book}, &item)
	if len(item.People) != 1 || item.People[0].Name != "Martin Luther" || item.Publisher != "Weimar" || item.Series != "Lectures" || item.SeriesNo != "2" || item.Year != 1515 || item.ISBN != "9780000000001" {
		t.Fatalf("%+v", item)
	}
	if after := snapshot(t, lib); after != before {
		t.Fatalf("the Calibre folder changed:\n%s\n---\n%s", before, after)
	}
	// The PDF of another author can be added too, and a sync says what this way cannot do.
	if _, err := g.add("calvin", map[string]string{"Institutes": "PDF"}); err != nil || g.bookCount() != 2 {
		t.Fatalf("%v %d", err, g.bookCount())
	}
	out, err := g.sync(connect.SyncNow)
	if err != nil || !strings.Contains(out.Skipped, "Highlights need Calibre’s content server") {
		t.Fatalf("%+v %v", out, err)
	}
	if after := snapshot(t, lib); after != before {
		t.Fatal("the Calibre folder changed")
	}
}

func TestTheCalibrePluginAsksForWhatItNeedsAndNoMore(t *testing.T) {
	raw, err := fs.ReadFile(BuiltIn(), "calibre/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	m, err := ParseManifest(raw)
	if err != nil {
		t.Fatal(err)
	}
	want := "books.add folder:read items.read items.write links net:loopback:8080 net:loopback:ask secret settings sync"
	got := append([]string(nil), m.Permissions...)
	sort.Strings(got)
	if strings.Join(got, " ") != want {
		t.Fatalf("permissions %v", got)
	}
	// It can reach this computer only: no named host, no way to write in a folder, and nothing that changes a book.
	for _, p := range got {
		if strings.HasPrefix(p, "net:") && !strings.HasPrefix(p, "net:loopback:") || p == "folder" {
			t.Fatalf("too much: %s", p)
		}
	}
}
