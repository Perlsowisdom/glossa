package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Perlsowisdom/glossa/internal/cite"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/library"
	"github.com/Perlsowisdom/glossa/internal/store"
)

// The Zotero plugin (the shipped bundle) in a real plugin manager over a real library, against fake Zotero servers on free
// loopback ports: one that stands for the app on this computer (the plugin's port 23119 is sent to it) and one for zotero.org
// (api.zotero.org is sent to it). Nothing here reaches the real Zotero or the real network. These are the behaviour tests of the
// Go connection (internal/connect/zotero), asked of the plugin.

const (
	zKeyA      = "AAAAAAAA"
	zKeyB      = "BBBBBBBB"
	zKeyC      = "CCCCCCCC"
	zSecretKey = "web-key-do-not-leak"
)

func zCSL(id, title, family string, year int) string {
	return fmt.Sprintf(`{"id":%q,"type":"book","title":%q,"author":[{"family":%q,"given":"D."}],"issued":{"date-parts":[[%d]]},"volume":3}`, id, title, family, year)
}

type zReq struct {
	method, path, query string
	header              http.Header
}

// zFake serves the part of Zotero's API Glossa uses, and records what it was asked.
type zFake struct {
	t       *testing.T
	srv     *httptest.Server
	mu      sync.Mutex
	reqs    []zReq
	version int
	// behaviour
	status      int               // when set, every request gets this status
	headers     map[string]string // added to every response
	items       []string          // CSL-JSON items, in order
	rateLimited int               // this many requests get 429 first
	noTotal     bool              // answer with a Link header and no Total-Results, as a server that does not count does
	local       bool
}

func newZFake(t *testing.T, local bool) *zFake {
	f := &zFake{t: t, local: local, version: 100, items: []string{
		zCSL("http://zotero.org/users/local/xyz/items/"+zKeyA, "Romans", "Moo", 1996),
		zCSL("123/"+zKeyB, "Galatians", "Longenecker", 1990),
		zCSL("123/"+zKeyC, "Ephesians", "Hoehner", 2002),
	}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.handle))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *zFake) addr() string { return f.srv.Listener.Addr().String() }

func (f *zFake) all() []zReq {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]zReq(nil), f.reqs...)
}

func (f *zFake) last() zReq {
	r := f.all()
	if len(r) == 0 {
		f.t.Fatal("the fake was not asked anything")
	}
	return r[len(r)-1]
}

func (f *zFake) count() int { return len(f.all()) }

func (f *zFake) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.reqs = append(f.reqs, zReq{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Clone()})
	limited := f.rateLimited > 0
	if limited {
		f.rateLimited--
	}
	version, status, headers, items, noTotal := f.version, f.status, f.headers, append([]string(nil), f.items...), f.noTotal
	f.mu.Unlock()
	for k, v := range headers {
		w.Header().Set(k, v)
	}
	if limited {
		w.Header().Set("Retry-After", "3")
		w.WriteHeader(http.StatusTooManyRequests)
		return
	}
	if status != 0 {
		w.WriteHeader(status)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/keys/") {
		if strings.TrimPrefix(r.URL.Path, "/keys/") != zSecretKey {
			http.NotFound(w, r)
			return
		}
		fmt.Fprint(w, `{"key":"x","userID":4242,"username":"someone","access":{"user":{"library":true}}}`)
		return
	}
	prefix := "/users/4242"
	if f.local {
		prefix = "/api/users/0"
	}
	if !strings.HasPrefix(r.URL.Path, prefix) {
		http.NotFound(w, r)
		return
	}
	if r.Header.Get("Zotero-API-Version") != "3" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if !f.local && r.Header.Get("Zotero-API-Key") != zSecretKey {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	w.Header().Set("Last-Modified-Version", fmt.Sprint(version))
	if v := r.Header.Get("If-Modified-Since-Version"); v != "" && v == fmt.Sprint(version) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	rest := strings.TrimPrefix(r.URL.Path, prefix)
	q := r.URL.Query()
	switch {
	case rest == "/collections":
		w.Header().Set("Total-Results", "2")
		fmt.Fprint(w, `[{"key":"COLLAAAA","data":{"name":"Paul","parentCollection":false},"meta":{"numItems":2}},
			{"key":"COLLBBBB","data":{"name":"Romans","parentCollection":"COLLAAAA"},"meta":{"numItems":1}}]`)
	case strings.HasPrefix(rest, "/items/") && rest != "/items/top":
		key := strings.TrimPrefix(rest, "/items/")
		for _, it := range items {
			if strings.HasSuffix(strings.Split(it, `"`)[3], key) {
				fmt.Fprintf(w, `{"items":[%s]}`, it)
				return
			}
		}
		http.NotFound(w, r)
	default: // /items, /items/top, /collections/K/items/top
		if q.Get("format") != "csljson" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var list []string
		for _, it := range items {
			if qq := q.Get("q"); qq != "" && !strings.Contains(strings.ToLower(it), strings.ToLower(qq)) {
				continue
			}
			if ks := q.Get("itemKey"); ks != "" {
				ok := false
				for _, k := range strings.Split(ks, ",") {
					ok = ok || strings.Contains(it, k)
				}
				if !ok {
					continue
				}
			}
			list = append(list, it)
		}
		start, limit := zAtoi(q.Get("start")), zAtoi(q.Get("limit"))
		if start > len(list) {
			start = len(list)
		}
		end := min(start+limit, len(list))
		if noTotal {
			if end < len(list) {
				w.Header().Set("Link", `<http://x/next>; rel="next"`)
			}
			fmt.Fprintf(w, `[%s]`, strings.Join(list[start:end], ","))
			return
		}
		w.Header().Set("Total-Results", fmt.Sprint(len(list)))
		fmt.Fprintf(w, `{"items":[%s]}`, strings.Join(list[start:end], ","))
	}
}

func zAtoi(s string) int {
	var n int
	fmt.Sscan(s, &n)
	return n
}

type zRig struct {
	t     *testing.T
	local *zFake
	web   *zFake
	m     *Manager
	reg   *command.Registry
	env   *command.Env
	keys  *secrets.Memory
	rs    *cite.Resolver
	waits []time.Duration
	now   time.Time
}

func newZRig(t *testing.T) *zRig {
	t.Helper()
	g := newZBare(t)
	ctx := context.Background()
	if _, err := g.m.addBack(ctx, g.env, IDParams{ID: "zotero"}); err != nil {
		t.Fatal(err)
	}
	return g
}

// newZBare is a library with nothing installed yet, as on the first start after an update.
func newZBare(t *testing.T) *zRig {
	t.Helper()
	reg := command.NewRegistry()
	core.Register(reg)
	library.Register(reg)
	g := &zRig{t: t, local: newZFake(t, true), web: newZFake(t, false), keys: secrets.NewMemory(), reg: reg, now: time.Unix(1000, 0)}
	g.env = &command.Env{Store: openStore(t)}
	g.m = NewManager(t.TempDir(), g.keys, reg, BuiltIn())
	g.m.Net = NetConfig{Rate: 1000, Burst: 1000,
		HostMap: map[string]string{"localhost:23119": g.local.addr(), "api.zotero.org": g.web.addr()},
		Sleep: func(_ context.Context, d time.Duration) error {
			g.waits = append(g.waits, d)
			g.now = g.now.Add(d)
			return nil
		},
		Now: func() time.Time { return g.now }}
	g.m.Limits = Limits{Step: 5 * time.Second, Call: 30 * time.Second, DialogWait: 10 * time.Second, MaxPending: 16, MaxCode: MaxCodeBytes}
	t.Cleanup(g.m.Close)
	cite.SetProviders(reg, g.m.CiteProviders)
	g.rs = cite.NewResolver(reg, t.TempDir())
	return g
}

func (g *zRig) on() {
	g.t.Helper()
	if _, err := g.m.enable(context.Background(), g.env, IDParams{ID: "zotero"}); err != nil {
		g.t.Fatal(err)
	}
}

func (g *zRig) off() {
	g.t.Helper()
	if _, err := g.m.disable(context.Background(), g.env, IDParams{ID: "zotero"}); err != nil {
		g.t.Fatal(err)
	}
}

func (g *zRig) setKey(v string) {
	g.t.Helper()
	if _, err := g.m.setSecret(context.Background(), g.env, SecretParams{ID: "zotero", Value: v}); err != nil {
		g.t.Fatal(err)
	}
}

// ask puts one question to the plugin and returns its answer as the plugin gave it (before the core checks it).
func (g *zRig) ask(call any) (json.RawMessage, error) {
	g.t.Helper()
	ps := g.m.CiteProviders(context.Background(), g.env)
	if len(ps) != 1 {
		g.t.Fatalf("%d plugins offer sources", len(ps))
	}
	return ps[0].Call(context.Background(), g.env, call)
}

type zItems struct {
	Items []struct {
		Key string
		CSL map[string]any
	}
	Total     int
	NextStart int
	Version   int
	Via       string
}

func (g *zRig) items(call map[string]any) (zItems, error) {
	g.t.Helper()
	call["op"] = "items"
	raw, err := g.ask(call)
	var out zItems
	if err == nil {
		err = json.Unmarshal(raw, &out)
	}
	return out, err
}

func (g *zRig) button() string {
	g.t.Helper()
	out, err := g.m.invoke(context.Background(), g.env, InvokeParams{ID: "zotero", Handler: "button", Arg: map[string]any{"id": "test"}})
	if err != nil {
		g.t.Fatal(err)
	}
	return out.Notices[len(out.Notices)-1]
}

func (g *zRig) status() []StatusLine {
	g.t.Helper()
	c, err := g.m.card(context.Background(), g.env, IDParams{ID: "zotero"})
	if err != nil || c.Problem != "" {
		g.t.Fatal("the card could not be read:", err, c.Problem)
	}
	return c.Status
}

func (g *zRig) statusText() string {
	var ts []string
	for _, l := range g.status() {
		ts = append(ts, l.Text)
	}
	return strings.Join(ts, " | ")
}

func (g *zRig) kept() []string {
	var out []string
	rows, err := g.env.Store.Query(context.Background(), `SELECT id FROM cite_items WHERE connection = 'zotero' ORDER BY id`)
	if err != nil {
		g.t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		rows.Scan(&id)
		out = append(out, id)
	}
	return out
}

func zErrText(err error) string {
	var ce *command.Error
	if err != nil && errors.As(err, &ce) {
		return ce.Message
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// Reading the library ----------------------------------------------------------------------------

func TestZoteroPagingAndQueriesOnTheApp(t *testing.T) {
	g := newZRig(t)
	g.on()
	p, err := g.items(map[string]any{"limit": 2})
	if err != nil || len(p.Items) != 2 || p.Total != 3 || p.NextStart != 2 || p.Version != 100 || p.Via != "the Zotero app on this computer" {
		t.Fatalf("%+v %v", p, err)
	}
	if p.Items[0].Key != zKeyA || p.Items[0].CSL["id"] != "zotero:"+zKeyA {
		t.Errorf("mapped id %+v", p.Items[0])
	}
	if r := g.local.last(); r.header.Get("Zotero-API-Key") != "" || r.path != "/api/users/0/items/top" || r.method != "GET" {
		t.Errorf("local request: %s key=%q", r.path, r.header.Get("Zotero-API-Key"))
	}
	p, err = g.items(map[string]any{"limit": 2, "start": 2})
	if err != nil || len(p.Items) != 1 || p.NextStart != 0 {
		t.Fatalf("last page %+v %v", p, err)
	}
	p, err = g.items(map[string]any{"query": "galat", "limit": 500})
	if err != nil || len(p.Items) != 1 || p.Items[0].Key != zKeyB {
		t.Fatalf("search %+v %v", p, err)
	}
	if q := g.local.last().query; !strings.Contains(q, "q=galat") || !strings.Contains(q, "limit=100") {
		t.Errorf("query %v", q)
	}
	if _, err = g.items(map[string]any{"collection": "COLLAAAA", "limit": 10}); err != nil || g.local.last().path != "/api/users/0/collections/COLLAAAA/items/top" {
		t.Errorf("collection path %s %v", g.local.last().path, err)
	}
	if _, err = g.items(map[string]any{"collection": "a/b", "limit": 10}); err == nil {
		t.Error("a collection that is not a Zotero key was asked for")
	}
	raw, err := g.ask(map[string]any{"op": "item", "key": zKeyC})
	var it struct {
		CSL     map[string]any
		Version int
	}
	if json.Unmarshal(raw, &it); err != nil || it.CSL["title"] != "Ephesians" || it.Version != 100 {
		t.Fatalf("%s %v", raw, err)
	}
	if _, err := g.ask(map[string]any{"op": "item", "key": "ZZZZZZZZ"}); err != cite.ErrNotFound {
		t.Errorf("missing item: %v", err)
	}
	if _, err := g.ask(map[string]any{"op": "item", "key": "../etc"}); err != cite.ErrNotFound {
		t.Errorf("bad key: %v", err)
	}
	if g.web.count() != 0 {
		t.Error("the web must not be used when the app answers")
	}
}

func TestZoteroPagesByLinkWhenTheServerGivesNoTotal(t *testing.T) {
	g := newZRig(t)
	g.on()
	g.local.noTotal = true
	p, err := g.items(map[string]any{"limit": 1})
	if err != nil || len(p.Items) != 1 || p.Total != -1 && p.Total != 0 || p.NextStart != 1 {
		t.Errorf("%+v %v", p, err)
	}
	p, err = g.items(map[string]any{"limit": 3})
	if err != nil || len(p.Items) != 3 || p.NextStart != 0 {
		t.Errorf("last page %+v %v", p, err)
	}
}

func TestZoteroCollections(t *testing.T) {
	g := newZRig(t)
	g.on()
	raw, err := g.ask(map[string]any{"op": "collections"})
	var cols struct {
		Collections []struct {
			Key, Name, Parent string
			Items             int
		}
	}
	if json.Unmarshal(raw, &cols); err != nil || len(cols.Collections) != 2 || cols.Collections[0].Parent != "" || cols.Collections[1].Parent != "COLLAAAA" || cols.Collections[1].Name != "Romans" || cols.Collections[0].Items != 2 {
		t.Fatalf("%s %v", raw, err)
	}
}

func TestZoteroAppOffAndNotRunningSayWhatToDo(t *testing.T) {
	g := newZRig(t)
	g.on()
	g.local.status = http.StatusForbidden
	_, err := g.items(map[string]any{"limit": 1})
	if text := zErrText(err); !strings.Contains(text, "Advanced") || !strings.Contains(text, "not letting other programs in") {
		t.Fatalf("403: %v", err)
	}
	g.local.srv.Close()
	_, err = g.items(map[string]any{"limit": 1})
	if text := zErrText(err); !strings.Contains(text, "Zotero is not running") {
		t.Fatalf("closed: %v", err)
	}
	if g.web.count() != 0 {
		t.Error("no key, so zotero.org must not be asked")
	}
}

// What the plugin does when zotero.org says to wait: the host waits out Retry-After and Backoff for it (waitOnLimit).
func TestZoteroBackoffAndRetryAfter(t *testing.T) {
	g := newZRig(t)
	g.on()
	g.local.srv.Close()
	g.setKey(zSecretKey)
	g.web.headers = map[string]string{"Backoff": "7"}
	for i := 0; i < 2; i++ {
		if _, err := g.items(map[string]any{"limit": 1}); err != nil {
			t.Fatal(err)
		}
	}
	if len(g.waits) != 1 || g.waits[0] != 7*time.Second {
		t.Fatalf("the second request must wait out Backoff: %v", g.waits)
	}

	// 429 with Retry-After: wait that long, then it works.
	g.web.headers = nil
	g.now = g.now.Add(time.Hour)
	g.waits = nil
	g.web.rateLimited = 1
	if _, err := g.items(map[string]any{"limit": 1}); err != nil {
		t.Fatal(err)
	}
	if len(g.waits) != 1 || g.waits[0] != 3*time.Second {
		t.Errorf("Retry-After: %v", g.waits)
	}

	// Still limited after the retries: give up with a plain sentence.
	g.waits = nil
	g.web.rateLimited = 100
	_, err := g.items(map[string]any{"limit": 1})
	if text := zErrText(err); !strings.Contains(text, "asked Glossa to slow down") || len(g.waits) != 3 {
		t.Errorf("gave up: %v waits=%v", err, g.waits)
	}

	// A long Backoff is not waited out, and nothing is sent; the person is told to try later.
	g.waits = nil
	g.web.rateLimited = 0
	g.web.headers = map[string]string{"Backoff": "600"}
	g.items(map[string]any{"limit": 1})
	n := g.web.count()
	_, err = g.items(map[string]any{"limit": 1})
	if text := zErrText(err); !strings.Contains(text, "slow down") || len(g.waits) != 0 || g.web.count() != n {
		t.Errorf("long backoff: %v waits=%v sent=%d", err, g.waits, g.web.count()-n)
	}
}

func TestZoteroAskingOnlyWhetherSomethingChanged(t *testing.T) {
	g := newZRig(t)
	g.on()
	raw, err := g.ask(map[string]any{"op": "changed", "keys": []string{zKeyA}, "since": 100})
	var res struct {
		NotModified bool
		Version     int
		Items       []struct{ Key string }
	}
	if json.Unmarshal(raw, &res); err != nil || !res.NotModified || res.Version != 100 || len(res.Items) != 0 {
		t.Fatalf("%s %v", raw, err)
	}
	if g.local.last().header.Get("If-Modified-Since-Version") != "100" || !strings.Contains(g.local.last().query, "itemKey="+zKeyA) {
		t.Error("the version was not sent")
	}
	res.NotModified = false
	raw, err = g.ask(map[string]any{"op": "changed", "keys": []string{zKeyA}, "since": 90})
	if json.Unmarshal(raw, &res); err != nil || res.NotModified || len(res.Items) != 1 || res.Items[0].Key != zKeyA {
		t.Fatalf("%s %v", raw, err)
	}
}

// Zotero.org with a key ---------------------------------------------------------------------------

func TestZoteroFallsBackToTheWebWithAKey(t *testing.T) {
	g := newZRig(t)
	g.on()
	g.local.status = http.StatusForbidden
	_, err := g.items(map[string]any{"limit": 50})
	if text := zErrText(err); !strings.Contains(text, "Advanced") || g.web.count() != 0 {
		t.Fatalf("without a key: %v (web asked %d times)", err, g.web.count())
	}

	g.setKey(zSecretKey)
	p, err := g.items(map[string]any{"limit": 50})
	if err != nil || p.Via != "zotero.org" || len(p.Items) != 3 {
		t.Fatalf("%+v %v", p, err)
	}
	r := g.web.last()
	if r.path != "/users/4242/items/top" || r.header.Get("Zotero-API-Key") != zSecretKey || r.header.Get("Zotero-API-Version") != "3" {
		t.Errorf("web request: %s %v", r.path, r.header)
	}
	n := g.web.count()
	g.ask(map[string]any{"op": "collections"})
	for _, r := range g.web.all()[n:] {
		if strings.HasPrefix(r.path, "/keys/") {
			t.Error("the key must be looked up once")
		}
	}
	if got := g.button(); !strings.Contains(got, "zotero.org") || !strings.Contains(got, "not available") {
		t.Errorf("the check said %q", got)
	}
}

func TestZoteroNotRunningAndABadKey(t *testing.T) {
	g := newZRig(t)
	g.on()
	g.local.srv.Close()
	if got := g.button(); !strings.Contains(got, "not running") {
		t.Fatalf("%q", got)
	}
	g.setKey("wrong-key")
	_, err := g.items(map[string]any{"limit": 1})
	if text := zErrText(err); !strings.Contains(text, "did not accept this key") || strings.Contains(fmt.Sprint(err), "wrong-key") {
		t.Errorf("%v", err)
	}
	g.web.srv.Close()
	g.setKey(zSecretKey)
	_, err = g.items(map[string]any{"limit": 1})
	if err == nil || strings.Contains(err.Error(), zSecretKey) {
		t.Errorf("web unreachable must fail without the key: %v", err)
	}
}

func TestZoteroTheCheckOnTheApp(t *testing.T) {
	g := newZRig(t)
	g.on()
	if got := g.button(); got != "Connected to Zotero." {
		t.Fatalf("%q", got)
	}
	if got := g.statusText(); got != "Connected to Zotero. | No Zotero key saved." {
		t.Errorf("%q", got)
	}
	g.setKey(zSecretKey)
	if got := g.statusText(); !strings.Contains(got, "A Zotero key is saved on this computer.") {
		t.Errorf("%q", got)
	}
}

func TestZoteroNeverShowsTheKey(t *testing.T) {
	g := newZRig(t)
	g.on()
	g.setKey(zSecretKey)
	g.local.status = http.StatusForbidden
	var all strings.Builder
	_, err := g.items(map[string]any{"limit": 1})
	fmt.Fprint(&all, err, g.button(), g.statusText())
	c, _ := g.m.card(context.Background(), g.env, IDParams{ID: "zotero"})
	b, _ := json.Marshal(c)
	all.Write(b)
	for _, s := range g.rs.Search(context.Background(), g.env, "", 10).Notes {
		all.WriteString(s)
	}
	g.web.srv.Close()
	_, err = g.items(map[string]any{"limit": 1})
	fmt.Fprint(&all, err, g.button())
	if strings.Contains(all.String(), zSecretKey) {
		t.Error("the key appeared in something Glossa shows")
	}
}

// Through the citation engine -----------------------------------------------------------------------

func TestZoteroOffSendsNothing(t *testing.T) {
	g := newZRig(t)
	ctx := context.Background()
	if ps := g.m.CiteProviders(ctx, g.env); len(ps) != 0 {
		t.Fatal("the plugin offers sources while it is off")
	}
	if s := g.rs.Search(ctx, g.env, "romans", 10); len(s.Sources) != 0 || len(s.Notes) != 0 {
		t.Errorf("%+v", s)
	}
	if err := g.rs.Keep(ctx, g.env, "zotero:"+zKeyA); zErrText(err) == "" || !strings.Contains(zErrText(err), "turned off") {
		t.Errorf("keep while off and not kept: %v", err)
	}
	if _, err := g.rs.Refresh(ctx, g.env); err == nil {
		t.Error("refresh while off")
	}
	if _, gone := g.rs.Describe(ctx, g.env, "zotero:"+zKeyA); gone == "" {
		t.Error("an item that was not kept was found while Zotero is off")
	}
	if g.local.count()+g.web.count() != 0 {
		t.Error("a request was sent while the plugin was off")
	}
}

func TestZoteroBrowseThroughThePicker(t *testing.T) {
	g := newZRig(t)
	g.on()
	ctx := context.Background()
	s := g.rs.Search(ctx, g.env, "", 2)
	if len(s.Sources) != 2 || s.Sources[0].Title != "Romans" || s.Sources[0].Detail != "Moo · 1996" || s.Sources[0].Key != "zotero:"+zKeyA || s.Sources[0].Kind != cite.KindZotero || s.Sources[0].Kept {
		t.Errorf("%+v", s)
	}
	s = g.rs.Search(ctx, g.env, "ephes", 30)
	if len(s.Sources) != 1 || s.Sources[0].Key != "zotero:"+zKeyC || len(s.Notes) != 0 {
		t.Errorf("%+v", s)
	}
	g.local.srv.Close()
	s = g.rs.Search(ctx, g.env, "", 30)
	if len(s.Sources) != 0 || len(s.Notes) != 1 || !strings.Contains(s.Notes[0], "Zotero is not running") {
		t.Errorf("a plugin that cannot be reached says so in plain words: %+v", s)
	}
}

func TestZoteroKeepsACopyForOffline(t *testing.T) {
	g := newZRig(t)
	g.on()
	ctx := context.Background()
	if err := g.rs.Keep(ctx, g.env, "zotero:"+zKeyA); err != nil {
		t.Fatal(err)
	}
	if k := g.kept(); !reflect.DeepEqual(k, []string{"zotero:" + zKeyA}) {
		t.Fatalf("%v", k)
	}
	var version int
	var title string
	g.env.Store.QueryRow(ctx, `SELECT library_version, title FROM cite_items`).Scan(&version, &title)
	if version != 100 || title != "Romans" {
		t.Errorf("library version and title kept: %d %q", version, title)
	}

	// Zotero goes away: the kept copy still answers, with the plugin on and with it off.
	g.local.srv.Close()
	if src, gone := g.rs.Describe(ctx, g.env, "zotero:"+zKeyA); gone != "" || src.Title != "Romans" {
		t.Fatalf("offline: %+v %q", src, gone)
	}
	if err := g.rs.Keep(ctx, g.env, "zotero:"+zKeyA); err != nil {
		t.Errorf("a copy already kept is enough when Zotero cannot be reached: %v", err)
	}
	if err := g.rs.Keep(ctx, g.env, "zotero:"+zKeyB); zErrText(err) == "" || !strings.Contains(zErrText(err), "not running") {
		t.Errorf("not kept and offline: %v", err)
	}
	g.off()
	if _, gone := g.rs.Describe(ctx, g.env, "zotero:"+zKeyA); gone != "" {
		t.Errorf("off: %q", gone)
	}
	s := g.rs.Search(ctx, g.env, "romans", 10)
	if len(s.Sources) != 1 || !s.Sources[0].Kept {
		t.Errorf("kept while off: %+v", s)
	}
	// The kept copy is a logged change, so it reaches other devices.
	var n int
	g.env.Store.QueryRow(ctx, `SELECT COUNT(*) FROM changes WHERE object_type = 'cite_items'`).Scan(&n)
	if n == 0 {
		t.Error("the kept copy was not logged")
	}
}

func TestZoteroRefreshAsksOnlyWhetherChanged(t *testing.T) {
	g := newZRig(t)
	g.on()
	ctx := context.Background()
	for _, k := range []string{zKeyA, zKeyB} {
		if err := g.rs.Keep(ctx, g.env, "zotero:"+k); err != nil {
			t.Fatal(err)
		}
	}
	res, err := g.rs.Refresh(ctx, g.env)
	if err != nil || res.Kept != 2 || res.Unchanged != 2 || res.Updated != 0 {
		t.Fatalf("nothing changed: %+v %v", res, err)
	}
	if g.local.last().header.Get("If-Modified-Since-Version") != "100" {
		t.Error("the version was not sent")
	}

	// The library moves on and one title changes: it is updated, the other is not.
	g.local.mu.Lock()
	g.local.version = 101
	g.local.items[0] = zCSL("http://zotero.org/users/local/xyz/items/"+zKeyA, "Romans, second edition", "Moo", 2018)
	g.local.mu.Unlock()
	if res, err = g.rs.Refresh(ctx, g.env); err != nil || res.Updated != 1 || res.Unchanged != 1 {
		t.Fatalf("one changed: %+v %v", res, err)
	}
	if s := g.rs.Search(ctx, g.env, "second edition", 10); len(s.Sources) != 1 {
		t.Errorf("%+v", s)
	}

	// An item removed from Zotero stays in the kept copies.
	g.local.mu.Lock()
	g.local.version = 102
	g.local.items = g.local.items[:1]
	g.local.mu.Unlock()
	if res, err = g.rs.Refresh(ctx, g.env); err != nil || res.Missing != 1 {
		t.Fatalf("missing: %+v %v", res, err)
	}
	if len(g.kept()) != 2 {
		t.Errorf("kept %v", g.kept())
	}
}

// A document that cites zotero:KEY renders the same from a copy the Go connection kept, from a copy the plugin keeps, and from
// either with Zotero unreachable.
func TestZoteroACitationRendersTheSameBeforeAndAfterTheMove(t *testing.T) {
	cites := []cite.Cite{{Key: "zotero:" + zKeyA, Locator: "12"}, {Key: "zotero:" + zKeyB}}
	render := func(g *zRig) string {
		t.Helper()
		res, err := g.rs.Render(context.Background(), g.env, cite.DefaultStyle, cites)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(res)
		return string(b)
	}

	// Before: the copies the Go connection kept (its own mapping, one row per item).
	old := newZRig(t)
	for _, k := range []string{zKeyA, zKeyB} {
		title, family, year := "Romans", "Moo", 1996
		if k == zKeyB {
			title, family, year = "Galatians", "Longenecker", 1990
		}
		raw := fmt.Sprintf(`{"id":"zotero:%s","type":"book","title":%q,"volume":"3","author":[{"family":%q,"given":"D."}],"issued":{"date-parts":[[%d]]}}`, k, title, family, year)
		writeKept(t, old.env, "zotero:"+k, k, raw, title)
	}
	before := render(old)
	if !strings.Contains(before, "Moo") || strings.Contains(before, `"missing"`) {
		t.Fatalf("%s", before)
	}

	// After: the plugin keeps the copies, and Zotero is then unreachable.
	g := newZRig(t)
	g.on()
	for _, k := range []string{zKeyA, zKeyB} {
		if err := g.rs.Keep(context.Background(), g.env, "zotero:"+k); err != nil {
			t.Fatal(err)
		}
	}
	g.local.srv.Close()
	if after := render(g); after != before {
		t.Errorf("the citation changed:\nbefore %s\nafter  %s", before, after)
	}
	g.off()
	if after := render(g); after != before {
		t.Errorf("with the plugin off:\nbefore %s\nafter  %s", before, after)
	}

	// Not kept at all, with Zotero reachable: the item is fetched to render it, and nothing is written.
	h := newZRig(t)
	h.on()
	if live := render(h); live != before || len(h.kept()) != 0 {
		t.Errorf("live render differs or wrote: %v\n%s", h.kept(), live)
	}
}

// writeKept keeps a copy the way the Go connection did: one cite_items row, with the library version it was taken at.
func writeKept(t *testing.T, env *command.Env, id, key, raw, title string) {
	t.Helper()
	err := env.Store.Write(context.Background(), "test", func(tx *store.Tx) error {
		return tx.Create("cite_items", store.Row{"id": id, "connection": "zotero", "item_key": key, "csl_json": raw, "title": title, "library_version": 100, "cached_at": 1})
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestTheZoteroPluginAsksForWhatItNeedsAndNoMore(t *testing.T) {
	var m Manifest
	for _, x := range (&Manager{builtin: BuiltIn()}).builtins() {
		if x.ID == "zotero" {
			m = x
		}
	}
	want := []string{"cite", "secret", "settings", "net:api.zotero.org", "net:loopback:23119"}
	if strings.Join(m.Permissions, ",") != strings.Join(want, ",") || m.Kind != KindConnection || m.Links != "" {
		t.Fatalf("%+v", m)
	}
	words := strings.Join(DescribePerms(m.Permissions), " | ")
	for _, s := range []string{"Offer sources for you to cite", "password store", "Talk to api.zotero.org.", "program on this computer (port 23119)"} {
		if !strings.Contains(words, s) {
			t.Errorf("%q is not in %s", s, words)
		}
	}
}
