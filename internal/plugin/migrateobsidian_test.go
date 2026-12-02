package plugin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/connect/syncutil"
	"github.com/Perlsowisdom/glossa/internal/safefolder"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// The first start after the update (T51a step 3): the Obsidian plugin is installed, and what the Go connection kept is carried into it,
// once, without losing a link and without the first sync seeing a change that is not there.

func (g *obRig) prepareAgain() {
	g.t.Helper()
	g.m.prepMu.Lock()
	g.m.prepared = map[*store.Store]bool{}
	g.m.prepMu.Unlock()
	g.m.Prepare(context.Background(), g.env)
}

func (g *obRig) oldLink(kind, id, path, gh, fh string) {
	g.t.Helper()
	err := g.env.Store.Write(context.Background(), "obsidian.link", func(tx *store.Tx) error {
		return tx.Create("obsidian_links", store.Row{"kind": kind, "item_id": id, "path": path, "glossa_hash": gh, "file_hash": fh, "synced_at": int64(1)})
	})
	if err != nil {
		g.t.Fatal(err)
	}
}

// goConnection leaves behind what the Go connection would have: the switch, the vault and folder, the last export and import, and the
// links of two notes that were exported (the files are there, matching).
func (g *obRig) goConnection(on bool) (a, b string) {
	g.t.Helper()
	a = g.note("Alpha", "first", "John 3:16", "x")
	b = g.sermon("Beta", "second")
	root, err := safefolder.Open(g.vault)
	if err != nil {
		g.t.Fatal(err)
	}
	g.vault = root.Dir()
	// What the Go connection wrote, and the hashes it kept: the same ones the plugin computes.
	g.put("Notes/Alpha.md", "---\ntitle: Alpha\nglossa_id: "+a+"\nglossa_kind: note\npassages:\n  - John 3:16\ntags:\n  - x\n---\nfirst\n")
	g.put("Notes/Beta.md", "---\ntitle: Beta\nglossa_id: "+b+"\nglossa_kind: sermon\n---\nsecond\n")
	ga := syncutil.Hash("note", "Alpha", "first", "John 3:16", "x")
	gb := syncutil.Hash("sermon", "Beta", "second", "", "")
	g.oldLink("note", a, "Notes/Alpha.md", ga, ga)
	g.oldLink("sermon", b, "Notes/Beta.md", gb, gb)
	save := func(k string, v any) {
		if err := saveSettingJSON(context.Background(), g.env.Store, k, v); err != nil {
			g.t.Fatal(err)
		}
	}
	save(oldObsidianEnabled, map[string]bool{"enabled": on})
	save(oldObsidianConfig, map[string]string{"vault": g.vault, "subfolder": "Notes"})
	save(oldObsidianSync, map[string]any{
		"export": map[string]any{"at": "2026-11-01T10:00:00Z", "written": 2, "unchanged": 0},
		"import": map[string]any{"at": "2026-11-02T10:00:00Z", "created": 1, "updated": 0, "unchanged": 1},
	})
	return a, b
}

func TestTheFirstStartInstallsObsidianTurnedOffAndCarriesNothingWhenThereWasNoConnection(t *testing.T) {
	g := newObBare(t)
	g.m.Prepare(context.Background(), g.env)
	e, err := g.m.load("obsidian")
	if err != nil || !e.State.BuiltIn || e.State.Enabled {
		t.Fatalf("%v %+v", err, e.State)
	}
	if len(g.links()) != 0 || g.setting("vault") != "" || g.setting("lastExport") != "" {
		t.Fatal("something was carried that was not there")
	}
}

func TestAnObsidianConnectionThatWasOnMovesOverWithItsLinksAndNothingLooksChanged(t *testing.T) {
	g := newObBare(t)
	a, b := g.goConnection(true)
	g.m.Prepare(context.Background(), g.env)
	e, _ := g.m.load("obsidian")
	if !e.State.Enabled {
		t.Fatal("the plugin was not turned on")
	}
	var conn struct{ Enabled bool }
	if !settingJSON(context.Background(), g.env.Store, oldObsidianEnabled, &conn) || conn.Enabled {
		t.Fatal("the old connection is still on")
	}
	var vault, vaultID string
	json.Unmarshal([]byte(g.setting("vault")), &vault)
	json.Unmarshal([]byte(g.setting("vaultId")), &vaultID)
	if vault != g.vault || g.setting("subfolder") != `"Notes"` || vaultID != safefolder.ID(g.vault) {
		t.Fatalf("settings: %s %s %s", vault, g.setting("subfolder"), vaultID)
	}
	if !strings.Contains(g.setting("lastExport"), "2026-11-01T10:00:00Z") || !strings.Contains(g.setting("lastImport"), "2026-11-02") {
		t.Fatalf("last: %s %s", g.setting("lastExport"), g.setting("lastImport"))
	}
	ls := map[string]Link{}
	for _, l := range g.links() {
		ls[l.ItemID] = l
	}
	if len(ls) != 2 || ls[a].OutsideID != "Notes/Alpha.md" || ls[b].OutsideID != "Notes/Beta.md" || ls[a].Fingerprint == "" || !strings.Contains(string(ls[a].Extra), `"f":"`) {
		t.Fatalf("links: %+v", ls)
	}
	// The first sync sees no false change: nothing is written, nothing is brought in, nothing is asked, and no vault is forgotten.
	o := g.mustSync("now")
	if o.UpdatedThere != 0 || o.UpdatedHere != 0 || len(o.Conflicts) != 0 || len(g.links()) != 2 || len(g.notes()) != 1 {
		t.Fatalf("first sync: %+v", o)
	}
	if !strings.Contains(g.file("Notes/Alpha.md"), "first\n") || len(g.names("Notes")) != 2 {
		t.Error("a file changed")
	}
	// An edit in the file after the move is a change like any other.
	g.put("Notes/Alpha.md", strings.Replace(g.file("Notes/Alpha.md"), "first", "first, edited", 1))
	if o := g.mustSync("now"); o.UpdatedHere != 1 || g.getNote(a).Body != "first, edited" {
		t.Fatalf("after an edit: %+v", o)
	}
}

func TestAnObsidianConnectionThatWasOffMovesItsLinksAndLeavesThePluginOff(t *testing.T) {
	g := newObBare(t)
	g.goConnection(false)
	g.m.Prepare(context.Background(), g.env)
	if e, _ := g.m.load("obsidian"); e.State.Enabled || len(g.links()) != 2 || g.setting("vault") == "" {
		t.Fatalf("%+v %d", e.State, len(g.links()))
	}
}

func TestTheObsidianMoveIsSafeToRunTwiceAndNeverLosesALink(t *testing.T) {
	g := newObBare(t)
	a, _ := g.goConnection(true)
	g.m.Prepare(context.Background(), g.env)
	// The person made a link of their own meanwhile, and the marker is lost: the move runs again.
	g.mustSync("now")
	if err := saveSettingJSON(context.Background(), g.env.Store, migrationsKey, map[string]bool{"any": true, "readwise": true}); err != nil {
		t.Fatal(err)
	}
	before := len(g.links())
	n := g.note("Gamma", "third", "")
	g.mustSend("note", n)
	// A link the plugin already has is not overwritten, whatever the old table says; one that is only in the old table is added.
	n2 := g.note("Delta", "fourth", "")
	g.oldLink("note", n, "Notes/Gamma-old.md", "old", "old") // the plugin has a link for this note already
	g.oldLink("note", n2, "Notes/Gamma.md", "old", "old")    // the plugin has a link for this file already
	g.prepareAgain()
	g.prepareAgain()
	var kept Link
	for _, l := range g.links() {
		if l.ItemID == a {
			kept = l
		}
	}
	if kept.OutsideID != "Notes/Alpha.md" || len(g.links()) != before+1 {
		t.Fatalf("links: %+v (%d, was %d)", kept, len(g.links()), before)
	}
	raw, _ := json.Marshal(g.links())
	if strings.Contains(string(raw), "Gamma-old") || strings.Contains(string(raw), n2) {
		t.Fatalf("a link was overwritten or displaced: %s", raw)
	}
	// obsidian_links stays, unused.
	var rows int
	g.env.Store.QueryRow(context.Background(), `SELECT COUNT(*) FROM obsidian_links`).Scan(&rows)
	if rows != 4 { // the two that were carried and the two added by this test
		t.Fatalf("obsidian_links has %d rows", rows)
	}
}
