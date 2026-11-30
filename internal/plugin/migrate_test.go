package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/connect"
	"github.com/Perlsowisdom/glossa/internal/connect/syncutil"
	"github.com/Perlsowisdom/glossa/internal/document"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// The first start after the update (T49 step 5): the Any plugin is installed, and what the Go connection kept is
// carried into it, once, without losing a link.

type migRig struct {
	*anyRig
}

// newMigRig is a library the Go connection had been used in: no plugin installed yet (it is installed by Prepare).
func newMigRig(t *testing.T) *migRig {
	t.Helper()
	reg := command.NewRegistry()
	core.Register(reg)
	document.Register(reg)
	g := &anyRig{t: t, fake: newFakeAny(t), keys: secrets.NewMemory(), dir: t.TempDir(), reg: reg, dead: freePort(t)}
	g.env = &command.Env{Store: openStore(t)}
	g.m = NewManager(g.dir, g.keys, reg, anyFolder(t, g.fake.port(), g.dead))
	g.m.Net = NetConfig{Rate: 1000, Burst: 1000}
	g.m.Limits = Limits{Step: 5 * time.Second, Call: 30 * time.Second, DialogWait: 10 * time.Second, MaxPending: 16, MaxCode: MaxCodeBytes}
	t.Cleanup(g.m.Close)
	return &migRig{g}
}

func (g *migRig) oldSetting(key string, v any) {
	g.t.Helper()
	if err := saveSettingJSON(context.Background(), g.env.Store, key, v); err != nil {
		g.t.Fatal(err)
	}
}

func (g *migRig) oldLink(kind, item, space, object, glossaHash, anyHash, modified string) {
	g.t.Helper()
	err := g.env.Store.Write(context.Background(), "any.link", func(tx *store.Tx) error {
		return tx.Create("any_links", store.Row{"kind": kind, "item_id": item, "space_id": space, "object_id": object,
			"glossa_hash": glossaHash, "any_hash": anyHash, "any_modified": modified, "synced_at": int64(1700000000000)})
	})
	if err != nil {
		g.t.Fatal(err)
	}
}

// modified is the change time of a page as Any wrote it, which is what the Go connection saved.
func (g *migRig) modified(id string) string {
	g.fake.mu.Lock()
	defer g.fake.mu.Unlock()
	return fmt.Sprint(g.fake.record(g.fake.objs[id])["modifiedAt"].(map[string]any)["$date"])
}

// linked makes a note, a page for it, and the any_links row the Go connection would have kept after a sync.
func (g *migRig) linked(title, body, ref string) (note, page string) {
	g.t.Helper()
	note = g.note(title, body, ref)
	page = g.fake.add(spaceA, title, body)
	passages := ""
	if ref != "" {
		passages = g.getNote(note).Ref.Display
	}
	g.oldLink("note", note, spaceA, page, syncutil.Hash(strings.TrimSpace(title), strings.TrimSpace(body), passages), syncutil.Hash(strings.TrimSpace(title), strings.TrimSpace(body)), g.modified(page))
	return note, page
}

func (g *migRig) settings() map[string]json.RawMessage {
	v, err := StoreSettings{Store: g.env.Store}.Load(context.Background(), "any", "device")
	if err != nil {
		g.t.Fatal(err)
	}
	return v
}

func (g *migRig) prepareAgain() {
	g.m.prepMu.Lock()
	g.m.prepared = map[*store.Store]bool{}
	g.m.prepMu.Unlock()
	g.m.Prepare(context.Background(), g.env)
}

func TestTheFirstStartInstallsAnyTurnedOffAndCarriesNothingWhenThereWasNoConnection(t *testing.T) {
	g := newMigRig(t)
	g.m.Prepare(context.Background(), g.env)
	e, err := g.m.load("any")
	if err != nil || !e.State.BuiltIn || e.State.Enabled || e.State.NotReviewed {
		t.Fatalf("%v %+v", err, e.State)
	}
	if len(g.settings()) != 0 || g.linkCount() != 0 {
		t.Fatalf("something was carried that was not there: %v", g.settings())
	}
	var l ListOut
	if out, err := g.m.list(context.Background(), g.env, struct{}{}); err != nil || len(out.Installed) != 1 || len(out.Included) != 0 {
		t.Fatalf("%v %+v", err, out)
	} else {
		l = out
	}
	_ = l
	// It is the one in Settings → Plugins; the person turns it on there.
	if _, err := g.m.enable(context.Background(), g.env, IDParams{ID: "any"}); err != nil {
		t.Fatal(err)
	}
}

func TestAnyThatWasOnIsCarriedOverWithItsAddressSpaceKeyAndLinks(t *testing.T) {
	g := newMigRig(t)
	n1, p1 := g.linked("Romans note", "Grace is **free**.", "Rom 8:1")
	n2, p2 := g.linked("Second", "More text", "")
	// A sermon, linked the same way.
	s := g.sermon("On grace", "Body of it", "John 3:16", "2026-11-01", "Grace")
	sp := g.fake.add(spaceA, "On grace", "Body of it")
	doc := g.getDoc(s)
	passages := fmt.Sprint(doc["passage"].(map[string]any)["display"])
	g.oldLink("sermon", s, spaceA, sp, syncutil.Hash("On grace", "Body of it", passages), syncutil.Hash("On grace", "Body of it"), g.modified(sp))

	g.oldSetting("connect.any", map[string]any{"enabled": true})
	g.oldSetting("connect.any.address", map[string]any{"address": "http://" + g.fake.addr(), "manual": true})
	g.oldSetting("connect.any.pairing", map[string]any{"paired": true, "account": "acct-1"})
	g.oldSetting("connect.any.space", map[string]any{"space_id": spaceA, "name": "Study"})
	g.keys.Set("connect.any.key", "old-key-123456")

	g.m.Prepare(context.Background(), g.env)

	e, err := g.m.load("any")
	if err != nil || !e.State.Enabled || e.State.AskedPort != g.fake.port() {
		t.Fatalf("%v %+v", err, e.State)
	}
	v := g.settings()
	if string(v["address"]) != `"`+g.fake.addr()+`"` || string(v["space"]) != `{"id":"`+spaceA+`","name":"Study"}` || !strings.Contains(string(v["paired"]), `"paired":true`) || !strings.Contains(string(v["paired"]), "acct-1") {
		t.Fatalf("%s", v)
	}
	// The key moved from its old name to the plugin's slot, and the old one is gone.
	if got, _ := g.keys.Get(SecretName("any")); got != "old-key-123456" {
		t.Fatalf("%q", got)
	}
	if _, err := g.keys.Get("connect.any.key"); err == nil {
		t.Fatal("the old key was left in the credential store")
	}
	// Every link came across, per device, with its baselines.
	if g.linkCount() != 3 {
		t.Fatalf("%d links", g.linkCount())
	}
	l := g.link("note", n1)
	if l == nil || l.OutsideID != spaceA+"/"+p1 || l.Fingerprint == "" {
		t.Fatalf("%+v", l)
	}
	var x map[string]any
	json.Unmarshal(l.Extra, &x)
	if x["s"] != spaceA || x["o"] != p1 || x["g"] == "" || x["a"] == "" || x["m"] != g.modified(p1) {
		t.Fatalf("%s", l.Extra)
	}
	if got, _ := (StoreLinks{Store: g.env.Store}).Get(context.Background(), "library", "any", "note", n1); got != nil {
		t.Fatal("the link was made per library")
	}
	// The plugin is ready (paired), its entries show, and the first sync sees no false change: nothing is written.
	if g.labels("note") != "Send to Any | Change supertag and properties…" || !g.usable() {
		t.Fatal("not ready after carrying the pairing over")
	}
	g.fake.forget()
	out, err := g.sync(connect.SyncNow)
	if err != nil || out.Checked != 3 || out.UpdatedHere != 0 || out.UpdatedThere != 0 || len(out.Conflicts) != 0 {
		t.Fatalf("%v %+v", err, out)
	}
	if g.fake.count("PUT", ".") != 0 || g.fake.count("POST", ".") != 0 {
		t.Fatalf("the first sync wrote something: %v", g.fake.seen())
	}
	// And the carried links work: a change on either side is seen.
	g.setNote(n1, map[string]any{"body": "Grace is **free**. Changed."})
	g.fake.edit(p2, "Second", "changed in any")
	out, _ = g.sync(connect.SyncNow)
	if out.UpdatedThere != 1 || out.UpdatedHere != 1 || g.getNote(n2).Body != "changed in any" || g.fake.page(p1).Markdown != "Grace is **free**. Changed." {
		t.Fatalf("%+v", out)
	}
	// Sending the carried note again updates the same page, with no question: it has no supertag chosen, so it
	// stays the plain page it was.
	g.setNote(n1, map[string]any{"body": "once more"})
	g.mustMenu("send", "note", n1, nil)
	if len(g.fake.pages(spaceA)) != 3 || g.fake.page(p1).Markdown != "once more" {
		t.Fatal("a carried link made a duplicate")
	}
}

func TestRunningTheMigrationAgainNeverOverwritesAnythingOrLosesALink(t *testing.T) {
	g := newMigRig(t)
	n1, _ := g.linked("One", "first text", "")
	g.oldSetting("connect.any", map[string]any{"enabled": true})
	g.oldSetting("connect.any.pairing", map[string]any{"paired": true, "account": "acct-1"})
	g.oldSetting("connect.any.space", map[string]any{"space_id": spaceA, "name": "Study"})
	g.oldSetting("connect.any.address", map[string]any{"address": "http://" + g.fake.addr()})
	g.m.Prepare(context.Background(), g.env)
	if v := g.settings(); string(v["found"]) != `"`+g.fake.addr()+`"` || v["address"] != nil {
		t.Fatalf("a usual address that was found should be remembered, not typed: %s", v)
	}
	if e, _ := g.m.load("any"); e.State.AskedPort != 0 {
		t.Fatal("a usual port was treated as typed")
	}
	// The plugin goes on: the person sends again and the baseline moves on.
	g.setNote(n1, map[string]any{"body": "second text"})
	g.mustMenu("send", "note", n1, nil)
	moved := g.link("note", n1)
	// Run twice (the marker is there): nothing changes.
	g.prepareAgain()
	// Run twice more without the marker, as if it had been lost: still nothing is overwritten, nothing is lost.
	if err := saveSettingJSON(context.Background(), g.env.Store, migrationsKey, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	g.oldSetting("connect.any.space", map[string]any{"space_id": spaceB, "name": "Church"})
	g.prepareAgain()
	again := g.link("note", n1)
	if again == nil || again.Fingerprint != moved.Fingerprint || string(again.Extra) != string(moved.Extra) {
		t.Fatalf("a link the plugin had moved on was overwritten:\n%s\n%s", moved.Extra, again.Extra)
	}
	if v := g.settings(); !strings.Contains(string(v["space"]), spaceA) {
		t.Fatalf("a setting the plugin already had was overwritten: %s", v["space"])
	}
	if g.linkCount() != 1 {
		t.Fatal("a link was lost or made twice")
	}
	// any_links itself is left as it was, unused.
	var n int
	g.env.Store.QueryRow(context.Background(), `SELECT COUNT(*) FROM any_links`).Scan(&n)
	if n != 1 {
		t.Fatalf("any_links has %d rows", n)
	}
}

func TestAnyThatWasOffKeepsItsLinksButStaysOff(t *testing.T) {
	g := newMigRig(t)
	n1, _ := g.linked("Kept", "text", "")
	g.oldSetting("connect.any", map[string]any{"enabled": false})
	g.m.Prepare(context.Background(), g.env)
	e, _ := g.m.load("any")
	if e.State.Enabled {
		t.Fatal("it was turned on though the connection was off")
	}
	if g.link("note", n1) == nil {
		t.Fatal("a link was lost")
	}
}

func TestRemovingAnyAndAddingItBackFindsTheCarriedLinks(t *testing.T) {
	g := newMigRig(t)
	n1, p1 := g.linked("Back again", "text", "")
	g.oldSetting("connect.any", map[string]any{"enabled": true})
	g.oldSetting("connect.any.pairing", map[string]any{"paired": true, "account": "acct-1"})
	g.oldSetting("connect.any.address", map[string]any{"address": "http://" + g.fake.addr(), "manual": true})
	g.m.Prepare(context.Background(), g.env)
	ctx := context.Background()
	keep := true
	if _, err := g.m.remove(ctx, g.env, RemoveParams{ID: "any", KeepLinks: &keep}); err != nil {
		t.Fatal(err)
	}
	// A new session: it stays removed, and the migration does not run again or bring it back.
	g.prepareAgain()
	if _, err := g.m.load("any"); err == nil {
		t.Fatal("a removed plugin came back by itself")
	}
	if g.linkCount() != 1 {
		t.Fatal("removing it lost its links")
	}
	if _, err := g.m.addBack(ctx, g.env, IDParams{ID: "any"}); err != nil {
		t.Fatal(err)
	}
	g.setting("candidates", []string{g.fake.addr()})
	if _, err := g.m.enable(ctx, g.env, IDParams{ID: "any"}); err != nil {
		t.Fatal(err)
	}
	g.pair("")
	// The same page is found through the kept link: sending makes no second page.
	g.setNote(n1, map[string]any{"body": "after adding it back"})
	g.mustMenu("send", "note", n1, nil)
	if len(g.fake.pages(spaceA)) != 1 || g.fake.page(p1).Markdown != "after adding it back" {
		t.Fatal("adding it back did not find the same page")
	}
}
