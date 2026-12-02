package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/connect"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/library"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// rwRig runs the real built-in Readwise plugin (the shipped bundle) in a real plugin manager over a real library, against a
// fake Readwise on a free loopback port. The plugin keeps asking for readwise.io, as it does for real; the host sends that
// host to the fake, and nothing else, so a test can never reach the real Readwise.

const rwToken = "rw-token-do-not-leak"

// The fake's highlights and books.
type rwHL struct {
	ID                  int
	Text, Note, Updated string
	Loc                 int
	Discard, Deleted    bool
}

type rwBook struct {
	ID                              int
	Title, Author, Category, Source string
	Tags                            []string
	Highlights                      []*rwHL
}

// rwFake serves the part of the Readwise API the plugin uses: GET /api/v2/auth/ and GET /api/v2/export/.
type rwFake struct {
	t        *testing.T
	srv      *httptest.Server
	mu       sync.Mutex
	books    []*rwBook
	pageSize int
	reqs     []string
	auth     []string
	throttle int // answer 429 this many times first
	retry    string
}

func newRWFake(t *testing.T) *rwFake {
	f := &rwFake{t: t, pageSize: 2, retry: "3"}
	f.srv = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *rwFake) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.reqs...)
}

func (f *rwFake) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = append(f.reqs, r.URL.Path+"?"+r.URL.RawQuery)
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	if r.Method != http.MethodGet {
		http.Error(w, "the plugin only reads", http.StatusMethodNotAllowed)
		return
	}
	if r.Header.Get("Authorization") != "Token "+rwToken {
		http.Error(w, `{"detail":"Invalid token."}`, http.StatusUnauthorized)
		return
	}
	if f.throttle > 0 {
		f.throttle--
		w.Header().Set("Retry-After", f.retry)
		http.Error(w, "slow down", http.StatusTooManyRequests)
		return
	}
	switch r.URL.Path {
	case "/api/v2/auth/":
		w.WriteHeader(http.StatusNoContent)
	case "/api/v2/export/":
		f.export(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (f *rwFake) export(w http.ResponseWriter, r *http.Request) {
	after := r.URL.Query().Get("updatedAfter")
	deleted := r.URL.Query().Get("includeDeleted") == "true"
	var out []map[string]any
	for _, b := range f.books {
		var hls []map[string]any
		for _, h := range b.Highlights {
			if after != "" && h.Updated <= after {
				continue
			}
			if h.Deleted && !deleted {
				continue
			}
			hls = append(hls, map[string]any{
				"id": h.ID, "text": h.Text, "note": h.Note, "location": h.Loc, "location_type": "location",
				"highlighted_at": h.Updated, "updated_at": h.Updated, "is_discard": h.Discard, "is_deleted": h.Deleted,
				"readwise_url": fmt.Sprintf("https://readwise.io/open/%d", h.ID), "url": nil,
			})
		}
		if len(hls) == 0 {
			continue
		}
		var tags []map[string]any
		for _, t := range b.Tags {
			tags = append(tags, map[string]any{"id": 1, "name": t})
		}
		out = append(out, map[string]any{
			"user_book_id": b.ID, "title": b.Title, "readable_title": b.Title, "author": b.Author, "category": b.Category,
			"source": b.Source, "readwise_url": fmt.Sprintf("https://readwise.io/bookreview/%d", b.ID), "book_tags": tags,
			"highlights": hls, "is_deleted": false,
		})
	}
	start := 0
	if c := r.URL.Query().Get("pageCursor"); c != "" {
		start, _ = strconv.Atoi(c)
	}
	end := start + f.pageSize
	var next any
	if end < len(out) {
		next = strconv.Itoa(end)
	} else {
		end = len(out)
	}
	if start > end {
		start = end
	}
	json.NewEncoder(w).Encode(map[string]any{"count": len(out), "nextPageCursor": next, "results": out[start:end]})
}

func (f *rwFake) book(id int) *rwBook {
	for _, b := range f.books {
		if b.ID == id {
			return b
		}
	}
	f.t.Fatalf("no fake book %d", id)
	return nil
}

type rwRig struct {
	t     *testing.T
	fake  *rwFake
	m     *Manager
	reg   *command.Registry
	env   *command.Env
	keys  *secrets.Memory
	waits []time.Duration
}

// A time in the far future: a highlight "updated" then is newer than any import the test has made.
const later = "2099-01-01T00:00:00Z"

func rwHighlight(id int, text, updated string) *rwHL {
	return &rwHL{ID: id, Text: text, Updated: updated, Loc: id * 10}
}

// readwiseFolder is the shipped plugin folder; budget, when it is not empty, replaces how long an import may run before it stops.
func readwiseFolder(t *testing.T, budget string) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	for _, name := range []string{"plugin.json", "main.js", "README.md"} {
		b, err := fs.ReadFile(BuiltIn(), "readwise/"+name)
		if err != nil {
			t.Fatal(err)
		}
		if name == "main.js" && budget != "" {
			if !strings.Contains(string(b), "BUDGET_MS = 9e4") {
				t.Fatal("the import's time limit is not where the test expects it")
			}
			b = []byte(strings.Replace(string(b), "BUDGET_MS = 9e4", "BUDGET_MS = "+budget, 1))
		}
		out["readwise/"+name] = &fstest.MapFile{Data: b}
	}
	return out
}

func newRWRig(t *testing.T) *rwRig { return newRWRigWith(t, "") }

func newRWRigWith(t *testing.T, budget string) *rwRig {
	t.Helper()
	g := newRWBare(t, budget)
	ctx := context.Background()
	if _, err := g.m.addBack(ctx, g.env, IDParams{ID: "readwise"}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.enable(ctx, g.env, IDParams{ID: "readwise"}); err != nil {
		t.Fatal(err)
	}
	return g
}

// newRWBare is a library with nothing installed yet, as on the first start after an update.
func newRWBare(t *testing.T, budget string) *rwRig {
	t.Helper()
	reg := command.NewRegistry()
	core.Register(reg)
	library.Register(reg)
	g := &rwRig{t: t, fake: newRWFake(t), keys: secrets.NewMemory(), reg: reg}
	g.env = &command.Env{Store: openStore(t)}
	g.m = NewManager(t.TempDir(), g.keys, reg, readwiseFolder(t, budget))
	g.m.Net = NetConfig{Rate: 1000, Burst: 1000, HostMap: map[string]string{"readwise.io": g.fake.srv.Listener.Addr().String()},
		Sleep: func(ctx context.Context, d time.Duration) error { g.waits = append(g.waits, d); return ctx.Err() }}
	g.m.Limits = Limits{Step: 5 * time.Second, Call: 30 * time.Second, DialogWait: 10 * time.Second, MaxPending: 16, MaxCode: MaxCodeBytes}
	t.Cleanup(g.m.Close)
	return g
}

func (g *rwRig) token(v string) {
	g.t.Helper()
	if _, err := g.m.setSecret(context.Background(), g.env, SecretParams{ID: "readwise", Value: v}); err != nil {
		g.t.Fatal(err)
	}
}

func (g *rwRig) on() { g.token(rwToken) }

func (g *rwRig) button(id string) ([]string, error) {
	g.t.Helper()
	out, err := g.m.invoke(context.Background(), g.env, InvokeParams{ID: "readwise", Handler: "button", Arg: map[string]any{"id": id}})
	if err != nil {
		return nil, err
	}
	return out.Notices, nil
}

// sync is what Import from Readwise now does through the shared runner; again is Import everything again.
func (g *rwRig) sync(reason connect.SyncReason) (connect.SyncOutcome, error) {
	g.t.Helper()
	return pluginSyncer{g.m, "readwise"}.Sync(context.Background(), g.env, reason)
}

func (g *rwRig) mustSync(reason connect.SyncReason) connect.SyncOutcome {
	g.t.Helper()
	o, err := g.sync(reason)
	if err != nil {
		g.t.Fatalf("sync: %v", err)
	}
	return o
}

func (g *rwRig) resolve(noteID, choice string) error {
	g.t.Helper()
	return pluginSyncer{g.m, "readwise"}.Resolve(context.Background(), g.env, connect.Conflict{Kind: "note", ItemID: noteID}, choice)
}

func (g *rwRig) status() []StatusLine {
	g.t.Helper()
	c, err := g.m.card(context.Background(), g.env, IDParams{ID: "readwise"})
	if err != nil {
		g.t.Fatal(err)
	}
	if c.Problem != "" {
		g.t.Fatal("the card could not be read:", c.Problem)
	}
	return c.Status
}

func (g *rwRig) statusText() string {
	var ts []string
	for _, l := range g.status() {
		ts = append(ts, l.Text)
	}
	return strings.Join(ts, " | ")
}

func (g *rwRig) run(id string, params any, out any) {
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

func (g *rwRig) addBook(id, title, author string) {
	g.t.Helper()
	err := g.env.Store.Write(context.Background(), "test", func(tx *store.Tx) error {
		if err := tx.Create("items", store.Row{"id": id, "kind": "monograph", "title": title, "source": "import", "created_at": int64(1), "updated_at": int64(1)}); err != nil {
			return err
		}
		for i, a := range strings.Split(author, ";") {
			pid := fmt.Sprintf("%s-p%d", id, i)
			if err := tx.Create("people", store.Row{"id": pid, "name": a, "sort_name": a}); err != nil {
				return err
			}
			if err := tx.Create("item_people", store.Row{"item_id": id, "person_id": pid, "role": "author", "position": int64(i)}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		g.t.Fatal(err)
	}
}

func (g *rwRig) note(id string) core.Note {
	g.t.Helper()
	var n core.Note
	g.run("note.get", map[string]string{"id": id}, &n)
	return n
}

func (g *rwRig) countNotes() int {
	var n int
	if err := g.env.Store.QueryRow(context.Background(), `SELECT COUNT(*) FROM notes WHERE deleted_at IS NULL`).Scan(&n); err != nil {
		g.t.Fatal(err)
	}
	return n
}

func (g *rwRig) links(kind string) []Link {
	g.t.Helper()
	l, err := StoreLinks{Store: g.env.Store}.List(context.Background(), "library", "readwise", kind)
	if err != nil {
		g.t.Fatal(err)
	}
	return l
}

// noteOf is the note a source was made into.
func (g *rwRig) noteOf(sid string) string {
	g.t.Helper()
	for _, l := range g.links("note") {
		if l.OutsideID == "source:"+sid {
			return l.ItemID
		}
	}
	g.t.Fatalf("source %s has no note", sid)
	return ""
}

// seed makes the usual shelf: one book in the library (matched), three that are not, one article.
func (g *rwRig) seed() {
	g.addBook("lib-mc", "Mere Christianity", "C. S. Lewis")
	g.fake.books = []*rwBook{
		{ID: 1, Title: "Mere Christianity", Author: "Lewis, C.S.", Category: "books", Tags: []string{"Apologetics", "favourite"},
			Highlights: []*rwHL{rwHighlight(11, "Pride is the complete anti-god state of mind.", "2026-02-01T00:00:00Z"), {ID: 12, Text: "Humility is not thinking less of yourself.\nIt is thinking of yourself less.", Note: "so good", Updated: "2026-02-02T00:00:00Z", Loc: 120}}},
		{ID: 2, Title: "The Pilgrim's Progress", Author: "John Bunyan", Category: "books",
			Highlights: []*rwHL{rwHighlight(21, "I saw in my dream.", "2026-02-03T00:00:00Z")}},
		{ID: 3, Title: "Knowing God", Author: "J. I. Packer", Category: "books",
			Highlights: []*rwHL{rwHighlight(31, "To know God is to be known.", "2026-02-04T00:00:00Z"), rwHighlight(32, "Second.", "2026-02-05T00:00:00Z")}},
		{ID: 4, Title: "On the sufficiency of Scripture", Author: "Some Blogger", Category: "articles", Source: "web_clip",
			Highlights: []*rwHL{rwHighlight(41, "Scripture is enough.", "2026-02-06T00:00:00Z")}},
		{ID: 5, Title: "Empty", Author: "Nobody", Category: "books",
			Highlights: []*rwHL{{ID: 51, Text: "thrown away", Updated: "2026-02-07T00:00:00Z", Discard: true}}},
	}
}
