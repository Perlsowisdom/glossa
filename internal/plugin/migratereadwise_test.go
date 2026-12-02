package plugin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/connect"
	"github.com/Perlsowisdom/glossa/internal/connect/syncutil"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// The first start after the update (T50a step 3): the Readwise plugin is installed, and what the Go connection kept is carried
// into it, once, without losing a link and without the first import seeing a change that is not there.

// A source as the Go connection wrote its note: the title, and the text it built from the source's details and highlights.
const (
	oldTitle1 = "Mere Christianity — Lewis, C.S."
	oldBody1  = "*[From Readwise](https://readwise.io/bookreview/1)*\n\n---\n\n> Pride is the complete anti-god state of mind.\n\nLocation 110 · [Open in Readwise](https://readwise.io/open/11)"
	oldMeta1  = `{"title":"Mere Christianity","author":"Lewis, C.S.","category":"books","readwise_url":"https://readwise.io/bookreview/1","tags":["Apologetics"]}`
	oldBlock1 = "> Pride is the complete anti-god state of mind.\n\nLocation 110 · [Open in Readwise](https://readwise.io/open/11)"
)

func (g *rwRig) oldSource(id, note, item, state, hash, meta string) {
	g.t.Helper()
	err := g.env.Store.Write(context.Background(), "readwise.import", func(tx *store.Tx) error {
		var it any
		if item != "" {
			it = item
		}
		return tx.Create("readwise_sources", store.Row{"source_id": id, "note_id": note, "item_id": it, "state": state, "body_hash": hash, "meta_json": meta, "synced_at": int64(1)})
	})
	if err != nil {
		g.t.Fatal(err)
	}
}

func (g *rwRig) oldHighlight(id, source, block string, loc int64, at string) {
	g.t.Helper()
	err := g.env.Store.Write(context.Background(), "readwise.import", func(tx *store.Tx) error {
		return tx.Create("readwise_highlights", store.Row{"highlight_id": id, "source_id": source, "block": block, "loc": loc, "at": at, "updated_at": at})
	})
	if err != nil {
		g.t.Fatal(err)
	}
}

func (g *rwRig) makeNote(title, body string, item string) string {
	g.t.Helper()
	p := map[string]any{"title": title, "body": body, "tags": []string{"readwise"}}
	if item != "" {
		p["item_id"], p["locator"] = item, map[string]any{"section": 1}
	}
	var n struct {
		ID string `json:"id"`
	}
	g.run("note.create", p, &n)
	return n.ID
}

// goConnection leaves behind what the Go connection would have: a token, the switch, the last import, and three sources, one note
// each: one up to date and on a library book, one the person kept as their own text, and one whose note the person deleted.
func (g *rwRig) goConnection(on bool) (n1, n2, n3 string) {
	g.t.Helper()
	g.addBook("lib-mc", "Mere Christianity", "C. S. Lewis")
	n1 = g.makeNote(oldTitle1, oldBody1, "lib-mc")
	n2 = g.makeNote("Knowing God — J. I. Packer", "My own words, kept.", "")
	n3 = g.makeNote("The Pilgrim's Progress — John Bunyan", "body", "")
	g.run("note.delete", map[string]string{"id": n3}, nil)
	g.oldSource("1", n1, "lib-mc", "linked", syncutil.Hash(oldTitle1, oldBody1), oldMeta1)
	g.oldHighlight("11", "1", oldBlock1, 110, "2026-02-01T00:00:00Z")
	g.oldSource("3", n2, "", "kept", syncutil.Hash("Knowing God — J. I. Packer", "an older text"), `{"title":"Knowing God","author":"J. I. Packer","category":"books"}`)
	g.oldHighlight("31", "3", "> To know God is to be known.", 310, "2026-02-04T00:00:00Z")
	g.oldSource("2", n3, "", "removed", syncutil.Hash("The Pilgrim's Progress — John Bunyan", "body"), `{"title":"The Pilgrim's Progress","author":"John Bunyan","category":"books"}`)
	g.oldHighlight("21", "2", "> I saw in my dream.", 210, "2026-02-03T00:00:00Z")
	if err := saveSettingJSON(context.Background(), g.env.Store, oldReadwiseEnabled, map[string]bool{"enabled": on}); err != nil {
		g.t.Fatal(err)
	}
	if err := saveSettingJSON(context.Background(), g.env.Store, oldReadwiseLast, map[string]any{"at": "2026-11-01T10:00:00Z", "sources": 3, "highlights": 3, "notes_new": 3, "notes_updated": 0}); err != nil {
		g.t.Fatal(err)
	}
	if err := g.keys.Set(oldReadwiseKeyName, rwToken); err != nil {
		g.t.Fatal(err)
	}
	// What Readwise holds is the same, and older than the last import.
	g.fake.books = []*rwBook{
		{ID: 1, Title: "Mere Christianity", Author: "Lewis, C.S.", Category: "books", Tags: []string{"Apologetics"}, Highlights: []*rwHL{{ID: 11, Text: "Pride is the complete anti-god state of mind.", Updated: "2026-02-01T00:00:00Z", Loc: 110}}},
		{ID: 2, Title: "The Pilgrim's Progress", Author: "John Bunyan", Category: "books", Highlights: []*rwHL{rwHighlight(21, "I saw in my dream.", "2026-02-03T00:00:00Z")}},
		{ID: 3, Title: "Knowing God", Author: "J. I. Packer", Category: "books", Highlights: []*rwHL{rwHighlight(31, "To know God is to be known.", "2026-02-04T00:00:00Z")}},
	}
	return
}

func (g *rwRig) prepareAgain() {
	g.t.Helper()
	g.m.prepMu.Lock()
	g.m.prepared = map[*store.Store]bool{}
	g.m.prepMu.Unlock()
	g.m.Prepare(context.Background(), g.env)
}

func (g *rwRig) forgetMigration() {
	g.t.Helper()
	if err := saveSettingJSON(context.Background(), g.env.Store, migrationsKey, map[string]bool{"any": true}); err != nil {
		g.t.Fatal(err)
	}
}

func (g *rwRig) settingRaw(key string) string {
	v, err := StoreSettings{Store: g.env.Store}.Load(context.Background(), "readwise", "device")
	if err != nil {
		g.t.Fatal(err)
	}
	return string(v[key])
}

func (g *rwRig) linkTable() map[string]string {
	out := map[string]string{}
	for _, kind := range []string{"note", "highlight"} {
		for _, l := range g.links(kind) {
			out[kind+"/"+l.ItemID] = l.OutsideID
		}
	}
	return out
}

func TestTheFirstStartInstallsReadwiseTurnedOffAndCarriesNothingWhenThereWasNoConnection(t *testing.T) {
	g := newRWBare(t, "")
	g.m.Prepare(context.Background(), g.env)
	e, err := g.m.load("readwise")
	if err != nil || !e.State.BuiltIn || e.State.Enabled {
		t.Fatalf("%v %+v", err, e.State)
	}
	if len(g.linkTable()) != 0 || g.settingRaw("last") != "" {
		t.Fatalf("something was carried that was not there: %v", g.linkTable())
	}
	// It is in Settings → Plugins, not in Settings → Connections' place any more: the person turns it on there.
	if _, err := g.m.enable(context.Background(), g.env, IDParams{ID: "readwise"}); err != nil {
		t.Fatal(err)
	}
}

func TestAConnectionThatWasOnIsCarriedOverWithItsTokenLastImportAndEveryLink(t *testing.T) {
	g := newRWBare(t, "")
	n1, n2, n3 := g.goConnection(true)
	g.m.Prepare(context.Background(), g.env)
	e, err := g.m.load("readwise")
	if err != nil || !e.State.Enabled {
		t.Fatalf("the plugin is turned on when the connection was: %v %+v", err, e.State)
	}
	// The token moved: the plugin's slot has it, the old one is gone, and the old connection is off (two importers would make two notes).
	if v, _ := g.keys.Get(SecretName("readwise")); v != rwToken {
		t.Fatal("the token did not move")
	}
	if v, _ := g.keys.Get(oldReadwiseKeyName); v != "" {
		t.Fatal("the old token is still there")
	}
	var conn struct{ Enabled bool }
	if !settingJSON(context.Background(), g.env.Store, oldReadwiseEnabled, &conn) || conn.Enabled {
		t.Fatalf("the old connection is still on: %+v", conn)
	}
	var last struct{ At string }
	if json.Unmarshal([]byte(g.settingRaw("last")), &last); last.At != "2026-11-01T10:00:00Z" {
		t.Fatalf("last import = %s", g.settingRaw("last"))
	}
	// Every link, kept with the library (it syncs); the old tables are left as they were.
	want := map[string]string{"note/" + n1: "source:1", "note/" + n2: "source:3", "note/" + n3: "source:2", "highlight/1/11": "highlight:11", "highlight/3/31": "highlight:31", "highlight/2/21": "highlight:21"}
	if got := g.linkTable(); len(got) != len(want) {
		t.Fatalf("links = %v", got)
	} else {
		for k, v := range want {
			if got[k] != v {
				t.Fatalf("links = %v", got)
			}
		}
	}
	var old int
	g.env.Store.QueryRow(context.Background(), `SELECT COUNT(*) FROM readwise_sources`).Scan(&old)
	if old != 3 {
		t.Fatal("the old tables were changed")
	}
	if l, _ := (StoreLinks{Store: g.env.Store}).List(context.Background(), "device", "readwise", ""); len(l) != 0 {
		t.Fatal("links must travel with the library")
	}

	// The first import asks only for what changed after the carried time, and finds nothing.
	g.fake.pageSize = 10
	g.fake.reqs = nil
	g.mustSync(connect.SyncNow)
	if r := g.fake.seen(); len(r) != 1 || !strings.Contains(r[0], "updatedAfter=2026-11-01T10%3A00%3A00Z") {
		t.Fatalf("%v", r)
	}
	// Asking for everything sees no false change: n1 is up to date, n2 stays the person's own text, n3 is not made again.
	o := g.mustSync(connect.SyncAll)
	if o.UpdatedHere != 0 || len(o.Conflicts) != 0 || g.countNotes() != 2 {
		t.Fatalf("the first import after the move: %+v, notes %d", o, g.countNotes())
	}
	if g.note(n1).Body != oldBody1 || g.note(n2).Body != "My own words, kept." {
		t.Fatal("a note was changed")
	}
	// A highlight Readwise changed is added to the note that was carried over.
	g.fake.book(1).Highlights = append(g.fake.book(1).Highlights, &rwHL{ID: 12, Text: "Second.", Updated: later, Loc: 120})
	if o := g.mustSync(connect.SyncNow); o.UpdatedHere != 1 || !strings.Contains(g.note(n1).Body, "Second.") || !strings.Contains(g.note(n1).Body, "Pride is the complete") {
		t.Fatalf("%+v %s", o, g.note(n1).Body)
	}
}

func TestACarriedConnectionThatWasOffLeavesThePluginOff(t *testing.T) {
	g := newRWBare(t, "")
	g.goConnection(false)
	g.m.Prepare(context.Background(), g.env)
	e, err := g.m.load("readwise")
	if err != nil || e.State.Enabled {
		t.Fatalf("%v %+v", err, e.State)
	}
	if v, _ := g.keys.Get(SecretName("readwise")); v != rwToken || len(g.linkTable()) != 6 {
		t.Fatal("what the person had is still carried, ready for when they turn it on")
	}
}

func TestCarryingReadwiseOverTwiceOrOnTwoDevicesNeverLosesOrDisplacesALink(t *testing.T) {
	g := newRWBare(t, "")
	n1, _, _ := g.goConnection(true)
	g.m.Prepare(context.Background(), g.env)
	before := g.linkTable()

	// Another device did the same first, and then the person chose "Keep both" for source 1 there: the source now has a new note, and
	// that link has been synced here. This device's own run comes after and must not put the old note back.
	nn := g.makeNote("Mere Christianity — Lewis, C.S. (new)", oldBody1, "lib-mc")
	if err := (StoreLinks{Store: g.env.Store}).Set(context.Background(), "library", "readwise", Link{Kind: "note", ItemID: nn, OutsideID: "source:1", Fingerprint: "x", Extra: json.RawMessage(`{"st":"linked","m":` + oldMeta1 + `}`)}); err != nil {
		t.Fatal(err)
	}
	// One highlight's text was changed by the plugin since; a rerun must not overwrite it with the old row's text.
	if err := (StoreLinks{Store: g.env.Store}).Set(context.Background(), "library", "readwise", Link{Kind: "highlight", ItemID: "1/11", OutsideID: "highlight:11", Extra: json.RawMessage(`{"b":"> newer","l":110,"a":"","u":""}`)}); err != nil {
		t.Fatal(err)
	}
	g.forgetMigration()
	g.prepareAgain()
	after := g.linkTable()
	if len(after) != len(before) || after["note/"+nn] != "source:1" || after["note/"+n1] != "" {
		t.Fatalf("a link was lost or put back:\nbefore %v\nafter  %v", before, after)
	}
	for _, l := range g.links("highlight") {
		if l.ItemID == "1/11" && !strings.Contains(string(l.Extra), "newer") {
			t.Fatalf("a link the plugin already had was overwritten: %s", l.Extra)
		}
	}
	// Run once more with nothing to do: the same.
	g.forgetMigration()
	g.prepareAgain()
	if again := g.linkTable(); len(again) != len(after) {
		t.Fatalf("%v", again)
	}
}
