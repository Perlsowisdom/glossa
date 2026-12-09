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
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/library"
	"github.com/Perlsowisdom/glossa/internal/reader"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// bfRig runs the real built-in BookFusion plugin (the shipped bundle) in a real plugin manager over a real library and the real reader,
// against a fake BookFusion on a free loopback port. The plugin asks for www.bookfusion.com as it does for real; the host sends that
// one name to the fake and nothing else, so a test can never reach the real BookFusion.
type bfRig struct {
	t       *testing.T
	fake    *fakeBF
	m       *Manager
	reg     *command.Registry
	env     *command.Env
	keys    *secrets.Memory
	into    string
	dialogs []DialogSpec
	now     time.Time
	timers  []*fakeTimer
}

// bookfusionFolder is the shipped plugin. gap, when set, replaces the once-a-minute rule (a number of milliseconds as the built file
// writes it), so a test does not wait a minute.
func bookfusionFolder(t *testing.T, gap string) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	for _, name := range []string{"plugin.json", "main.js", "README.md"} {
		b, err := fs.ReadFile(BuiltIn(), "bookfusion/"+name)
		if err != nil {
			t.Fatal(err)
		}
		if name == "main.js" && gap != "" {
			if !strings.Contains(string(b), "MIN_GAP_MS = 6e4") {
				t.Fatal("the built plugin has no once-a-minute rule to change")
			}
			b = []byte(strings.Replace(string(b), "MIN_GAP_MS = 6e4", "MIN_GAP_MS = "+gap, 1))
		}
		out["bookfusion/"+name] = &fstest.MapFile{Data: b}
	}
	return out
}

// newBFRig installs and turns on the plugin. The once-a-minute rule is off (0) unless gap says otherwise.
func newBFRig(t *testing.T, fake *fakeBF, gap ...string) *bfRig {
	t.Helper()
	g := "0"
	if len(gap) > 0 {
		g = gap[0]
	}
	reg := command.NewRegistry()
	core.Register(reg)
	library.Register(reg)
	reader.Register(reg)
	r := &bfRig{t: t, fake: fake, keys: secrets.NewMemory(), reg: reg, into: t.TempDir(), now: time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC)}
	r.env = &command.Env{Store: openStore(t)}
	r.m = NewManager(t.TempDir(), r.keys, reg, bookfusionFolder(t, g))
	r.m.BooksInto = r.into
	r.m.Net = NetConfig{Rate: 1000, Burst: 1000, HostMap: map[string]string{"www.bookfusion.com": fake.addr()}}
	r.m.Limits = Limits{Step: 5 * time.Second, Call: 60 * time.Second, DialogWait: 10 * time.Second, MaxPending: 16, MaxCode: MaxCodeBytes}
	r.m.watchReading(reg)
	r.m.reading.now = func() time.Time { return r.now }
	r.m.reading.after = func(d time.Duration, f func()) func() {
		ft := &fakeTimer{at: r.now.Add(d), f: f}
		r.timers = append(r.timers, ft)
		return func() { ft.stopped = true }
	}
	t.Cleanup(r.m.Close)
	ctx := context.Background()
	if _, err := r.m.addBack(ctx, r.env, IDParams{ID: "bookfusion"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.m.enable(ctx, r.env, IDParams{ID: "bookfusion"}); err != nil {
		t.Fatal(err)
	}
	return r
}

func (g *bfRig) setting(key string, v any) {
	g.t.Helper()
	raw, _ := json.Marshal(v)
	if _, err := g.m.setSetting(context.Background(), g.env, SetSettingParams{ID: "bookfusion", Key: key, Value: raw}); err != nil {
		g.t.Fatal(err)
	}
}

// call runs a plugin handler the way the interface does, answering its forms with answer (nil closes them).
func (g *bfRig) call(handler string, arg map[string]any, answer func(DialogSpec) map[string]any) (notices []string, err error) {
	g.t.Helper()
	ctx := context.Background()
	out, err := g.m.invoke(ctx, g.env, InvokeParams{ID: "bookfusion", Handler: handler, Arg: arg})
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

// signIn presses "Sign in to BookFusion" and answers "Check" every time the dialog comes back.
func (g *bfRig) signIn() ([]string, error) {
	g.t.Helper()
	return g.call("button", map[string]any{"id": "signin"}, func(DialogSpec) map[string]any { return map[string]any{"typed": true} })
}

// on signs in with the token the fake accepts, without the dialog.
func (g *bfRig) on() {
	g.t.Helper()
	if _, err := g.m.setSecret(context.Background(), g.env, SecretParams{ID: "bookfusion", Value: bfToken}); err != nil {
		g.t.Fatal(err)
	}
}

func (g *bfRig) sync(reason connect.SyncReason) (connect.SyncOutcome, error) {
	g.t.Helper()
	return pluginSyncer{g.m, "bookfusion"}.Sync(context.Background(), g.env, reason)
}

func (g *bfRig) mustSync() connect.SyncOutcome {
	g.t.Helper()
	o, err := g.sync(connect.SyncNow)
	if err != nil {
		g.t.Fatalf("sync: %v", err)
	}
	return o
}

func (g *bfRig) card() CardOut {
	g.t.Helper()
	c, err := g.m.card(context.Background(), g.env, IDParams{ID: "bookfusion"})
	if err != nil {
		g.t.Fatal(err)
	}
	return c
}

// status is the card's lines, joined.
func (g *bfRig) status() string {
	g.t.Helper()
	c := g.card()
	if c.Problem != "" {
		g.t.Fatal("the card could not be read:", c.Problem)
	}
	var ts []string
	for _, l := range c.Status {
		ts = append(ts, l.Text)
	}
	return strings.Join(ts, " | ")
}

func (g *bfRig) run(id string, params any, out any) {
	g.t.Helper()
	raw, _ := json.Marshal(params)
	res, err := g.reg.Run(context.Background(), g.env, id, raw)
	if err != nil {
		g.t.Fatalf("%s: %v", id, err)
	}
	g.m.rwg.Wait()
	if out != nil {
		b, _ := json.Marshal(res)
		json.Unmarshal(b, out)
	}
}

// libraryBook puts an EPUB in the library the usual way, as a book the plugin knows nothing about.
func (g *bfRig) libraryBook(name string, data []byte) string {
	g.t.Helper()
	dir := g.t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
		g.t.Fatal(err)
	}
	var f library.Folder
	g.run("library.add_folder", map[string]any{"path": dir}, &f)
	g.run("library.scan", map[string]any{"folder_id": f.ID}, nil)
	return g.bookID(strings.TrimSuffix(name, filepath.Ext(name)))
}

func (g *bfRig) bookID(title string) string {
	g.t.Helper()
	var l struct{ Items []struct{ ID, Title string } }
	g.run("library.items", map[string]any{}, &l)
	for _, i := range l.Items {
		if i.Title == title {
			return i.ID
		}
	}
	g.t.Fatalf("no book called %q in the library: %+v", title, l.Items)
	return ""
}

func (g *bfRig) bookCount() int {
	var l struct{ Items []struct{ ID string } }
	g.run("library.items", map[string]any{}, &l)
	return len(l.Items)
}

func (g *bfRig) highlights(book string) []reader.Highlight {
	g.t.Helper()
	var l []reader.Highlight
	g.run("highlight.list", map[string]any{"item_id": book}, &l)
	return l
}

func (g *bfRig) glossaHighlight(book, words string) reader.Highlight {
	g.t.Helper()
	for _, h := range g.highlights(book) {
		if strings.Contains(h.Text, words) {
			return h
		}
	}
	g.t.Fatalf("no highlight with %q on the book: %+v", words, g.highlights(book))
	return reader.Highlight{}
}

func (g *bfRig) link(kind, id string) *Link {
	g.t.Helper()
	l, err := StoreLinks{Store: g.env.Store}.Get(context.Background(), "device", "bookfusion", kind, id)
	if err != nil {
		g.t.Fatal(err)
	}
	return l
}

func (g *bfRig) linkCount(kind string) int {
	l, _ := StoreLinks{Store: g.env.Store}.List(context.Background(), "device", "bookfusion", kind)
	return len(l)
}

// readSession records reading as the reader would have: a session of this many seconds ending now.
func (g *bfRig) readSession(book, id string, seconds int) {
	g.t.Helper()
	end := time.Now().UnixMilli()
	if err := g.env.Store.PutReadingSession(context.Background(), store.ReadingSession{ID: id, ItemID: book, StartedAt: end - int64(seconds)*1000, EndedAt: end, Seconds: seconds}); err != nil {
		g.t.Fatal(err)
	}
}

// advance moves the clock of the once-a-minute delivery of readingChanged and runs what was waiting for it.
func (g *bfRig) advance(d time.Duration) {
	g.now = g.now.Add(d)
	for _, ft := range g.timers {
		if !ft.stopped && !ft.at.After(g.now) {
			ft.stopped = true
			ft.f()
		}
	}
	g.m.rwg.Wait()
}
