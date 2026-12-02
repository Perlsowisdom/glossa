package plugin

import (
	"context"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Perlsowisdom/glossa/internal/connect"
)

// The behaviour of the Go connection to Readwise, run against the Readwise plugin (T50a): the same cases, kept where they test
// behaviour and merged where they repeated one another.

func contains2(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func TestReadwiseTokenCheckSaysWhatToDoAndNeverRepeatsTheToken(t *testing.T) {
	g := newRWRig(t)
	g.on()
	n, err := g.button("test")
	if err != nil || len(n) != 1 || n[0] != "Connected to Readwise." {
		t.Fatalf("%v %v", n, err)
	}
	if got := g.fake.auth[0]; got != "Token "+rwToken {
		t.Fatalf("the token travels in the Authorization header, got %q", got)
	}
	g.token("wrong-token-123")
	_, err = g.button("test")
	if err == nil || !strings.Contains(err.Error(), "readwise.io/access_token") || strings.Contains(err.Error(), "wrong-token") {
		t.Fatalf("a bad token: %v", err)
	}
	// With no token, nothing is asked and the person is told where to paste it.
	g.keys.Delete(SecretName("readwise"))
	g.fake.reqs = nil
	if _, err := g.button("test"); err == nil || !strings.Contains(err.Error(), "Paste your Readwise token") || len(g.fake.seen()) != 0 {
		t.Fatalf("no token: %v, %v", err, g.fake.seen())
	}
	if _, err := g.sync(connect.SyncNow); err == nil || len(g.fake.seen()) != 0 {
		t.Fatalf("an import with no token reached out: %v", err)
	}
}

func TestReadwiseImportMakesNotesOnTheMatchedBook(t *testing.T) {
	g := newRWRig(t)
	g.seed()
	g.on()
	o := g.mustSync(connect.SyncNow)
	// 4 sources have live highlights (the fifth was only discarded); paging with cursors gave all of them.
	if o.Checked != 5 || o.UpdatedHere != 4 || o.UpdatedThere != 0 || len(o.Conflicts) != 0 || len(o.Changed) != 4 {
		t.Fatalf("outcome = %+v", o)
	}
	reqs := g.fake.seen()
	if len(reqs) < 3 || !strings.Contains(reqs[0], "includeDeleted=true") || strings.Contains(reqs[0], "updatedAfter") || !strings.Contains(reqs[1], "pageCursor=") {
		t.Fatalf("the first import asks for everything, a page at a time: %v", reqs)
	}
	// The matched book's highlights are one note attached to the library book, as a whole.
	mc := g.note(g.noteOf("1"))
	if mc.ItemID != "lib-mc" || mc.ItemTitle != "Mere Christianity" || mc.Locator["section"] != float64(1) {
		t.Fatalf("matched note = %+v", mc)
	}
	if mc.Title != "Mere Christianity — Lewis, C.S." {
		t.Fatalf("title = %q", mc.Title)
	}
	for _, want := range []string{
		"> Pride is the complete anti-god state of mind.",
		"> Humility is not thinking less of yourself.\n> It is thinking of yourself less.",
		"Note: so good",
		"Location 120 · [Open in Readwise](https://readwise.io/open/12)",
		"[From Readwise](https://readwise.io/bookreview/1)",
	} {
		if !strings.Contains(mc.Body, want) {
			t.Fatalf("body lacks %q:\n%s", want, mc.Body)
		}
	}
	if !reflect.DeepEqual(mc.Tags, []string{"apologetics", "favourite", "readwise"}) {
		t.Fatalf("tags = %v", mc.Tags)
	}
	for sid, title := range map[string]string{"2": "The Pilgrim's Progress — John Bunyan", "3": "Knowing God — J. I. Packer", "4": "On the sufficiency of Scripture — Some Blogger"} {
		n := g.note(g.noteOf(sid))
		if n.ItemID != "" || n.Title != title || !contains2(n.Tags, "readwise") {
			t.Fatalf("note for %s = %+v", sid, n)
		}
	}
	if kg := g.note(g.noteOf("3")).Body; strings.Index(kg, "To know God") > strings.Index(kg, "Second.") {
		t.Fatalf("highlights are in the order of the source: %s", kg)
	}
	// What is kept: a link for each source and for each highlight, with the library (so a second device finds the same notes).
	if g.countNotes() != 4 || len(g.links("note")) != 4 || len(g.links("highlight")) != 6 {
		t.Fatalf("notes %d, sources %d, highlights %d", g.countNotes(), len(g.links("note")), len(g.links("highlight")))
	}
	if l, _ := (StoreLinks{Store: g.env.Store}).List(context.Background(), "device", "readwise", ""); len(l) != 0 {
		t.Fatal("the links stayed on this device")
	}
	if s := g.statusText(); !strings.Contains(s, "Last imported") || !strings.Contains(s, "6 highlights from 4 sources, 4 notes made and 0 updated") || !strings.Contains(s, "4 sources have a note in Glossa.") {
		t.Fatalf("status: %s", s)
	}
}

func TestReadwisePreviewChangesNothingAndTheImportThatFollowsIsComplete(t *testing.T) {
	g := newRWRig(t)
	g.seed()
	g.on()
	n, err := g.button("preview")
	if err != nil || len(n) == 0 {
		t.Fatal(n, err)
	}
	s := g.statusText()
	for _, want := range []string{"Readwise has 6 highlights from 4 sources.", "1 source matches a book", "Importing would make 4 notes."} {
		if !strings.Contains(s, want) {
			t.Fatalf("the preview lacks %q: %s", want, s)
		}
	}
	if g.countNotes() != 0 || len(g.links("note")) != 0 || len(g.links("highlight")) != 0 || strings.Contains(s, "Last imported") {
		t.Fatal("a preview wrote something or counted as an import")
	}
	g.fake.reqs = nil
	if o := g.mustSync(connect.SyncNow); o.UpdatedHere != 4 || strings.Contains(g.fake.seen()[0], "updatedAfter") {
		t.Fatalf("the import after a preview is still the complete one: %+v %v", o, g.fake.seen())
	}
}

func TestReadwiseReimportChangesNothingAndAskingForEverythingFindsItUpToDate(t *testing.T) {
	g := newRWRig(t)
	g.seed()
	g.on()
	g.mustSync(connect.SyncNow)
	g.fake.reqs = nil
	o := g.mustSync(connect.SyncNow)
	reqs := g.fake.seen()
	if len(reqs) != 1 || !strings.Contains(reqs[0], "updatedAfter=") || o.Checked != 0 || o.UpdatedHere != 0 || g.countNotes() != 4 {
		t.Fatalf("an incremental import asks only for what changed after the last: %+v %v", o, reqs)
	}
	g.fake.reqs = nil
	o = g.mustSync(connect.SyncAll)
	if strings.Contains(g.fake.seen()[0], "updatedAfter") || o.Checked != 5 || o.UpdatedHere != 0 || len(o.Conflicts) != 0 || g.countNotes() != 4 || len(g.links("highlight")) != 6 {
		t.Fatalf("everything again: %+v", o)
	}
}

func TestReadwiseUpdatesOneSourceAndTakesOutDiscardedAndDeletedHighlights(t *testing.T) {
	g := newRWRig(t)
	g.seed()
	g.on()
	g.mustSync(connect.SyncNow)
	// One highlight of Knowing God is edited and another is added; Readwise sends only those.
	b := g.fake.book(3)
	b.Highlights[1].Text, b.Highlights[1].Updated = "Second, corrected.", later
	b.Highlights = append(b.Highlights, &rwHL{ID: 33, Text: "Third.", Updated: later, Loc: 330})
	o := g.mustSync(connect.SyncNow)
	if o.Checked != 1 || o.UpdatedHere != 1 {
		t.Fatalf("outcome = %+v", o)
	}
	body := g.note(g.noteOf("3")).Body
	for _, want := range []string{"To know God is to be known.", "Second, corrected.", "Third."} {
		if !strings.Contains(body, want) {
			t.Fatalf("missing %q:\n%s", want, body)
		}
	}
	if strings.Contains(body, "> Second.") {
		t.Fatal("the old text stayed")
	}
	// Discarded in Readwise.
	b.Highlights[0].Discard, b.Highlights[0].Updated = true, "2099-01-02T00:00:00Z"
	g.mustSync(connect.SyncNow)
	if body := g.note(g.noteOf("3")).Body; strings.Contains(body, "To know God") || !strings.Contains(body, "Second, corrected.") {
		t.Fatalf("body after a discard:\n%s", body)
	}
	// Deleted in Readwise: the export says so with includeDeleted.
	b.Highlights[1].Deleted, b.Highlights[1].Updated = true, "2099-01-03T00:00:00Z"
	b.Highlights[2].Deleted, b.Highlights[2].Updated = true, "2099-01-03T00:00:00Z"
	g.mustSync(connect.SyncNow)
	if body := g.note(g.noteOf("3")).Body; strings.Contains(body, "Second") || !strings.Contains(body, "No highlights are kept") {
		t.Fatalf("body after deleting:\n%s", body)
	}
	if len(g.links("highlight")) != 4 || g.countNotes() != 4 {
		t.Fatalf("highlights kept %d, notes %d", len(g.links("highlight")), g.countNotes())
	}
}

func TestReadwiseOnlyAnImportOfEverythingNoticesWhatIsGoneWithoutAWord(t *testing.T) {
	g := newRWRig(t)
	g.seed()
	g.on()
	g.mustSync(connect.SyncNow)
	// Gone from Readwise altogether (not even flagged): only a complete import can notice.
	b := g.fake.book(3)
	b.Highlights = b.Highlights[:1]
	if o := g.mustSync(connect.SyncNow); o.UpdatedHere != 0 {
		t.Fatalf("an incremental import guessed: %+v", o)
	}
	if o := g.mustSync(connect.SyncAll); o.UpdatedHere != 1 || strings.Contains(g.note(g.noteOf("3")).Body, "Second.") {
		t.Fatalf("everything again: %+v", o)
	}
}

func TestReadwiseEditedNoteIsNeverOverwrittenAndGoesToTheListWithThreeChoices(t *testing.T) {
	g := newRWRig(t)
	g.seed()
	g.on()
	g.mustSync(connect.SyncNow)
	nid := g.noteOf("3")
	mine := g.note(nid).Body + "\n\nMy own thought about this book."
	g.run("note.update", map[string]any{"id": nid, "body": mine}, nil)
	g.fake.book(3).Highlights = append(g.fake.book(3).Highlights, &rwHL{ID: 34, Text: "A new one.", Updated: later, Loc: 340})
	o := g.mustSync(connect.SyncNow)
	if len(o.Conflicts) != 1 || o.Conflicts[0].ItemID != nid || o.Conflicts[0].Kind != "note" || o.UpdatedHere != 0 {
		t.Fatalf("outcome = %+v", o)
	}
	c := o.Conflicts[0]
	if !strings.Contains(c.GlossaExcerpt, "My own thought") || !strings.Contains(c.TheirsExcerpt, "A new one.") || strings.Contains(c.TheirsExcerpt, "> ") {
		t.Fatalf("excerpts, in plain words: %+v", c)
	}
	if c.Choices["glossa"].Label != "Keep mine" || c.Choices["theirs"].Label != "Use Readwise’s text" || c.Choices["both"].Label != "Keep both" {
		t.Fatalf("the three choices are worded for Readwise: %+v", c.Choices)
	}
	if g.note(nid).Body != mine {
		t.Fatal("the edited note was changed")
	}
	if s := g.statusText(); !strings.Contains(s, "left as it is") {
		t.Fatalf("the card says so: %s", s)
	}
	// It stays waiting (and the new highlight is already kept): the next import lists it even though Readwise has nothing new.
	if o := g.mustSync(connect.SyncNow); len(o.Conflicts) != 1 || len(g.links("highlight")) != 7 {
		t.Fatalf("a pending conflict is listed again: %+v, highlights %d", o, len(g.links("highlight")))
	}
	g.fake.reqs = nil
	// Keep both: the person's note is untouched, and Readwise's text goes in a new linked note, with no network.
	if err := g.resolve(nid, "both"); err != nil || len(g.fake.seen()) != 0 {
		t.Fatal(err, g.fake.seen())
	}
	nn := g.noteOf("3")
	if nn == nid || g.note(nid).Body != mine || !strings.Contains(g.note(nn).Body, "A new one.") {
		t.Fatalf("both: the source's note is %s", nn)
	}
	if o := g.mustSync(connect.SyncNow); len(o.Conflicts) != 0 {
		t.Fatalf("still waiting: %+v", o)
	}
	// ... and from now on the new note follows Readwise.
	g.fake.book(3).Highlights[0].Text, g.fake.book(3).Highlights[0].Updated = "Changed again.", "2099-02-01T00:00:00Z"
	if o := g.mustSync(connect.SyncNow); o.UpdatedHere != 1 || len(o.Conflicts) != 0 || !strings.Contains(g.note(nn).Body, "Changed again.") {
		t.Fatalf("after both: %+v", o)
	}
}

func TestReadwiseUseReadwisesTextAndKeepMineStopsUpdating(t *testing.T) {
	g := newRWRig(t)
	g.seed()
	g.on()
	g.mustSync(connect.SyncNow)
	edit := func(sid string) string {
		nid := g.noteOf(sid)
		g.run("note.update", map[string]any{"id": nid, "body": "Rewritten by me."}, nil)
		return nid
	}
	n3, n2 := edit("3"), edit("2")
	g.fake.book(3).Highlights[0].Updated, g.fake.book(3).Highlights[0].Text = later, "Fresh 3."
	g.fake.book(2).Highlights[0].Updated, g.fake.book(2).Highlights[0].Text = later, "Fresh 2."
	if o := g.mustSync(connect.SyncNow); len(o.Conflicts) != 2 {
		t.Fatalf("conflicts = %+v", o.Conflicts)
	}
	if err := g.resolve(n3, "theirs"); err != nil {
		t.Fatal(err)
	}
	if b := g.note(n3).Body; !strings.Contains(b, "Fresh 3.") || strings.Contains(b, "Rewritten") {
		t.Fatalf("Readwise's text: %s", b)
	}
	if err := g.resolve(n2, "glossa"); err != nil {
		t.Fatal(err)
	}
	// A kept note is never touched again, and has nothing left to settle.
	g.fake.book(2).Highlights[0].Updated, g.fake.book(2).Highlights[0].Text = "2099-02-01T00:00:00Z", "Fresher 2."
	if o := g.mustSync(connect.SyncNow); len(o.Conflicts) != 0 || g.note(n2).Body != "Rewritten by me." {
		t.Fatalf("after keeping mine: %+v", o)
	}
	if err := g.resolve(n2, "theirs"); err == nil {
		t.Fatal("a kept note has nothing to settle")
	}
}

func TestReadwiseDeletedNoteIsNotMadeAgain(t *testing.T) {
	g := newRWRig(t)
	g.seed()
	g.on()
	g.mustSync(connect.SyncNow)
	g.run("note.delete", map[string]string{"id": g.noteOf("2")}, nil)
	g.fake.book(2).Highlights[0].Updated = later
	if o := g.mustSync(connect.SyncNow); o.UpdatedHere != 0 || g.countNotes() != 3 {
		t.Fatalf("outcome = %+v, notes %d", o, g.countNotes())
	}
	if o := g.mustSync(connect.SyncAll); o.UpdatedHere != 0 || g.countNotes() != 3 {
		t.Fatalf("everything again: %+v", o)
	}
}

func TestReadwiseWaitsOutASlowDownAndStopsWithAPlainWordWhenAskedTooOften(t *testing.T) {
	g := newRWRig(t)
	g.seed()
	g.on()
	g.fake.throttle, g.fake.retry = 2, "7"
	if o := g.mustSync(connect.SyncNow); o.UpdatedHere != 4 {
		t.Fatalf("outcome = %+v", o)
	}
	if len(g.waits) != 2 || g.waits[0] != 7*time.Second || g.waits[1] != 7*time.Second {
		t.Fatalf("waits = %v", g.waits)
	}
	// Asked to wait far too long, or too often: stop with a plain message and change nothing, and the clock does not move.
	for _, c := range []struct {
		throttle int
		retry    string
	}{{10, "3"}, {1, "3600"}} {
		h := newRWRig(t)
		h.seed()
		h.on()
		h.fake.throttle, h.fake.retry = c.throttle, c.retry
		_, err := h.sync(connect.SyncNow)
		if err == nil || !strings.Contains(err.Error(), "slow down") || h.countNotes() != 0 || strings.Contains(h.statusText(), "Last imported") {
			t.Fatalf("%v: err = %v", c, err)
		}
	}
}

func TestReadwiseMatchesALibraryBookOnlyWhenTheTitleAndAuthorsAgree(t *testing.T) {
	g := newRWRig(t)
	g.addBook("mc", "Mere Christianity", "C. S. Lewis")
	g.addBook("pp", "The Pilgrim’s Progress", "John Bunyan")
	g.addBook("kg", "Knowing God", "J. I. Packer")
	g.addBook("rv", "Revelation: A Commentary", "Greg Beale")
	g.addBook("ck", "The Songs of Jesus", "Tim Keller;Kathy Keller")
	g.addBook("jm", "The Crucified God", "Jürgen Moltmann")
	g.addBook("nm", "Systematic Theology: An Introduction", "Wayne Grudem")
	cases := []struct{ title, author, want string }{
		// the same book, written differently
		{"Mere Christianity", "C. S. Lewis", "mc"},
		{"MERE CHRISTIANITY", "c.s. lewis", "mc"},
		{"Mere Christianity", "Lewis, C.S.", "mc"},
		{"  Mere   Christianity ", "C S Lewis", "mc"},
		{"Pilgrim's Progress", "John Bunyan", "pp"},
		{"The Pilgrims Progress", "Bunyan, John", "pp"},
		{"Knowing God: 20th Anniversary Edition", "J.I. Packer", "kg"},
		{"Revelation", "Greg Beale", "rv"},
		{"A Revelation: A Commentary", "Beale, Greg", "rv"},
		{"The Songs of Jesus", "Tim Keller and Kathy Keller", "ck"},
		{"Songs of Jesus", "Kathy Keller & Tim Keller", "ck"},
		{"Songs of Jesus", "Keller, Kathy; Keller, Tim", "ck"},
		{"Crucified God", "Jurgen Moltmann", "jm"},
		{"Systematic Theology", "Wayne Grudem", "nm"},
		// near misses that must not match
		{"Mere Christianity", "Clive Staples Lewis", ""},
		{"Mere Christianity", "Lewis", ""},
		{"Mere Christianity", "C. S. Lewis and Walter Hooper", ""},
		{"Mere Christianity", "", ""},
		{"Mere Christianity Study Guide", "C. S. Lewis", ""},
		{"Mere", "C. S. Lewis", ""},
		{"Mere Christianit", "C. S. Lewis", ""},
		{"Screwtape Letters", "C. S. Lewis", ""},
		{"Knowing God", "J. I. Packar", ""},
		{"Knowing God", "Packer", ""},
		{"Knowing God the Father", "J. I. Packer", ""},
		{"Revelation: The Book of Hope", "Greg Beale", ""},
		{"Systematic Theology: Volume 2", "Wayne Grudem", ""},
		{"The Songs of Jesus", "Tim Keller", ""},
		{"The Songs of Jesus", "Timothy Keller and Kathy Keller", ""},
	}
	for i, c := range cases {
		g.fake.books = append(g.fake.books, &rwBook{ID: 100 + i, Title: c.title, Author: c.author, Category: "books", Highlights: []*rwHL{rwHighlight(1000+i, "x", "2026-02-04T00:00:00Z")}})
	}
	g.fake.pageSize = 100
	g.on()
	g.mustSync(connect.SyncNow)
	for i, c := range cases {
		if got := g.note(g.noteOf(itoa(100 + i))).ItemID; got != c.want {
			t.Errorf("(%q, %q) went to the book %q, want %q", c.title, c.author, got, c.want)
		}
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestReadwiseDoesNotGuessBetweenTwoBooksAndMatchesBooksOnly(t *testing.T) {
	g := newRWRig(t)
	g.addBook("a", "Knowing God", "J. I. Packer")
	g.addBook("b", "Knowing God", "Packer, J. I.")
	g.addBook("lib", "Mere Christianity", "C. S. Lewis")
	g.fake.books = []*rwBook{
		{ID: 3, Title: "Knowing God", Author: "J. I. Packer", Category: "books", Highlights: []*rwHL{rwHighlight(31, "x", "2026-02-04T00:00:00Z")}},
		{ID: 9, Title: "Mere Christianity", Author: "C. S. Lewis", Category: "articles", Highlights: []*rwHL{rwHighlight(91, "x", "2026-02-04T00:00:00Z")}},
	}
	g.on()
	g.mustSync(connect.SyncNow)
	if g.note(g.noteOf("3")).ItemID != "" || g.note(g.noteOf("9")).ItemID != "" {
		t.Fatal("attached to a guess, or an article to a book")
	}
	if s := g.statusText(); !strings.Contains(s, "Last imported") {
		t.Fatal(s)
	}
}

// An import that runs long stops, remembers where, and the next one carries on and finishes with the same result as one that
// ran straight through.
func TestReadwiseAnImportThatRunsLongCarriesOnWhereItStopped(t *testing.T) {
	g := newRWRigWith(t, "-1")
	g.seed()
	g.on()
	if o := g.mustSync(connect.SyncNow); o.UpdatedHere == 0 || o.UpdatedHere >= 4 {
		t.Fatalf("the first stretch made %d notes", o.UpdatedHere)
	}
	if s := g.statusText(); strings.Contains(s, "Last imported") || !strings.Contains(s, "stopped part of the way") {
		t.Fatalf("the clock must not move until the end: %s", s)
	}
	for i := 0; i < 5 && strings.Contains(g.statusText(), "stopped part of the way"); i++ {
		g.mustSync(connect.SyncNow)
	}
	s := g.statusText()
	if g.countNotes() != 4 || len(g.links("highlight")) != 6 || !strings.Contains(s, "Last imported") || !strings.Contains(s, "6 highlights from 4 sources, 4 notes made") {
		t.Fatalf("notes %d, highlights %d: %s", g.countNotes(), len(g.links("highlight")), s)
	}
	for _, r := range g.fake.seen()[1:] {
		if strings.Contains(r, "updatedAfter") {
			t.Fatalf("the carried-on import must ask the same question as the first: %v", g.fake.seen())
		}
	}
}

func TestReadwiseOnlyReadsAndNeverAsksForAnythingButTheTwoAddresses(t *testing.T) {
	g := newRWRig(t)
	g.seed()
	g.on()
	g.button("test")
	g.button("preview")
	g.mustSync(connect.SyncNow)
	for _, r := range g.fake.seen() {
		if !strings.HasPrefix(r, "/api/v2/auth/") && !strings.HasPrefix(r, "/api/v2/export/") {
			t.Fatalf("asked for %s", r)
		}
	}
	// The card says what is sent, and the permissions are what the plugin needs and no more.
	var m Manifest
	for _, x := range (&Manager{builtin: BuiltIn()}).builtins() {
		if x.ID == "readwise" {
			m = x
		}
	}
	want := []string{"items.read", "items.write", "links", "settings", "secret", "sync", "net:readwise.io"}
	if strings.Join(m.Permissions, ",") != strings.Join(want, ",") || m.Links != "library" || !strings.Contains(m.Sends, "only reads") {
		t.Fatalf("%+v", m)
	}
}
