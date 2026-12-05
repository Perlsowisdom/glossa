package plugin

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
)

type fakeItems struct {
	mu      sync.Mutex
	cmds    []string
	params  map[string]map[string]any // the last parameters of each command
	deleted map[string]bool
}

func (f *fakeItems) Run(_ context.Context, id string, p any) (json.RawMessage, error) {
	f.mu.Lock()
	f.cmds = append(f.cmds, id)
	if m, ok := p.(map[string]any); ok {
		if f.params == nil {
			f.params = map[string]map[string]any{}
		}
		f.params[id] = m
	}
	f.mu.Unlock()
	switch id {
	case "note.list":
		return json.RawMessage(`[{"id":"n1","title":"T","body":"B","tags":["a"],"ref":{"display":"Rom 8:1"},"created_at":1,"updated_at":2}]`), nil
	case "note.get":
		m := p.(map[string]any)
		if f.deleted[m["id"].(string)] {
			return json.RawMessage(`{"id":"gone","deleted_at":5}`), nil
		}
		return json.RawMessage(`{"id":"n1","title":"T","body":"B","tags":[]}`), nil
	case "note.create", "note.update":
		return json.RawMessage(`{"id":"n9","title":"made","body":"x","tags":[]}`), nil
	case "document.list":
		return json.RawMessage(`[{"id":"d1","kind":"lesson","title":"D","body":"b","passages":[{"display":"John 1"}]}]`), nil
	case "document.get", "document.create", "document.update":
		return json.RawMessage(`{"id":"d1","kind":"sermon","title":"D","body":"b"}`), nil
	case "highlight.export":
		return json.RawMessage(`{"count":1,"title":"Book","file_name":"b.annotation","data":"{\"type\":\"AnnotationSet\",\"items\":[{\"type\":\"Annotation\"}]}"}`), nil
	case "highlight.import":
		return json.RawMessage(`{"kind":"book","count":2,"added":1,"already_there":0,"unplaced":1,"book":{"item_id":"b1","title":"Book"}}`), nil
	case "highlight.list":
		return json.RawMessage(`[{"id":"h1","item_id":"b1","item_title":"Book","text":"words","style":"yellow","locator":{"section":2,"para":3}}]`), nil
	}
	return nil, fmt.Errorf("unexpected command %s", id)
}

type memLinks struct {
	mu sync.Mutex
	m  map[string]Link
}

func (l *memLinks) key(s, p, k, i string) string { return s + "|" + p + "|" + k + "|" + i }
func (l *memLinks) Get(_ context.Context, s, p, k, i string) (*Link, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if v, ok := l.m[l.key(s, p, k, i)]; ok {
		return &v, nil
	}
	return nil, nil
}
func (l *memLinks) List(_ context.Context, s, p, k string) ([]Link, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	out := []Link{}
	for _, v := range l.m {
		if k == "" || v.Kind == k {
			out = append(out, v)
		}
	}
	return out, nil
}
func (l *memLinks) ListPrefix(ctx context.Context, s, p, k, prefix string) ([]Link, error) {
	all, _ := l.List(ctx, s, p, k)
	out := []Link{}
	for _, v := range all {
		if strings.HasPrefix(v.ItemID, prefix) {
			out = append(out, v)
		}
	}
	return out, nil
}
func (l *memLinks) Batch(ctx context.Context, s, p string, set []Link, remove []LinkKey) error {
	for _, r := range remove {
		_ = l.Remove(ctx, s, p, r.Kind, r.ItemID)
	}
	for _, v := range set {
		_ = l.Set(ctx, s, p, v)
	}
	return nil
}
func (l *memLinks) Set(_ context.Context, s, p string, v Link) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.m[l.key(s, p, v.Kind, v.ItemID)] = v
	return nil
}
func (l *memLinks) Remove(_ context.Context, s, p, k, i string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.m, l.key(s, p, k, i))
	return nil
}

type memSettings struct {
	mu sync.Mutex
	m  map[string]map[string]json.RawMessage
}

func (s *memSettings) Load(_ context.Context, p, scope string) (map[string]json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]json.RawMessage{}
	for k, v := range s.m[p+"/"+scope] {
		out[k] = v
	}
	return out, nil
}
func (s *memSettings) Save(_ context.Context, p, scope string, v map[string]json.RawMessage) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.m[p+"/"+scope] = v
	return nil
}

type fixedFolder string

func (f fixedFolder) Path(context.Context, string) (string, error) { return string(f), nil }

type rig struct {
	items   *fakeItems
	links   *memLinks
	secrets *secrets.Memory
	folder  string
	logs    *logs
	svc     *Services
}

func newRig(t *testing.T) *rig {
	t.Helper()
	g := &rig{items: &fakeItems{deleted: map[string]bool{}}, links: &memLinks{m: map[string]Link{}}, secrets: secrets.NewMemory(), folder: t.TempDir(), logs: &logs{}}
	set := &memSettings{m: map[string]map[string]json.RawMessage{}}
	g.svc = &Services{Version: "0.7.0", Log: g.logs.add, Items: g.items, Links: g.links, Settings: set, Secret: Secret{Store: g.secrets}, Folder: fixedFolder(g.folder),
		Redact: func() []string { v, _ := g.secrets.Get(SecretName("demo-tool")); return []string{v} }}
	return g
}

func (g *rig) run(t *testing.T, m Manifest, code string) *Runtime {
	t.Helper()
	r, err := NewRuntime(m, code, g.svc, fastLimits())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return r
}

func withPerms(perms ...string) Manifest {
	m := good()
	m.Permissions = perms
	for _, p := range perms {
		if p == "links" {
			m.Links = "device"
		}
	}
	m.Settings = &Card{Fields: []Field{{ID: "mode", Type: "select", Label: "Mode", Options: []Option{{Value: "a", Label: "A"}}}, {ID: "on", Type: "checkbox", Label: "On", Scope: "library"}, {ID: "cursor", Type: "text", Label: "Cursor", Hidden: true}}}
	return m
}

func TestEveryCallThePluginDidNotDeclareThrows(t *testing.T) {
	g := newRig(t)
	r := g.run(t, withPerms(), `glossa.register({ async go() {
	  const calls = { "items.list": () => glossa.items.list("note"), "items.get": () => glossa.items.get("note", "n1"), "items.create": () => glossa.items.create("note", {}),
	    "items.update": () => glossa.items.update("note", "n1", {}), "links.get": () => glossa.links.get("note", "n1"), "links.list": () => glossa.links.list(),
	    "links.set": () => glossa.links.set("note", "n1", { outsideId: "x" }), "links.remove": () => glossa.links.remove("note", "n1"),
	    "net.fetch": () => glossa.net.fetch("https://example.com/"), "folder.list": () => glossa.folder.list(""), "folder.read": () => glossa.folder.read("a"),
	    "folder.write": () => glossa.folder.write("a", "b"), "secret.get": () => glossa.secret.get(), "secret.set": () => glossa.secret.set("k"), "secret.clear": () => glossa.secret.clear(),
	    "settings.get": () => glossa.settings.get("mode"), "settings.set": () => glossa.settings.set("mode", "a"), "settings.all": () => glossa.settings.all(),
	    "sync.hash": () => glossa.sync.hash("a") };
	  const bad = [];
	  for (const [name, fn] of Object.entries(calls)) { try { await fn(); bad.push(name); } catch (e) { if (!/didn't ask/i.test(e.message)) bad.push(name + ": " + e.message); } }
	  return bad;
	} });`)
	out, err := call(t, r, "go", nil)
	if err != nil || out != "[]" {
		t.Fatal(out, err)
	}
	if len(g.items.cmds) != 0 {
		t.Fatal("a command ran:", g.items.cmds)
	}
}

func TestItemsReadAndWrite(t *testing.T) {
	g := newRig(t)
	reader := g.run(t, withPerms("items.read"), `glossa.register({ async go() {
	  const notes = await glossa.items.list("note", { limit: 5 });
	  const docs = await glossa.items.list("document");
	  const hl = await glossa.items.list("highlight");
	  let wrote = "";
	  try { await glossa.items.create("note", { title: "x" }); wrote = "created"; } catch (e) { wrote = e.message; }
	  return { notes, docs, hl, wrote };
	} });`)
	out, err := call(t, reader, "go", nil)
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Notes []map[string]any
		Docs  []map[string]any
		Hl    []map[string]any
		Wrote string
	}
	if err := json.Unmarshal([]byte(out), &v); err != nil {
		t.Fatal(err)
	}
	if v.Notes[0]["passage"] != "Rom 8:1" || v.Docs[0]["docKind"] != "lesson" || v.Docs[0]["passage"] != "" || v.Hl[0]["text"] != "words" || !strings.Contains(v.Wrote, "didn't ask") {
		t.Fatalf("%s", out)
	}
	for _, c := range g.items.cmds {
		if strings.Contains(c, "create") || strings.Contains(c, "update") {
			t.Fatal("a write ran for a read-only plugin:", c)
		}
	}
	writer := g.run(t, withPerms("items.write"), `glossa.register({ async go() {
	  const n = await glossa.items.create("note", { title: "made", body: "x", tags: ["a"], passage: "Rom 8:1" });
	  const u = await glossa.items.update("note", "n1", { body: "new" });
	  const s = await glossa.items.create("sermon", { title: "S", docKind: "study" });
	  let bad = [];
	  for (const f of [{ deleted_at: 1 }, { id: "x" }, { folderId: "f" }]) { try { await glossa.items.update("note", "n1", f); bad.push(Object.keys(f)[0]); } catch (e) {} }
	  try { await glossa.items.update("highlight", "h1", {}); bad.push("highlight"); } catch (e) {}
	  return { n: n.id, u: u.id, s: s.kind, bad };
	} });`)
	out, err = call(t, writer, "go", nil)
	if err != nil || out != `{"n":"n9","u":"n9","s":"sermon","bad":[]}` {
		t.Fatal(out, err)
	}
}

func TestNothingCanBeDeletedAndTheBinIsLeftAlone(t *testing.T) {
	g := newRig(t)
	g.items.deleted["gone"] = true
	r := g.run(t, withPerms("items.read", "items.write"), `glossa.register({ async go() {
	  const names = [];
	  const walk = (o, p) => { for (const k of Object.keys(o)) { const v = o[k]; if (typeof v === "function") names.push(p + k); else if (v && typeof v === "object") walk(v, p + k + "."); } };
	  walk(glossa, "");
	  const res = [];
	  try { await glossa.items.update("note", "gone", { body: "x" }); res.push("updated"); } catch (e) { res.push(e.message); }
	  try { await glossa.items.get("note", "gone"); res.push("got"); } catch (e) { res.push(e.message); }
	  return { names: names.filter((n) => /delete|remove|purge|restore|trash/i.test(n)), res };
	} });`)
	out, err := call(t, r, "go", nil)
	if err != nil {
		t.Fatal(err)
	}
	// The only removes are glossa.links.remove, which removes a link, never an item, and glossa.syncFolder's two, which only a sync
	// plugin can use and which delete encrypted sync files in its own folder (a sync plugin is given no items).
	if !strings.Contains(out, `"names":["links.remove","syncFolder.remove","syncFolder.removeAll"]`) || !strings.Contains(out, "in the bin") || strings.Contains(out, "updated") {
		t.Fatal(out)
	}
	for _, c := range g.items.cmds {
		if !itemsReadCommands[c] && !itemsWriteCommands[c] || strings.Contains(c, "delete") || strings.Contains(c, "restore") {
			t.Fatal("a command outside the allowed set ran:", c)
		}
		if c == "note.update" {
			t.Fatal("an item in the bin was updated")
		}
	}
	for c := range itemsReadCommands {
		if strings.Contains(c, "delete") {
			t.Fatal(c)
		}
	}
	for c := range itemsWriteCommands {
		if strings.Contains(c, "delete") || strings.Contains(c, "restore") || strings.Contains(c, "purge") {
			t.Fatal(c)
		}
	}
	if _, err := g.items.Run(context.Background(), "note.delete", nil); err == nil {
		t.Fatal("the fake accepts delete")
	}
	rt := g.run(t, withPerms("items.write"), `glossa.register({})`)
	if _, err := rt.runItem(context.Background(), "note.delete", map[string]any{"id": "n1"}); err == nil {
		t.Fatal("runItem allowed note.delete")
	}
}

func TestLinksKeepRecordsAndNeverTouchItems(t *testing.T) {
	g := newRig(t)
	r := g.run(t, withPerms("links"), `glossa.register({ async go() {
	  await glossa.links.set("note", "n1", { outsideId: "o1", fingerprint: "f1", extra: { page: 3 } });
	  const one = await glossa.links.get("note", "n1");
	  const none = await glossa.links.get("note", "zz");
	  const all = await glossa.links.list("note");
	  await glossa.links.remove("note", "n1");
	  const after = await glossa.links.list();
	  let bad = ""; try { await glossa.links.set("tomato", "n1", { outsideId: "o" }); } catch (e) { bad = e.message; }
	  return { one, none, n: all.length, after: after.length, bad };
	} });`)
	out, err := call(t, r, "go", nil)
	if err != nil || !strings.Contains(out, `"outsideId":"o1"`) || !strings.Contains(out, `"none":null`) || !strings.Contains(out, `"n":1,"after":0`) || !strings.Contains(out, "not a kind") {
		t.Fatal(out, err)
	}
	if len(g.items.cmds) != 0 {
		t.Fatal("links touched items:", g.items.cmds)
	}
}

func TestSecretsStaySecret(t *testing.T) {
	g := newRig(t)
	r := g.run(t, withPerms("secret"), `glossa.register({
	  async save() { await glossa.secret.set("sk-live-98765"); const v = await glossa.secret.get(); console.log("key is " + v); return "saved"; },
	  async fails() { throw new Error("the key sk-live-98765 was refused"); },
	  async gone() { await glossa.secret.clear(); return await glossa.secret.get(); }
	});`)
	if out, err := call(t, r, "save", nil); err != nil || out != `"saved"` {
		t.Fatal(out, err)
	}
	if v, _ := g.secrets.Get(SecretName("demo-tool")); v != "sk-live-98765" {
		t.Fatal("not in the credential store")
	}
	_, err := call(t, r, "fails", nil)
	if err == nil {
		t.Fatal("expected an error")
	}
	// The error text the person sees comes from the plugin; the log never holds the key.
	if strings.Contains(g.logs.text(), "sk-live-98765") {
		t.Fatal("the key is in the log:", g.logs.text())
	}
	if out, err := call(t, r, "gone", nil); err != nil || out != "null" {
		t.Fatal(out, err)
	}
}

func TestSettingsAreDeclaredAndTyped(t *testing.T) {
	g := newRig(t)
	r := g.run(t, withPerms("settings"), `glossa.register({ async go() {
	  await glossa.settings.set("mode", "a"); await glossa.settings.set("on", true); await glossa.settings.set("cursor", { at: 5 });
	  const all = await glossa.settings.all();
	  const bad = [];
	  for (const [k, v] of [["mode", "zzz"], ["on", "yes"], ["nope", 1]]) { try { await glossa.settings.set(k, v); bad.push(k); } catch (e) {} }
	  try { await glossa.settings.get("nope"); bad.push("get"); } catch (e) {}
	  return { all, bad };
	} });`)
	out, err := call(t, r, "go", nil)
	if err != nil || out != `{"all":{"cursor":{"at":5},"mode":"a","on":true},"bad":[]}` {
		t.Fatal(out, err)
	}
	set := g.svc.Settings.(*memSettings)
	if len(set.m["demo-tool/library"]) != 1 || len(set.m["demo-tool/device"]) != 2 {
		t.Fatalf("scopes: %v", set.m)
	}
}

func TestFolderStaysInsideTheChosenFolder(t *testing.T) {
	g := newRig(t)
	os.WriteFile(filepath.Join(g.folder, "a.md"), []byte("hello"), 0o644)
	os.WriteFile(filepath.Join(g.folder, "bin.dat"), []byte{0xff, 0xfe, 0x00}, 0o644)
	outside := t.TempDir()
	os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("no"), 0o644)
	r := g.run(t, withPerms("folder"), `glossa.register({ async go() {
	  const out = {};
	  out.list = (await glossa.folder.list("")).map((e) => e.path);
	  out.read = await glossa.folder.read("a.md");
	  await glossa.folder.write("sub/b.md", "written");
	  out.back = await glossa.folder.read("sub/b.md");
	  out.refused = [];
	  for (const p of ["../x", "/abs", "C:/x", "a/../../x", "a.md:stream"]) {
	    try { await glossa.folder.read(p); out.refused.push("read " + p); } catch (e) {}
	    try { await glossa.folder.write(p, "x"); out.refused.push("write " + p); } catch (e) {}
	  }
	  try { await glossa.folder.read("bin.dat"); out.refused.push("binary"); } catch (e) {}
	  out.names = Object.keys(glossa.folder).sort();
	  return out;
	} });`)
	out, err := call(t, r, "go", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, `"read":"hello"`) || !strings.Contains(out, `"back":"written"`) || !strings.Contains(out, `"names":["info","list","read","readBytes","write"]`) {
		t.Fatal(out)
	}
	if strings.Contains(out, `"refused":[""`) || !strings.Contains(out, `"refused":[]`) {
		t.Fatal("something outside was reached:", out)
	}
	if _, err := os.Stat(filepath.Join(g.folder, "..", "x")); err == nil {
		t.Fatal("a file was written outside")
	}
}

func TestFolderNeedsAChosenFolder(t *testing.T) {
	g := newRig(t)
	g.svc.Folder = fixedFolder("")
	r := g.run(t, withPerms("folder"), `glossa.register({ async go() { await glossa.folder.list(""); } });`)
	if _, err := call(t, r, "go", nil); err == nil || !strings.Contains(err.Error(), "No folder is chosen yet") {
		t.Fatal(err)
	}
}

// Network ------------------------------------------------------------------------------------------------

type seen struct {
	mu   sync.Mutex
	reqs []string
	uas  []string
}

func (s *seen) add(r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reqs = append(s.reqs, r.Method+" "+r.Host+r.URL.RequestURI())
	s.uas = append(s.uas, r.Header.Get("User-Agent"))
}

// fakeWeb serves a TLS site on a free loopback port; the plugin's transport sends every https request to it,
// whatever host name it asked for, so no request leaves this computer.
func fakeWeb(t *testing.T, h http.Handler) (NetConfig, *seen) {
	t.Helper()
	sn := &seen{}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { sn.add(r); h.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	pool := x509.NewCertPool()
	pool.AddCert(srv.Certificate())
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{RootCAs: pool, ServerName: "example.com"},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "tcp", srv.Listener.Addr().String())
		},
	}
	t.Cleanup(tr.CloseIdleConnections)
	return NetConfig{Transport: tr, Rate: 1000, Burst: 1000, MaxResponse: 1 << 10}, sn
}

func TestNetOnlyToDeclaredHosts(t *testing.T) {
	g := newRig(t)
	cfg, sn := fakeWeb(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Thing", "yes")
		fmt.Fprint(w, `{"hello":"world"}`)
	}))
	g.svc.Net = cfg
	r := g.run(t, withPerms("net:example.com"), `glossa.register({ async go() {
	  const ok = await glossa.net.fetch("https://example.com/api?x=1", { method: "POST", headers: { Authorization: "Token abc", "User-Agent": "Evil/1" }, body: "hi" });
	  const bad = [];
	  for (const u of ["https://other.example.org/", "https://www.example.com/", "http://example.com/", "http://127.0.0.1:9/", "https://example.com:8443/", "ftp://example.com/", "https://u:p@example.com/", "file:///etc/passwd"]) {
	    try { await glossa.net.fetch(u); bad.push(u); } catch (e) {}
	  }
	  return { status: ok.status, ok: ok.ok, body: JSON.parse(ok.body), thing: ok.headers["x-thing"], bad };
	} });`)
	out, err := call(t, r, "go", nil)
	if err != nil || out != `{"status":200,"ok":true,"body":{"hello":"world"},"thing":"yes","bad":[]}` {
		t.Fatal(out, err)
	}
	sn.mu.Lock()
	defer sn.mu.Unlock()
	if len(sn.reqs) != 1 || sn.uas[0] != "Glossa/0.7.0" {
		t.Fatalf("the fake saw %v %v", sn.reqs, sn.uas)
	}
}

func TestNetRedirectsMustStayInsideDeclaredHosts(t *testing.T) {
	g := newRig(t)
	cfg, sn := fakeWeb(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/inside":
			http.Redirect(w, r, "https://example.com/done", http.StatusFound)
		case "/outside":
			http.Redirect(w, r, "https://evil.example.net/steal", http.StatusFound)
		case "/downgrade":
			http.Redirect(w, r, "http://example.com/plain", http.StatusFound)
		case "/loop":
			http.Redirect(w, r, "/loop", http.StatusFound)
		default:
			fmt.Fprint(w, "done")
		}
	}))
	g.svc.Net = cfg
	r := g.run(t, withPerms("net:example.com"), `glossa.register({ async go() {
	  const inside = await glossa.net.fetch("https://example.com/inside");
	  const res = { inside: inside.body };
	  for (const p of ["outside", "downgrade", "loop"]) { try { await glossa.net.fetch("https://example.com/" + p); res[p] = "followed"; } catch (e) { res[p] = e.message; } }
	  return res;
	} });`)
	out, err := call(t, r, "go", nil)
	if err != nil || !strings.Contains(out, `"inside":"done"`) || strings.Contains(out, "followed") ||
		!strings.Contains(out, "didn't ask to talk to evil.example.net") || !strings.Contains(out, "too many times") {
		t.Fatal(out, err)
	}
	for _, q := range sn.reqs {
		if strings.Contains(q, "steal") || strings.Contains(q, "plain") {
			t.Fatal("a redirect was followed out of bounds:", q)
		}
	}
}

func TestNetLoopbackNeedsTheDeclaredPort(t *testing.T) {
	g := newRig(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "local ok "+r.Header.Get("User-Agent")) }))
	defer srv.Close()
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	r := g.run(t, withPerms(fmt.Sprintf("net:loopback:%d", port)), fmt.Sprintf(`glossa.register({ async go() {
	  const a = await glossa.net.fetch("http://127.0.0.1:%d/x");
	  const b = await glossa.net.fetch("http://localhost:%d/x");
	  let other = ""; try { await glossa.net.fetch("http://127.0.0.1:%d/x"); } catch (e) { other = e.message; }
	  let host = ""; try { await glossa.net.fetch("http://example.com:%d/x"); } catch (e) { host = e.message; }
	  return [a.body, b.body, other, host];
	} });`, port, port, port+1, port))
	out, err := call(t, r, "go", nil)
	if err != nil || !strings.HasPrefix(out, `["local ok Glossa/0.7.0","local ok Glossa/0.7.0","This plugin didn't ask to talk to a program on port`) || !strings.Contains(out, "only use plain http to a program on this computer") {
		t.Fatal(out, err)
	}
}

func TestNetANameThatLeadsToThisComputerIsRefused(t *testing.T) {
	g := newRig(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "reached") }))
	defer srv.Close()
	port := srv.Listener.Addr().(*net.TCPAddr).Port
	// "localhost.example.com" style names are not resolvable here; test the dial check directly.
	c := newNetClient(Perms{Hosts: map[string]bool{"example.com": true}, Ports: map[int]bool{}}, "x", NetConfig{})
	for _, a := range []string{fmt.Sprintf("127.0.0.1:%d", port), "10.0.0.5:443", "192.168.1.1:443", "169.254.169.254:80", "[::1]:443"} {
		if err := c.checkDial("tcp", a, nil); err == nil {
			t.Errorf("%s was allowed", a)
		}
	}
	if err := c.checkDial("tcp", "93.184.216.34:443", nil); err != nil {
		t.Error(err)
	}
	_ = g
}

func TestNetReplyAndRateLimits(t *testing.T) {
	g := newRig(t)
	cfg, _ := fakeWeb(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, strings.Repeat("x", 5000)) }))
	cfg.Rate, cfg.Burst = 20, 2
	g.svc.Net = cfg
	r := g.run(t, withPerms("net:example.com"), `glossa.register({
	  async big() { try { await glossa.net.fetch("https://example.com/"); return "ok"; } catch (e) { return e.message; } },
	  async some() { return 1; }
	});`)
	if out, _ := call(t, r, "big", nil); !strings.Contains(out, "bigger than") {
		t.Fatal(out)
	}
	// The limiter spaces requests out: 6 requests at 20 a second with a burst of 2 take at least 150 ms.
	l := newLimiter(20, 2)
	start := time.Now()
	for i := 0; i < 6; i++ {
		if err := l.wait(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if d := time.Since(start); d < 150*time.Millisecond {
		t.Fatal("requests were not held back:", d)
	}
}

// The glossa object and glossa.d.ts -----------------------------------------------------------------------

func TestGlossaDTSListsEveryFunctionAndNothingElse(t *testing.T) {
	g := newRig(t)
	m := withPerms("items.read", "items.write", "links", "net:example.com", "folder", "secret", "settings", "sync")
	r := g.run(t, m, `glossa.register({ list() {
	  const out = [];
	  const walk = (o, p) => { for (const k of Object.keys(o)) { const v = o[k]; if (typeof v === "function") out.push(p + k); else if (v && typeof v === "object") walk(v, p + k + "."); else out.push(p + k + ":value"); } };
	  walk(glossa, "");
	  return out;
	} });`)
	out, err := call(t, r, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	var have []string
	json.Unmarshal([]byte(out), &have)
	sort.Strings(have)

	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "glossa.d.ts"))
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	ifaces := map[string][]string{}
	var cur string
	member := regexp.MustCompile(`^  (readonly )?(\w+)(\??)(\(|:)`)
	for _, line := range strings.Split(string(b), "\n") {
		if m := regexp.MustCompile(`^interface (\w+) \{`).FindStringSubmatch(line); m != nil {
			cur = m[1]
			continue
		}
		if line == "}" {
			cur = ""
			continue
		}
		if m := member.FindStringSubmatch(line); m != nil && cur != "" {
			kind := "fn"
			if m[4] == ":" {
				kind = "prop"
			}
			ifaces[cur] = append(ifaces[cur], m[2]+"|"+kind)
		}
	}
	ns := map[string]string{}
	for _, e := range ifaces["Glossa"] {
		name, kind, _ := strings.Cut(e, "|")
		if kind == "fn" {
			want = append(want, name)
			continue
		}
		if iface := regexp.MustCompile(`readonly ` + name + `: (\w+);`).FindStringSubmatch(string(b)); iface != nil && strings.HasPrefix(iface[1], "Glossa") {
			ns[name] = iface[1]
		} else {
			want = append(want, name+":value")
		}
	}
	for name, iface := range ns {
		for _, e := range ifaces[iface] {
			fn, _, _ := strings.Cut(e, "|")
			want = append(want, name+"."+fn)
		}
	}
	sort.Strings(want)
	if strings.Join(have, "\n") != strings.Join(want, "\n") {
		t.Fatalf("glossa.d.ts and the glossa object differ.\nobject: %v\nd.ts:   %v", have, want)
	}
}

func TestAPluginCanPlaceHighlightsButNeverDeleteOrWriteRows(t *testing.T) {
	g := newRig(t)
	r := g.run(t, withPerms("items.write"), `glossa.register({ async go() {
	  const set = await glossa.items.annotations({ bookId: "b1" });
	  const done = await glossa.items.placeAnnotations({ type: "AnnotationSet", items: [] }, { bookId: "b1", path: "C:/secret.annotation", remember: true });
	  const one = await glossa.items.placeAnnotations("{\"type\":\"Annotation\"}", { bookId: "b1", preview: true });
	  let bad = "";
	  try { await glossa.items.placeAnnotations(42, {}); } catch (e) { bad = e.message; }
	  const names = [];
	  const walk = (o, p) => { for (const k of Object.keys(o)) { const v = o[k]; if (typeof v === "function") names.push(p + k); else if (v && typeof v === "object") walk(v, p + k + "."); } };
	  walk(glossa.items, "");
	  return { set, done, one, bad, names };
	} });`)
	out, err := call(t, r, "go", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"count":1`, `"added":1`, `"couldntPlace":1`, `"bookId":"b1"`, "AnnotationSet"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %s in %s", want, out)
		}
	}
	if strings.Contains(out, "delete") || strings.Contains(out, "remove") {
		t.Fatalf("an items call that deletes: %s", out)
	}
	// The path and "remember" the plugin gave never reach the command: only the person says which book a file belongs to.
	p := g.items.params["highlight.import"]
	if _, ok := p["path"]; ok {
		t.Fatalf("a plugin chose a file path: %v", p)
	}
	if _, ok := p["remember"]; ok {
		t.Fatalf("a plugin made Glossa remember a book: %v", p)
	}
	if p["preview"] != true || p["item_id"] != "b1" {
		t.Fatalf("params %v", p)
	}
	for _, c := range []string{"highlight.delete", "highlight.update", "highlight.create", "highlight.unplaced_remove", "highlight.unplaced"} {
		rt := g.run(t, withPerms("items.write"), `glossa.register({})`)
		if _, err := rt.runItem(context.Background(), c, map[string]any{"id": "h1"}); err == nil {
			t.Fatalf("a plugin may run %s", c)
		}
	}
	// With items.read alone, a plugin can read the set but not place anything.
	ro := g.run(t, withPerms("items.read"), `glossa.register({ async go() {
	  await glossa.items.annotations({ bookId: "b1" });
	  try { await glossa.items.placeAnnotations({}, { bookId: "b1" }); return "placed"; } catch (e) { return "refused"; }
	} });`)
	if out, err := call(t, ro, "go", nil); err != nil || !strings.Contains(out, "refused") {
		t.Fatalf("read-only plugin: %s %v", out, err)
	}
}
