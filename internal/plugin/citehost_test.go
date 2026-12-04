package plugin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Perlsowisdom/glossa/internal/cite"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/library"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// A small plugin that offers sources, with answers that go wrong in the ways a plugin's can: too big, not CSL-JSON, a
// title with something in it, an id that is not its own, and an attempt to write.
const refsJS = `
const book = (key, title, extra) => Object.assign({ key, csl: { id: "other/" + key, type: "book", title, author: [{ family: "Smith", given: "A." }], issued: { "date-parts": [[2001]] } } }, extra || {});
let version = 5;
glossa.register({
  async cite(call) {
    if (call.op === "items") {
      if (call.query === "huge") return { items: [book("HUGE0001", "x".repeat(100000)), book("TYPE0001", "Odd type", { csl: { id: "z", type: "<b>", title: "Odd type" } }), book("GOOD0001", "Fine")] };
      if (call.query === "shape") return { items: [{ key: "SHAPE001", csl: { id: "a", type: "book", title: "T".repeat(5000), unknown: "<script>", note: "n" } }, { key: "../bad", csl: { id: "b", type: "book", title: "Bad key" } }] };
      if (call.query === "write") {
        let said = "";
        try { await glossa.items.create("note", { title: "from a plugin" }); said = "wrote"; } catch (e) { said = e.message; }
        return { items: [book("WRITE001", said)] };
      }
      return { items: [book("AAAA1111", "Alpha"), book("BBBB2222", "Beta")], total: 2, version, via: "the fake" };
    }
    if (call.op === "item") {
      if (call.key === "GONE0001") { const e = new Error("no such item"); e.code = "not_found"; throw e; }
      return { csl: book(call.key, "Item " + call.key).csl, version };
    }
    if (call.op === "changed") {
      if (call.since === version) return { notModified: true, version };
      return { version, items: call.keys.filter((k) => k !== "BBBB2222").map((k) => ({ key: k, csl: book(k, "New " + k).csl })) };
    }
    return { collections: [] };
  },
});`

const refsManifest = `{"id":"zotero","name":"Zotero","version":"1.0.0","author":"Glossa","licence":"MIT","minGlossa":"0.7.0","apiVersion":1,"kind":"connection","main":"main.js","permissions":["cite"]}`

type citeRig struct {
	t   *testing.T
	m   *Manager
	reg *command.Registry
	env *command.Env
	rs  *cite.Resolver
}

func newCiteRig(t *testing.T, manifest, code string) *citeRig {
	t.Helper()
	reg := command.NewRegistry()
	core.Register(reg)
	library.Register(reg)
	fsys := fstest.MapFS{"zotero/plugin.json": {Data: []byte(manifest)}, "zotero/main.js": {Data: []byte(code)}}
	g := &citeRig{t: t, reg: reg, env: &command.Env{Store: openStore(t)}}
	g.m = NewManager(t.TempDir(), secrets.NewMemory(), reg, fsys)
	g.m.Limits = fastLimits()
	t.Cleanup(g.m.Close)
	cite.SetProviders(reg, g.m.CiteProviders)
	g.rs = cite.NewResolver(reg, t.TempDir())
	return g
}

func (g *citeRig) on() {
	g.t.Helper()
	ctx := context.Background()
	if _, err := g.m.addBack(ctx, g.env, IDParams{ID: "zotero"}); err != nil {
		g.t.Fatal(err)
	}
	if _, err := g.m.enable(ctx, g.env, IDParams{ID: "zotero"}); err != nil {
		g.t.Fatal(err)
	}
}

func (g *citeRig) search(q string) cite.SearchResult {
	return g.rs.Search(context.Background(), g.env, q, 30)
}

func (g *citeRig) kept() int {
	var n int
	g.env.Store.QueryRow(context.Background(), `SELECT COUNT(*) FROM cite_items`).Scan(&n)
	return n
}

func TestAPluginsSourcesAreCheckedBeforeTheyAreUsed(t *testing.T) {
	g := newCiteRig(t, refsManifest, refsJS)
	g.on()
	titles := func(q string) []string {
		var out []string
		for _, s := range g.search(q).Sources {
			if strings.HasPrefix(s.Key, "zotero:") {
				out = append(out, s.Key+"="+s.Title)
			}
		}
		return out
	}
	// The key is the plugin's id and its own key, whatever id the CSL-JSON carried.
	got := titles("")
	if len(got) != 2 || got[0] != "zotero:AAAA1111=Alpha" {
		t.Fatalf("%v", got)
	}
	if s := g.search("").Sources; s[len(s)-1].Kind != cite.KindZotero {
		t.Errorf("%+v", s[len(s)-1])
	}
	// Too big, an odd type and a bad key are left out; the good one stays.
	if got := titles("huge"); len(got) != 1 || got[0] != "zotero:GOOD0001=Fine" {
		t.Errorf("huge: %v", got)
	}
	// Long text is cut and the bad key is dropped.
	got = titles("shape")
	if len(got) != 1 || len(got[0]) > len("zotero:SHAPE001=")+2000 {
		t.Errorf("shape: %d %v", len(got), len(got[0]))
	}
	if g.kept() != 0 {
		t.Error("looking at sources kept something")
	}
}

func TestAKeptCopyHoldsOnlyWhatTheCoreChecked(t *testing.T) {
	g := newCiteRig(t, refsManifest, refsJS)
	g.on()
	ctx := context.Background()
	if err := g.rs.Keep(ctx, g.env, "zotero:AAAA1111"); err != nil {
		t.Fatal(err)
	}
	var raw, title string
	var ver int
	g.env.Store.QueryRow(ctx, `SELECT csl_json, title, library_version FROM cite_items WHERE id = 'zotero:AAAA1111'`).Scan(&raw, &title, &ver)
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil || m["id"] != "zotero:AAAA1111" || title != "Item AAAA1111" || ver != 5 {
		t.Fatalf("%s %q %d %v", raw, title, ver, err)
	}
	if g.rs.Keep(ctx, g.env, "zotero:GONE0001") == nil || g.kept() != 1 {
		t.Error("a source the plugin does not have was kept")
	}
	if err := g.rs.Keep(ctx, g.env, "zotero:../x"); err == nil {
		t.Error("a bad key was accepted")
	}
}

func TestAPluginCannotWriteAnythingItself(t *testing.T) {
	g := newCiteRig(t, refsManifest, refsJS)
	g.on()
	var found string
	for _, s := range g.search("write").Sources {
		if s.Key == "zotero:WRITE001" {
			found = s.Title
		}
	}
	if !strings.Contains(found, "didn't ask") {
		t.Fatalf("the plugin was able to try: %q", found)
	}
	if g.kept() != 0 {
		t.Error("something was kept without the core keeping it")
	}
	var n int
	g.env.Store.QueryRow(context.Background(), `SELECT COUNT(*) FROM documents`).Scan(&n)
	if n != 0 {
		t.Error("a note appeared")
	}
}

func TestACitationStillRendersFromItsKeptCopyWhenThePluginIsOff(t *testing.T) {
	g := newCiteRig(t, refsManifest, refsJS)
	g.on()
	ctx := context.Background()
	if err := g.rs.Keep(ctx, g.env, "zotero:BBBB2222"); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.disable(ctx, g.env, IDParams{ID: "zotero"}); err != nil {
		t.Fatal(err)
	}
	s := g.search("item bbbb")
	if len(s.Sources) != 1 || !s.Sources[0].Kept || s.Sources[0].Key != "zotero:BBBB2222" || len(s.Notes) != 0 {
		t.Fatalf("%+v", s)
	}
	if src, gone := g.rs.Describe(ctx, g.env, "zotero:BBBB2222"); gone != "" || src.Title != "Item BBBB2222" {
		t.Errorf("%+v %q", src, gone)
	}
	if _, gone := g.rs.Describe(ctx, g.env, "zotero:AAAA1111"); gone == "" {
		t.Error("a source that was never kept was found with its plugin off")
	}
	if err := g.rs.Keep(ctx, g.env, "zotero:AAAA1111"); err == nil || !strings.Contains(err.Error(), "turned off") {
		t.Errorf("%v", err)
	}
	if _, err := g.rs.Refresh(ctx, g.env); err == nil {
		t.Error("a refresh with nothing on")
	}
}

func TestRefreshAsksOnlyWhetherTheLibraryChanged(t *testing.T) {
	g := newCiteRig(t, refsManifest, refsJS)
	g.on()
	ctx := context.Background()
	for _, k := range []string{"zotero:AAAA1111", "zotero:BBBB2222"} {
		if err := g.rs.Keep(ctx, g.env, k); err != nil {
			t.Fatal(err)
		}
	}
	res, err := g.rs.Refresh(ctx, g.env)
	if err != nil || res.Kept != 2 || res.Unchanged != 2 || res.Updated != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	// Kept at an older version: the plugin sends what it has, and one source it no longer has stays kept.
	for _, id := range []string{"zotero:AAAA1111", "zotero:BBBB2222"} {
		id := id
		if err := g.env.Store.Write(ctx, "test", func(tx *store.Tx) error {
			return tx.Update("cite_items", store.Row{"id": id}, store.Row{"library_version": 1})
		}); err != nil {
			t.Fatal(err)
		}
	}
	res, err = g.rs.Refresh(ctx, g.env)
	if err != nil || res.Updated != 1 || res.Missing != 1 || g.kept() != 2 {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestAPluginIdThatClashesWithTheCoreIsRefused(t *testing.T) {
	for _, id := range cite.CorePrefixes {
		m := Manifest{ID: id, Name: "Mine", Version: "1.0.0", Author: "A", Licence: "MIT", MinGlossa: "0.7.0", APIVersion: 1, Kind: KindTool, Main: "main.js", Permissions: []string{"cite"}}
		if p := m.Validate(CheckOptions{}); !has(p, "already used") {
			t.Errorf("%s: %v", id, p)
		}
		// Without asking for cite there is nothing to clash with.
		m.Permissions = []string{"settings"}
		if p := m.Validate(CheckOptions{}); has(p, "already used") {
			t.Errorf("%s without cite: %v", id, p)
		}
	}
	// Glossa's writing format knows the prefixes of the plugins that offer sources: another id cannot offer them yet.
	m0 := Manifest{ID: "mine", Name: "Mine", Version: "1.0.0", Author: "A", Licence: "MIT", MinGlossa: "0.7.0", APIVersion: 1, Kind: KindTool, Main: "main.js", Permissions: []string{"cite"}}
	if p := m0.Validate(CheckOptions{}); !has(p, "cannot offer sources yet") {
		t.Errorf("%v", p)
	}
	// A built-in id (zotero) is only for the plugin that ships with Glossa.
	m := Manifest{ID: "zotero", Name: "Mine", Version: "1.0.0", Author: "A", Licence: "MIT", MinGlossa: "0.7.0", APIVersion: 1, Kind: KindTool, Main: "main.js", Permissions: []string{"cite"}}
	if p := m.Validate(CheckOptions{}); !has(p, "comes with Glossa") {
		t.Errorf("%v", p)
	}
	// A sync plugin never offers sources.
	m = Manifest{ID: "mine", Name: "Mine", Version: "1.0.0", Author: "A", Licence: "MIT", MinGlossa: "0.7.0", APIVersion: 1, Kind: KindSync, Main: "main.js", Permissions: []string{"cite"}}
	if p := m.Validate(CheckOptions{}); !has(p, "cannot ask for") {
		t.Errorf("%v", p)
	}
}
