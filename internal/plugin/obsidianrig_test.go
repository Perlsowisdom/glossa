package plugin

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/connect"
	"github.com/Perlsowisdom/glossa/internal/document"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// obRig runs the real built-in Obsidian plugin (the shipped bundle) in a real plugin manager over a real library and a temporary vault
// folder. Nothing here touches a real vault or a real library, and nothing uses the network.

type obRig struct {
	t     *testing.T
	m     *Manager
	reg   *command.Registry
	env   *command.Env
	vault string
}

func obsidianFolder(t *testing.T) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	for _, name := range []string{"plugin.json", "main.js", "README.md"} {
		b, err := fs.ReadFile(BuiltIn(), "obsidian/"+name)
		if err != nil {
			t.Fatal(err)
		}
		out["obsidian/"+name] = &fstest.MapFile{Data: b}
	}
	return out
}

// newObBare is a library with nothing installed yet, as on the first start after an update.
func newObBare(t *testing.T) *obRig {
	t.Helper()
	reg := command.NewRegistry()
	core.Register(reg)
	document.Register(reg)
	g := &obRig{t: t, reg: reg, vault: t.TempDir()}
	g.env = &command.Env{Store: openStore(t)}
	g.m = NewManager(t.TempDir(), secrets.NewMemory(), reg, obsidianFolder(t))
	g.m.Limits = Limits{Step: 5 * time.Second, Call: 60 * time.Second, DialogWait: 10 * time.Second, MaxPending: 16, MaxCode: MaxCodeBytes}
	t.Cleanup(g.m.Close)
	return g
}

// newObRig has the plugin turned on and the vault chosen.
func newObRig(t *testing.T) *obRig {
	t.Helper()
	g := newObBare(t)
	ctx := context.Background()
	if _, err := g.m.addBack(ctx, g.env, IDParams{ID: "obsidian"}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.enable(ctx, g.env, IDParams{ID: "obsidian"}); err != nil {
		t.Fatal(err)
	}
	g.setVault(g.vault)
	return g
}

func (g *obRig) set(key string, v any) {
	g.t.Helper()
	raw, _ := json.Marshal(v)
	if _, err := g.m.setSetting(context.Background(), g.env, SetSettingParams{ID: "obsidian", Key: key, Value: raw}); err != nil {
		g.t.Fatal(err)
	}
}

func (g *obRig) setVault(p string) { g.vault = p; g.set("vault", p) }
func (g *obRig) setSub(s string)   { g.set("subfolder", s) }

// answers is how a test answers a form.
type answers func(DialogSpec) map[string]any

// call runs a plugin handler the way the interface does, answering its forms with a.
func (g *obRig) call(handler string, arg map[string]any, a answers) ([]string, error) {
	g.t.Helper()
	ctx := context.Background()
	out, err := g.m.invoke(ctx, g.env, InvokeParams{ID: "obsidian", Handler: handler, Arg: arg})
	var notices []string
	for err == nil {
		notices = append(notices, out.Notices...)
		if out.Done {
			return notices, nil
		}
		var vals json.RawMessage
		if a != nil {
			if v := a(out.Dialog.Spec); v != nil {
				vals, _ = json.Marshal(v)
			}
		}
		out, err = g.m.reply(ctx, g.env, ReplyParams{Call: out.Call, Dialog: out.Dialog.ID, Values: vals})
	}
	return notices, err
}

func (g *obRig) send(kind, id string, a answers) ([]string, error) {
	return g.call("menu", map[string]any{"id": "send", "where": kind, "itemId": id}, a)
}

func (g *obRig) mustSend(kind, id string) string {
	g.t.Helper()
	n, err := g.send(kind, id, nil)
	if err != nil {
		g.t.Fatalf("send: %v", err)
	}
	return strings.Join(n, " | ")
}

func (g *obRig) button(id string, a answers) []string {
	g.t.Helper()
	n, err := g.call("button", map[string]any{"id": id}, a)
	if err != nil {
		g.t.Fatalf("%s: %v", id, err)
	}
	return n
}

// importFolder is "Import from another folder…" with that folder chosen ("." is the whole vault).
func (g *obRig) importFolder(folder string) {
	g.t.Helper()
	g.button("importOther", func(DialogSpec) map[string]any { return map[string]any{"folder": folder} })
}

func (g *obRig) sync(reason connect.SyncReason) (connect.SyncOutcome, error) {
	g.t.Helper()
	return pluginSyncer{g.m, "obsidian"}.Sync(context.Background(), g.env, reason)
}

func (g *obRig) mustSync(reason connect.SyncReason) connect.SyncOutcome {
	g.t.Helper()
	o, err := g.sync(reason)
	if err != nil {
		g.t.Fatalf("sync: %v", err)
	}
	return o
}

func (g *obRig) resolve(kind, id, choice string) {
	g.t.Helper()
	if err := (pluginSyncer{g.m, "obsidian"}).Resolve(context.Background(), g.env, connect.Conflict{Kind: kind, ItemID: id}, choice); err != nil {
		g.t.Fatal(err)
	}
}

func (g *obRig) statusText() string {
	g.t.Helper()
	c, err := g.m.card(context.Background(), g.env, IDParams{ID: "obsidian"})
	if err != nil || c.Problem != "" {
		g.t.Fatalf("card: %v %s", err, c.Problem)
	}
	var ts []string
	for _, l := range c.Status {
		ts = append(ts, l.Text)
	}
	return strings.Join(ts, " | ")
}

func (g *obRig) labels(where, item string) string {
	g.t.Helper()
	out, err := g.m.menu(context.Background(), g.env, MenuParams{Where: where, ItemID: item})
	if err != nil {
		g.t.Fatal(err)
	}
	var ls []string
	for _, e := range out.Entries {
		ls = append(ls, e.Label)
	}
	return strings.Join(ls, " | ")
}

func (g *obRig) setting(key string) string {
	v, err := StoreSettings{Store: g.env.Store}.Load(context.Background(), "obsidian", "device")
	if err != nil {
		g.t.Fatal(err)
	}
	return string(v[key])
}

func (g *obRig) links() []Link {
	g.t.Helper()
	var out []Link
	for _, k := range []string{"note", "sermon"} {
		l, err := StoreLinks{Store: g.env.Store}.List(context.Background(), "device", "obsidian", k)
		if err != nil {
			g.t.Fatal(err)
		}
		out = append(out, l...)
	}
	return out
}

// Glossa's side ------------------------------------------------------------------------------------------

func (g *obRig) run(id string, params, out any) {
	g.t.Helper()
	raw, _ := json.Marshal(params)
	res, err := g.reg.Run(context.Background(), g.env, id, raw)
	if err != nil {
		g.t.Fatalf("%s: %v", id, err)
	}
	if out != nil {
		b, _ := json.Marshal(res)
		if err := json.Unmarshal(b, out); err != nil {
			g.t.Fatal(err)
		}
	}
}

func (g *obRig) note(title, body, ref string, tags ...string) string {
	g.t.Helper()
	var n struct{ ID string }
	g.run("note.create", map[string]any{"title": title, "body": body, "ref": ref, "tags": tags}, &n)
	return n.ID
}

func (g *obRig) sermon(title, body string, passages ...string) string {
	g.t.Helper()
	var d struct{ ID string }
	g.run("document.create", map[string]any{"title": title, "body": body, "passages": passages}, &d)
	return d.ID
}

func (g *obRig) getNote(id string) core.Note {
	g.t.Helper()
	var n core.Note
	g.run("note.get", map[string]string{"id": id}, &n)
	return n
}

func (g *obRig) setNote(id string, params map[string]any) {
	g.t.Helper()
	params["id"] = id
	g.run("note.update", params, nil)
}

func (g *obRig) notes() []core.Note {
	g.t.Helper()
	var ns []core.Note
	g.run("note.list", map[string]any{"limit": 5000}, &ns)
	return ns
}

func (g *obRig) findNote(title string) *core.Note {
	for _, n := range g.notes() {
		if n.Title == title {
			n := n
			return &n
		}
	}
	return nil
}

// The vault --------------------------------------------------------------------------------------------------

func (g *obRig) file(rel string) string {
	g.t.Helper()
	b, err := os.ReadFile(filepath.Join(g.vault, filepath.FromSlash(rel)))
	if err != nil {
		g.t.Fatal(err)
	}
	return string(b)
}

func (g *obRig) put(rel, text string) {
	g.t.Helper()
	p := filepath.Join(g.vault, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		g.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		g.t.Fatal(err)
	}
}

func (g *obRig) has(rel string) bool {
	_, err := os.Stat(filepath.Join(g.vault, filepath.FromSlash(rel)))
	return err == nil
}

func (g *obRig) names(dir string) []string {
	es, _ := os.ReadDir(filepath.Join(g.vault, filepath.FromSlash(dir)))
	var out []string
	for _, e := range es {
		out = append(out, e.Name())
	}
	return out
}

// lastImport and lastExport are what the card remembers of the last run, as numbers.
func (g *obRig) lastImport() (created, updated, unchanged int) {
	g.t.Helper()
	var l struct{ Created, Updated, Unchanged int }
	if err := json.Unmarshal([]byte(g.setting("lastImport")), &l); err != nil {
		g.t.Fatalf("no last import: %v", err)
	}
	return l.Created, l.Updated, l.Unchanged
}

func (g *obRig) report() string {
	var lines []string
	json.Unmarshal([]byte(g.setting("report")), &lines)
	return strings.Join(lines, " | ")
}

var _ = store.Row{}
