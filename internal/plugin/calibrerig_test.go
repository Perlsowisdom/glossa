package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/connect"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/library"
	"github.com/Perlsowisdom/glossa/internal/reader"
)

// calRig runs the real built-in Calibre plugin (the shipped bundle) in a real plugin manager over a real library, against a fake content
// server on a free loopback port. The plugin is installed from a copy of its folder whose manifest declares the fake's port and no other,
// so a test can never reach a real Calibre. Nothing here opens a real Calibre library, a real library or the network.
type calRig struct {
	t       *testing.T
	fake    *fakeCalibre
	m       *Manager
	reg     *command.Registry
	env     *command.Env
	keys    *secrets.Memory
	into    string
	dead    int // a port nothing listens on, declared like the fake's
	dialogs []DialogSpec
}

func calibreFolder(t *testing.T, ports ...int) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	for _, name := range []string{"plugin.json", "main.js", "README.md"} {
		b, err := fs.ReadFile(BuiltIn(), "calibre/"+name)
		if err != nil {
			t.Fatal(err)
		}
		if name == "plugin.json" {
			var m map[string]any
			if err := json.Unmarshal(b, &m); err != nil {
				t.Fatal(err)
			}
			var perms []any
			for _, p := range m["permissions"].([]any) {
				if s := p.(string); !strings.HasPrefix(s, "net:loopback:") || s == "net:loopback:ask" {
					perms = append(perms, s)
				}
			}
			for _, p := range ports {
				perms = append(perms, fmt.Sprintf("net:loopback:%d", p))
			}
			m["permissions"] = perms
			b, _ = json.Marshal(m)
		}
		out["calibre/"+name] = &fstest.MapFile{Data: b}
	}
	return out
}

func newCalRig(t *testing.T, fake *fakeCalibre) *calRig {
	t.Helper()
	reg := command.NewRegistry()
	core.Register(reg)
	library.Register(reg)
	reader.Register(reg)
	g := &calRig{t: t, fake: fake, keys: secrets.NewMemory(), reg: reg, into: t.TempDir(), dead: freePort(t)}
	g.env = &command.Env{Store: openStore(t)}
	var ports []int
	ports = append(ports, g.dead)
	if fake != nil {
		var p int
		fmt.Sscan(fake.port(), &p)
		ports = append(ports, p)
	}
	g.m = NewManager(t.TempDir(), g.keys, reg, calibreFolder(t, ports...))
	g.m.BooksInto = g.into
	g.m.Net = NetConfig{Rate: 1000, Burst: 1000}
	g.m.Limits = Limits{Step: 5 * time.Second, Call: 60 * time.Second, DialogWait: 10 * time.Second, MaxPending: 16, MaxCode: MaxCodeBytes}
	t.Cleanup(g.m.Close)
	ctx := context.Background()
	if _, err := g.m.addBack(ctx, g.env, IDParams{ID: "calibre"}); err != nil {
		t.Fatal(err)
	}
	if fake != nil {
		g.setting("address", fake.addr())
	}
	if _, err := g.m.enable(ctx, g.env, IDParams{ID: "calibre"}); err != nil {
		t.Fatal(err)
	}
	return g
}

func (g *calRig) setting(key string, v any) {
	g.t.Helper()
	raw, _ := json.Marshal(v)
	if _, err := g.m.setSetting(context.Background(), g.env, SetSettingParams{ID: "calibre", Key: key, Value: raw}); err != nil {
		g.t.Fatal(err)
	}
}

// call runs a plugin handler the way the interface does, answering its forms with answer (nil closes them).
func (g *calRig) call(handler string, arg map[string]any, answer func(DialogSpec) map[string]any) (notices []string, err error) {
	g.t.Helper()
	ctx := context.Background()
	out, err := g.m.invoke(ctx, g.env, InvokeParams{ID: "calibre", Handler: handler, Arg: arg})
	for err == nil {
		notices = append(notices, out.Notices...)
		if out.Done {
			return notices, nil
		}
		g.dialogs = append(g.dialogs, out.Dialog.Spec)
		var vals json.RawMessage
		if answer != nil {
			if a := answer(out.Dialog.Spec); a != nil {
				vals, _ = json.Marshal(a)
			}
		}
		out, err = g.m.reply(ctx, g.env, ReplyParams{Call: out.Call, Dialog: out.Dialog.ID, Values: vals})
	}
	return notices, err
}

// add is "Add books from Calibre…": it searches for query and picks the format asked for each book whose line has the words.
func (g *calRig) add(query string, pick map[string]string) ([]string, error) {
	g.t.Helper()
	return g.call("menu", map[string]any{"id": "add", "where": "work"}, func(spec DialogSpec) map[string]any {
		out := map[string]any{}
		for _, f := range spec.Fields {
			switch f.Type {
			case "text":
				out[f.ID] = query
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

func (g *calRig) sync(reason connect.SyncReason) (connect.SyncOutcome, error) {
	g.t.Helper()
	return pluginSyncer{g.m, "calibre"}.Sync(context.Background(), g.env, reason)
}

func (g *calRig) resolve(itemID, choice string) error {
	g.t.Helper()
	_, err := g.call("resolve", map[string]any{"kind": "highlight", "itemId": itemID, "choice": choice}, nil)
	return err
}

func (g *calRig) status() string {
	g.t.Helper()
	c, err := g.m.card(context.Background(), g.env, IDParams{ID: "calibre"})
	if err != nil {
		g.t.Fatal(err)
	}
	if c.Problem != "" {
		g.t.Fatal("the card could not be read:", c.Problem)
	}
	var ts []string
	for _, l := range c.Status {
		ts = append(ts, l.Text)
	}
	return strings.Join(ts, " | ")
}

func (g *calRig) run(id string, params any, out any) {
	g.t.Helper()
	raw, _ := json.Marshal(params)
	res, err := g.reg.Run(context.Background(), g.env, id, raw)
	if err != nil {
		g.t.Fatalf("%s: %v", id, err)
	}
	if out != nil {
		b, _ := json.Marshal(res)
		json.Unmarshal(b, out)
	}
}

// bookID is the library book with this title.
func (g *calRig) bookID(title string) string {
	g.t.Helper()
	var l struct {
		Items []struct{ ID, Title string }
	}
	g.run("library.items", map[string]any{}, &l)
	for _, i := range l.Items {
		if i.Title == title {
			return i.ID
		}
	}
	g.t.Fatalf("no book called %q in the library", title)
	return ""
}

func (g *calRig) bookCount() int {
	var l struct{ Items []struct{ ID string } }
	g.run("library.items", map[string]any{}, &l)
	return len(l.Items)
}

func (g *calRig) highlights(book string) []reader.Highlight {
	g.t.Helper()
	var l []reader.Highlight
	g.run("highlight.list", map[string]any{"item_id": book}, &l)
	return l
}

// glossaHighlight finds a highlight on a book by words in its text.
func (g *calRig) glossaHighlight(book, words string) reader.Highlight {
	g.t.Helper()
	for _, h := range g.highlights(book) {
		if strings.Contains(h.Text, words) {
			return h
		}
	}
	g.t.Fatalf("no highlight with %q on the book: %+v", words, g.highlights(book))
	return reader.Highlight{}
}

func (g *calRig) link(kind, id string) *Link {
	g.t.Helper()
	l, err := StoreLinks{Store: g.env.Store}.Get(context.Background(), "device", "calibre", kind, id)
	if err != nil {
		g.t.Fatal(err)
	}
	return l
}

func (g *calRig) linkCount(kind string) int {
	l, _ := StoreLinks{Store: g.env.Store}.List(context.Background(), "device", "calibre", kind)
	return len(l)
}
