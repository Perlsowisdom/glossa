package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// The host's additions for the Readwise plugin (T50a step 1): the library's books and a note on a book, links in
// batches and by prefix, waiting out a "slow down" with Retry-After, a host a test can point at a fake on this
// computer, and a few words of the sync that a connection that only brings things in needs.

// bookItems answers the commands the book additions use and remembers what note.create was asked.
type bookItems struct {
	fakeItems
	created map[string]any
	lib     map[string]any
}

func (b *bookItems) Run(ctx context.Context, id string, p any) (json.RawMessage, error) {
	switch id {
	case "library.items":
		b.lib = p.(map[string]any)
		return json.RawMessage(`{"total":2,"items":[
		  {"id":"b1","kind":"book","title":"Mere Christianity","subtitle":"","authors":["C. S. Lewis"],"licence":"x"},
		  {"id":"b2","kind":"book","title":"Beyond","subtitle":"A Study","authors":["A","B"]}]}`), nil
	case "note.create":
		b.created = p.(map[string]any)
		return json.RawMessage(`{"id":"n9","title":"made","body":"x","tags":[],"item_id":"b1"}`), nil
	}
	return b.fakeItems.Run(ctx, id, p)
}

func TestBooksAreListedByTitleAndAuthorOnly(t *testing.T) {
	g := newRig(t)
	items := &bookItems{fakeItems: fakeItems{deleted: map[string]bool{}}}
	g.svc.Items = items
	r := g.run(t, withPerms("items.read"), `glossa.register({ async go() { return await glossa.items.books({ limit: 5000, offset: 7, query: "mere" }); } });`)
	out, err := call(t, r, "go", nil)
	want := `[{"authors":["C. S. Lewis"],"id":"b1","kind":"book","subtitle":"","title":"Mere Christianity"},{"authors":["A","B"],"id":"b2","kind":"book","subtitle":"A Study","title":"Beyond"}]`
	if err != nil || out != want {
		t.Fatal(out, err)
	}
	if items.lib["limit"] != 1000 || items.lib["offset"] != 7 || items.lib["text"] != "mere" {
		t.Fatalf("the catalogue was asked for %v", items.lib)
	}
	// A plugin with no items permission cannot read the catalogue.
	r2 := g.run(t, withPerms("settings"), `glossa.register({ async go() { try { await glossa.items.books(); return "read"; } catch (e) { return e.message; } } });`)
	if out, _ := call(t, r2, "go", nil); !strings.Contains(out, "didn't ask") {
		t.Fatal(out)
	}
}

func TestANoteCanBeMadeOnABookAsAWhole(t *testing.T) {
	g := newRig(t)
	items := &bookItems{fakeItems: fakeItems{deleted: map[string]bool{}}}
	g.svc.Items = items
	r := g.run(t, withPerms("items.write"), `glossa.register({
	  async on() { await glossa.items.create("note", { title: "T", body: "B", bookId: "b1" }); },
	  async both() { try { await glossa.items.update("note", "n1", { bookId: "b1" }); return "changed"; } catch (e) { return e.message; } },
	});`)
	if _, err := call(t, r, "on", nil); err != nil {
		t.Fatal(err)
	}
	loc, _ := items.created["locator"].(map[string]any)
	if items.created["item_id"] != "b1" || fmt.Sprint(loc["section"]) != "1" {
		t.Fatalf("note.create got %v", items.created)
	}
	if out, _ := call(t, r, "both", nil); !strings.Contains(out, "not a field") {
		t.Fatal("a note's book is set only when it is made:", out)
	}
}

func TestLinksByPrefixAndInOneBatch(t *testing.T) {
	ctx := context.Background()
	l := StoreLinks{Store: openStore(t)}
	set := func(kind, id, outside string) Link {
		return Link{Kind: kind, ItemID: id, OutsideID: outside, Fingerprint: "f"}
	}
	if err := l.Batch(ctx, "library", "demo", []Link{set("highlight", "s1/h1", "h:1"), set("highlight", "s1/h2", "h:2"), set("highlight", "s10/h3", "h:3"), set("note", "n1", "s:1")}, nil); err != nil {
		t.Fatal(err)
	}
	got, err := l.ListPrefix(ctx, "library", "demo", "highlight", "s1/")
	if err != nil || len(got) != 2 {
		t.Fatalf("a prefix keeps the highlights of one source and not s10: %v %v", got, err)
	}
	// One batch: a link removed, another changed, and an outside id that moves to another item takes the link with it.
	if err := l.Batch(ctx, "library", "demo", []Link{set("note", "n2", "s:1"), set("highlight", "s1/h2", "h:2b")}, []LinkKey{{Kind: "highlight", ItemID: "s1/h1"}, {Kind: "highlight", ItemID: "nope"}}); err != nil {
		t.Fatal(err)
	}
	all, _ := l.List(ctx, "library", "demo", "")
	have := map[string]string{}
	for _, x := range all {
		have[x.Kind+"/"+x.ItemID] = x.OutsideID
	}
	want := map[string]string{"highlight/s1/h2": "h:2b", "highlight/s10/h3": "h:3", "note/n2": "s:1"}
	if fmt.Sprint(have) != fmt.Sprint(want) {
		t.Fatalf("have %v want %v", have, want)
	}
}

func TestNetWaitsOutASlowDownAndNothingElse(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		switch r.URL.Path {
		case "/twice":
			if n <= 2 {
				w.Header().Set("Retry-After", "7")
				w.WriteHeader(429)
				return
			}
		case "/long":
			w.Header().Set("Retry-After", "600")
			w.WriteHeader(429)
			return
		}
		fmt.Fprint(w, "fine")
	}))
	t.Cleanup(srv.Close)
	var waits []time.Duration
	cfg := NetConfig{Rate: 1000, Burst: 1000, HostMap: map[string]string{"example.com": srv.Listener.Addr().String(), "evil.example.org": "8.8.8.8:443"},
		Sleep: func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }}
	g := newRig(t)
	g.svc.Net = cfg
	r := g.run(t, withPerms("net:example.com"), `glossa.register({
	  async go() {
	    const a = await glossa.net.fetch("https://example.com/twice", { waitOnLimit: true });
	    const b = await glossa.net.fetch("https://example.com/long", { waitOnLimit: true });
	    const c = await glossa.net.fetch("https://example.com/long");
	    return { a: a.status, b: b.status, c: c.status };
	  } });`)
	out, err := call(t, r, "go", nil)
	if err != nil || out != `{"a":200,"b":429,"c":429}` {
		t.Fatal(out, err)
	}
	if len(waits) != 2 || waits[0] != 7*time.Second || waits[1] != 7*time.Second {
		t.Fatalf("it waited %v: the Retry-After twice, and not at all for 600 seconds or without asking", waits)
	}
	// A map entry that is not on this computer is ignored: the request is never redirected to another machine.
	if m := ParseHostMap("evil.example.org=8.8.8.8:443"); len(m) != 0 {
		t.Fatal(m)
	}
	if m := ParseHostMap("a.example.com=127.0.0.1:5, b.example.com=8.8.8.8:5 ,=127.0.0.1:1, c.example.com , d.example.com=localhost:9"); len(m) != 2 || m["a.example.com"] != "127.0.0.1:5" || m["d.example.com"] != "localhost:9" {
		t.Fatal(m)
	}
}

func TestAConnectionThatOnlyBringsThingsInSaysSoInItsManifest(t *testing.T) {
	m := good()
	m.Permissions = []string{"settings", "sync"}
	off := false
	m.Sync = &SyncWords{Button: "Import from It now", OpenLabel: "Import from It when Glossa opens", OnOpen: &off}
	m.Settings = &Card{Buttons: []Button{{ID: "again", Label: "Import everything again", Action: "syncAll"}}}
	if p := m.Validate(CheckOptions{}); len(p) != 0 {
		t.Fatal(p)
	}
	m.Settings.Buttons[0].Action = "delete"
	if p := strings.Join(m.Validate(CheckOptions{}), "|"); !strings.Contains(p, `only "syncAll"`) {
		t.Fatal(p)
	}
	m.Settings.Buttons[0].Action = "syncAll"
	m.Permissions = []string{"settings"}
	if p := strings.Join(m.Validate(CheckOptions{}), "|"); !strings.Contains(p, "sync permission") {
		t.Fatal(p)
	}
}

func TestNetWaitsOutABackoffAndAMaintenanceNotice(t *testing.T) {
	var mu sync.Mutex
	var paths []string
	var unavailable int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		paths = append(paths, r.URL.Path)
		down := unavailable > 0
		if down {
			unavailable--
		}
		mu.Unlock()
		switch {
		case down:
			w.Header().Set("Retry-After", "4")
			w.WriteHeader(503)
		case r.URL.Path == "/short":
			w.Header().Set("Backoff", "7")
		case r.URL.Path == "/long":
			w.Header().Set("Backoff", "600")
		}
		fmt.Fprint(w, "fine")
	}))
	t.Cleanup(srv.Close)
	now := time.Unix(1000, 0)
	var waits []time.Duration
	cfg := NetConfig{Rate: 1000, Burst: 1000, HostMap: map[string]string{"example.com": srv.Listener.Addr().String()},
		Sleep: func(_ context.Context, d time.Duration) error { waits = append(waits, d); now = now.Add(d); return nil },
		Now:   func() time.Time { return now }}
	g := newRig(t)
	g.svc.Net = cfg
	r := g.run(t, withPerms("net:example.com"), `glossa.register({
	  async go() {
	    const out = [];
	    await glossa.net.fetch("https://example.com/short", { waitOnLimit: true });
	    out.push((await glossa.net.fetch("https://example.com/next", { waitOnLimit: true })).status);   // waits out the 7 seconds first
	    out.push((await glossa.net.fetch("https://example.com/next", { waitOnLimit: true })).status);   // nothing left to wait for
	    await glossa.net.fetch("https://example.com/long");
	    out.push((await glossa.net.fetch("https://example.com/next")).status);                           // not asked to wait: sent
	    const held = await glossa.net.fetch("https://example.com/next", { waitOnLimit: true });          // 600 seconds: not sent, told to slow down
	    out.push(held.status, held.headers["retry-after"]);
	    return out;
	  } });`)
	out, err := call(t, r, "go", nil)
	if err != nil || out != `[200,200,200,429,"601"]` {
		t.Fatal(out, err)
	}
	if len(waits) != 1 || waits[0] != 7*time.Second {
		t.Fatalf("it waited %v", waits)
	}
	mu.Lock()
	n := len(paths)
	mu.Unlock()
	if n != 5 {
		t.Fatalf("a request was sent while the service said to wait: %v", paths)
	}
	// A 503 with a Retry-After is waited out like a 429; a 503 without one is handed over.
	mu.Lock()
	unavailable = 1
	mu.Unlock()
	waits = nil
	now = now.Add(time.Hour)
	r2 := g.run(t, withPerms("net:example.com"), `glossa.register({ async go() { return (await glossa.net.fetch("https://example.com/other", { waitOnLimit: true })).status; } });`)
	if out, err := call(t, r2, "go", nil); err != nil || out != "200" || len(waits) != 1 || waits[0] != 4*time.Second {
		t.Fatal(out, err, waits)
	}
}

// Google answers a rate limit with a 403 and a reason in its JSON: that is waited out; any other 403 is not.
func TestNetWaitsOutAGoogleStyle403RateLimitOnly(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		switch r.URL.Path {
		case "/limit":
			if n <= 1 {
				w.WriteHeader(403)
				fmt.Fprint(w, `{"error":{"code":403,"errors":[{"reason":"rateLimitExceeded"}]}}`)
				return
			}
		case "/always":
			w.WriteHeader(403)
			fmt.Fprint(w, `{"error":{"code":403,"errors":[{"reason":"userRateLimitExceeded"}]}}`)
			return
		case "/quota":
			w.WriteHeader(403)
			fmt.Fprint(w, `{"error":{"code":403,"errors":[{"reason":"storageQuotaExceeded"}]}}`)
			return
		case "/text":
			w.WriteHeader(403)
			fmt.Fprint(w, `rateLimitExceeded, but not JSON`)
			return
		}
		fmt.Fprint(w, "fine")
	}))
	t.Cleanup(srv.Close)
	var waits []time.Duration
	cfg := NetConfig{Rate: 1000, Burst: 1000, HostMap: map[string]string{"example.com": srv.Listener.Addr().String()},
		Sleep: func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }}
	g := newRig(t)
	g.svc.Net = cfg
	r := g.run(t, withPerms("net:example.com"), `glossa.register({
	  async go() {
	    const out = {};
	    out.a = (await glossa.net.fetch("https://example.com/limit", { waitOnLimit: true })).body;
	    out.waits = 1;
	    const q = await glossa.net.fetch("https://example.com/quota", { waitOnLimit: true });
	    out.q = [q.status, q.body];
	    const t = await glossa.net.fetch("https://example.com/text", { waitOnLimit: true });
	    out.t = [t.status, t.body];
	    return out;
	  } });`)
	out, err := call(t, r, "go", nil)
	if err != nil || !strings.Contains(out, `"a":"fine"`) || !strings.Contains(out, `403,"{\"error\"`) || !strings.Contains(out, `"t":[403,"rateLimitExceeded, but not JSON"]`) {
		t.Fatal(out, err)
	}
	if len(waits) != 1 || waits[0] != defaultWait {
		t.Fatalf("it waited %v: once, the default wait, for the rate limit, and not for the other 403s", waits)
	}
	if hits.Load() != 4 {
		t.Fatalf("%d requests: limit twice, quota once, text once", hits.Load())
	}
	// Without waitOnLimit a rate-limit 403 is handed over as it is, at once; with it and no end to the limit, after 3 waits.
	waits, hits = nil, atomic.Int32{}
	r2 := g.run(t, withPerms("net:example.com"), `glossa.register({
	  async go() {
	    const a = await glossa.net.fetch("https://example.com/always");
	    const b = await glossa.net.fetch("https://example.com/always", { waitOnLimit: true });
	    return [a.status, b.status];
	  } });`)
	out, err = call(t, r2, "go", nil)
	if err != nil || out != "[403,403]" {
		t.Fatal(out, err)
	}
	if len(waits) != 1 || hits.Load() != 3 {
		t.Fatalf("waits %v, %d requests: the 100 seconds in all allow one 60-second wait", waits, hits.Load())
	}
}
