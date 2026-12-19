package plugin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/command/core"
)

// fakeStore serves an index and the files it lists from a local test server, and records every request it gets.
type fakeStore struct {
	t       *testing.T
	srv     *httptest.Server
	mu      sync.Mutex
	index   string            // what /index.json answers (set by publish)
	files   map[string][]byte // path -> bytes
	reqs    []*http.Request
	onIndex func(w http.ResponseWriter, r *http.Request) bool
}

func newFakeStore(t *testing.T) *fakeStore {
	f := &fakeStore{t: t, files: map[string][]byte{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.reqs = append(f.reqs, r.Clone(context.Background()))
		idx, body, ok := f.index, f.files[r.URL.Path], false
		f.mu.Unlock()
		if r.URL.Path == "/index.json" {
			if f.onIndex != nil && f.onIndex(w, r) {
				return
			}
			w.Write([]byte(idx))
			return
		}
		_, ok = f.files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(body)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeStore) config() StoreConfig {
	u, _ := url.Parse(f.srv.URL)
	return StoreConfig{IndexURL: f.srv.URL + "/index.json", Hosts: []string{u.Host}, AllowHTTP: true}
}

func zipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	b, err := os.ReadFile(zipOf(t, files))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// add stores a zip and returns its index entry (a plain map, so a test can break a field).
func (f *fakeStore) add(id string, kind Kind, version string, perms []string, zip []byte) map[string]any {
	name := "/dl/" + id + "-" + version + ".zip"
	f.files[name] = zip
	sum := sha256.Sum256(zip)
	return map[string]any{
		"id": id, "name": "Fixture connection", "kind": string(kind), "version": version, "author": "Glossa tests", "licence": "MIT",
		"description": "A small plugin the tests install.", "permissions": perms, "url": f.srv.URL + name,
		"sha256": hex.EncodeToString(sum[:]), "size": len(zip), "minGlossa": "0.7.0",
	}
}

func (f *fakeStore) publish(entries ...any) {
	b, _ := json.Marshal(map[string]any{"format": 1, "plugins": entries})
	f.mu.Lock()
	f.index = string(b)
	f.mu.Unlock()
}

func fixtureZip(t *testing.T, version string, extraPerm string) []byte {
	files := fixtureFiles(t)
	files["plugin.json"] = strings.Replace(files["plugin.json"], `"1.0.0"`, `"`+version+`"`, 1)
	if extraPerm != "" {
		files["plugin.json"] = strings.Replace(files["plugin.json"], `"sync"]`, `"sync", "`+extraPerm+`"]`, 1)
	}
	return zipBytes(t, files)
}

var fixturePerms = []string{"items.read", "items.write", "links", "settings", "secret", "sync"}

func storeMgr(t *testing.T, f *fakeStore) *mgr {
	g := newMgr(t, nil)
	g.m.Store = f.config()
	return g
}

func (g *mgr) storeIndex(t *testing.T) StoreIndexOut {
	t.Helper()
	out, err := g.m.storeIndex(context.Background(), g.env, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func (g *mgr) storeInstall(id, sha string) (Info, error) {
	return g.m.storeInstall(context.Background(), g.env, StoreInstallParams{ID: id, SHA256: sha, Approved: true})
}

func noStagingLeft(t *testing.T, g *mgr) {
	t.Helper()
	items, _ := os.ReadDir(g.dir)
	for _, it := range items {
		if strings.HasPrefix(it.Name(), ".staging-") {
			t.Fatalf("a staging folder was left behind: %s", it.Name())
		}
	}
}

func TestStoreIndexParsesSkipsBadEntriesAndSendsNothingAboutThePerson(t *testing.T) {
	f := newFakeStore(t)
	good := f.add("fixture-connection", KindConnection, "1.0.0", fixturePerms, fixtureZip(t, "1.0.0", ""))
	badHash := f.add("bad-hash", KindTool, "1.0.0", nil, []byte("x"))
	badHash["sha256"] = "nothex"
	badPerm := f.add("bad-perm", KindTool, "1.0.0", []string{"root"}, []byte("x"))
	builtin := f.add("readwise", KindConnection, "1.0.0", nil, []byte("x"))
	offsite := f.add("offsite", KindTool, "1.0.0", nil, []byte("x"))
	offsite["url"] = "https://example.com/x.zip"
	dup := f.add("fixture-connection", KindConnection, "1.0.0", fixturePerms, []byte("y"))
	f.publish(good, badHash, "not an object", badPerm, builtin, offsite, dup)
	g := storeMgr(t, f)

	out := g.storeIndex(t)
	if len(out.Items) != 1 || out.Items[0].ID != "fixture-connection" || out.Items[0].Installed {
		t.Fatalf("items: %+v", out.Items)
	}
	reasons := map[string]string{}
	for _, s := range out.Skipped {
		reasons[s.ID] = s.Reason
	}
	for _, id := range []string{"bad-hash", "bad-perm", "readwise", "offsite", "fixture-connection", ""} {
		if reasons[id] == "" {
			t.Errorf("%q was not reported as skipped: %+v", id, out.Skipped)
		}
	}
	// One GET with the User-Agent and nothing else about the person.
	if len(f.reqs) != 1 {
		t.Fatalf("%d requests", len(f.reqs))
	}
	r := f.reqs[0]
	if r.Method != "GET" || r.URL.RawQuery != "" || r.Header.Get("User-Agent") != "Glossa" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("Referer") != "" {
		t.Fatalf("%s %s %v", r.Method, r.URL, r.Header)
	}
}

func TestStoreIndexFormatAndSizeAreEnforced(t *testing.T) {
	f := newFakeStore(t)
	g := storeMgr(t, f)
	f.mu.Lock()
	f.index = `{"format": 2, "plugins": []}`
	f.mu.Unlock()
	if _, err := g.m.storeIndex(context.Background(), g.env, struct{}{}); err == nil || !strings.Contains(err.Error(), "Update Glossa") {
		t.Fatalf("a newer format: %v", err)
	}
	f.mu.Lock()
	f.index = `{"format": 1, "plugins": [], "pad": "` + strings.Repeat("a", MaxStoreIndexBytes) + `"}`
	f.mu.Unlock()
	if _, err := g.m.storeIndex(context.Background(), g.env, struct{}{}); err == nil {
		t.Fatal("a list over the size limit was read")
	}
	f.onIndex = func(w http.ResponseWriter, r *http.Request) bool { http.Error(w, "no", 500); return true }
	if _, err := g.m.storeIndex(context.Background(), g.env, struct{}{}); err == nil {
		t.Fatal("an error answer was taken as a list")
	}
}

func TestStoreInstallLandsOffAndReviewed(t *testing.T) {
	f := newFakeStore(t)
	e := f.add("fixture-connection", KindConnection, "1.0.0", fixturePerms, fixtureZip(t, "1.0.0", ""))
	f.publish(e)
	g := storeMgr(t, f)

	chk, err := g.m.storeCheck(context.Background(), g.env, StoreParams{ID: "fixture-connection"})
	if err != nil || !chk.OK() || chk.NotReviewed || chk.SHA256 != e["sha256"] || len(chk.Permissions) != len(fixturePerms) {
		t.Fatalf("%+v %v", chk, err)
	}
	if _, err := g.m.storeInstall(context.Background(), g.env, StoreInstallParams{ID: "fixture-connection", SHA256: chk.SHA256}); err == nil {
		t.Fatal("installed without approval")
	}
	if items, _ := os.ReadDir(g.dir); len(items) != 0 {
		t.Fatalf("a check or a refusal left files: %v", items)
	}
	info, err := g.storeInstall("fixture-connection", chk.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	if info.Enabled || info.NotReviewed || info.Version != "1.0.0" {
		t.Fatalf("a store install is reviewed and starts off: %+v", info)
	}
	noStagingLeft(t, g)
	if out := g.storeIndex(t); !out.Items[0].Installed || out.Items[0].Update {
		t.Fatalf("%+v", out.Items[0])
	}
	// The same version again, or the approval of another file, installs nothing.
	if _, err := g.storeInstall("fixture-connection", chk.SHA256); err == nil {
		t.Fatal("reinstalled the version it already has")
	}
}

func TestStoreRefusesWhatDoesNotMatchTheIndex(t *testing.T) {
	good := func(f *fakeStore) []byte { return fixtureZip(t, "1.0.0", "") }
	cases := map[string]func(f *fakeStore, e map[string]any){
		"a wrong hash": func(f *fakeStore, e map[string]any) { e["sha256"] = strings.Repeat("0", 64) },
		"a wrong size": func(f *fakeStore, e map[string]any) { e["size"] = e["size"].(int) + 1 },
		"another file served": func(f *fakeStore, e map[string]any) {
			f.files[strings.TrimPrefix(e["url"].(string), f.srv.URL)] = []byte("not what was reviewed")
		},
		"a different id":        func(f *fakeStore, e map[string]any) { e["id"] = "another-plugin" },
		"a different kind":      func(f *fakeStore, e map[string]any) { e["kind"] = "tool" },
		"a different version":   func(f *fakeStore, e map[string]any) { e["version"] = "1.0.1" },
		"different permissions": func(f *fakeStore, e map[string]any) { e["permissions"] = []string{"items.read"} },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFakeStore(t)
			e := f.add("fixture-connection", KindConnection, "1.0.0", fixturePerms, good(f))
			change(f, e)
			f.publish(e)
			g := storeMgr(t, f)
			id := e["id"].(string)
			if _, err := g.storeInstall(id, e["sha256"].(string)); err == nil {
				t.Fatal("installed")
			} else if !strings.Contains(err.Error(), "nothing was installed") {
				t.Fatalf("the refusal does not say so plainly: %v", err)
			}
			if _, err := g.m.storeCheck(context.Background(), g.env, StoreParams{ID: id}); err == nil {
				t.Fatal("checked a download that does not match")
			}
			if g.m.installed() != nil && len(g.m.installed()) != 0 {
				t.Fatal("something was installed")
			}
			noStagingLeft(t, g)
		})
	}
}

func TestAHashMismatchIsFoundBeforeTheZipIsOpened(t *testing.T) {
	f := newFakeStore(t)
	// A zip with a path outside the folder. Opening it would be refused with another message, so the hash message proves it was not opened.
	evil := zipBytes(t, map[string]string{"../evil.txt": "x", "plugin.json": "{}"})
	e := f.add("fixture-connection", KindConnection, "1.0.0", fixturePerms, evil)
	e["sha256"] = strings.Repeat("a", 64)
	f.publish(e)
	g := storeMgr(t, f)
	_, err := g.storeInstall("fixture-connection", e["sha256"].(string))
	if err == nil || !strings.Contains(err.Error(), "fingerprint") {
		t.Fatalf("%v", err)
	}
}

func TestAnUpdateThatAsksForMoreAsksAgainAndKeepsSettingsSecretAndSwitch(t *testing.T) {
	f := newFakeStore(t)
	v1 := f.add("fixture-connection", KindConnection, "1.0.0", fixturePerms, fixtureZip(t, "1.0.0", ""))
	f.publish(v1)
	g := storeMgr(t, f)
	if _, err := g.storeInstall("fixture-connection", v1["sha256"].(string)); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.enable(context.Background(), g.env, IDParams{ID: "fixture-connection"}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.setSecret(context.Background(), g.env, SecretParams{ID: "fixture-connection", Value: "key-1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := g.m.setSetting(context.Background(), g.env, SetSettingParams{ID: "fixture-connection", Key: "mode", Value: json.RawMessage(`"full"`)}); err != nil {
		t.Fatal(err)
	}

	v2 := f.add("fixture-connection", KindConnection, "1.1.0", append(append([]string{}, fixturePerms...), "net:example.com"), fixtureZip(t, "1.1.0", "net:example.com"))
	f.publish(v2)
	item := g.storeIndex(t).Items[0]
	if !item.Installed || !item.Update || item.InstalledVersion != "1.0.0" || len(item.MorePermissions) != 1 || item.MorePermissions[0] != "Talk to example.com." {
		t.Fatalf("%+v", item)
	}
	chk, err := g.m.storeCheck(context.Background(), g.env, StoreParams{ID: "fixture-connection"})
	if err != nil || !chk.Installed || chk.FromVersion != "1.0.0" || len(chk.MorePerms) != 1 || chk.NotReviewed {
		t.Fatalf("%+v %v", chk, err)
	}
	info, err := g.storeInstall("fixture-connection", chk.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	if info.Version != "1.1.0" || !info.Enabled || info.NotReviewed {
		t.Fatalf("an update keeps its switch and stays reviewed: %+v", info)
	}
	if !slices.Contains(readGranted(t, g.dir), "net:example.com") {
		t.Fatal("the approved permission was not recorded")
	}
	if v, _ := g.keys.Get(SecretName("fixture-connection")); v != "key-1" {
		t.Fatal("the update lost the secret")
	}
	card, err := g.m.card(context.Background(), g.env, IDParams{ID: "fixture-connection"})
	if err != nil {
		t.Fatal(err)
	}
	kept := false
	for _, fl := range card.Fields {
		if fl.ID == "mode" && string(mustJSON(fl.Value)) == `"full"` {
			kept = true
		}
	}
	if !kept {
		t.Fatalf("the update lost the settings: %+v", card.Fields)
	}
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func TestAnEntryThatNeedsANewerGlossaCannotBeInstalled(t *testing.T) {
	old := core.Version
	core.Version = "0.7.0"
	t.Cleanup(func() { core.Version = old })
	f := newFakeStore(t)
	e := f.add("fixture-connection", KindConnection, "1.0.0", fixturePerms, fixtureZip(t, "1.0.0", ""))
	e["minGlossa"] = "0.9.0"
	f.publish(e)
	g := storeMgr(t, f)
	if it := g.storeIndex(t).Items[0]; !it.NeedsNewerGlossa {
		t.Fatalf("%+v", it)
	}
	if _, err := g.storeInstall("fixture-connection", e["sha256"].(string)); err == nil || !strings.Contains(err.Error(), "0.9.0") {
		t.Fatalf("%v", err)
	}
	if len(f.reqsFor("/dl/")) != 0 {
		t.Fatal("downloaded a file this Glossa cannot use")
	}
	// A development build counts as the newest.
	core.Version = "0.0.0-dev"
	if it := g.storeIndex(t).Items[0]; it.NeedsNewerGlossa {
		t.Fatalf("%+v", it)
	}
}

func (f *fakeStore) reqsFor(prefix string) []*http.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []*http.Request
	for _, r := range f.reqs {
		if strings.HasPrefix(r.URL.Path, prefix) {
			out = append(out, r)
		}
	}
	return out
}

func TestARedirectToAHostThatIsNotAllowedIsRefused(t *testing.T) {
	elsewhere := 0
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { elsewhere++; w.Write([]byte("x")) }))
	defer other.Close()
	f := newFakeStore(t)
	zip := fixtureZip(t, "1.0.0", "")
	e := f.add("fixture-connection", KindConnection, "1.0.0", fixturePerms, zip)
	f.publish(e)
	// The download path now redirects to the other server, which is not in the allowed hosts.
	delete(f.files, "/dl/fixture-connection-1.0.0.zip")
	f.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/index.json":
			w.Write([]byte(f.index))
		default:
			http.Redirect(w, r, other.URL+"/anything.zip", http.StatusFound)
		}
	})
	g := storeMgr(t, f)
	_, err := g.storeInstall("fixture-connection", e["sha256"].(string))
	if err == nil || !strings.Contains(err.Error(), "did not go there") {
		t.Fatalf("%v", err)
	}
	if elsewhere != 0 {
		t.Fatal("the other host was asked")
	}
	noStagingLeft(t, g)
	// The same for the list.
	f.srv.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+"/index.json", http.StatusFound)
	})
	if _, err := g.m.storeIndex(context.Background(), g.env, struct{}{}); err == nil || elsewhere != 0 {
		t.Fatalf("%v %d", err, elsewhere)
	}
}

func TestOnlyGitHubHostsAndHTTPSAreAllowedInTheRealConfig(t *testing.T) {
	c := StoreConfig{}
	for _, ok := range []string{"https://raw.githubusercontent.com/x/y/main/index.json", "https://github.com/a/b/releases/download/v1/a.zip", "https://objects.githubusercontent.com/x", "https://release-assets.githubusercontent.com/x"} {
		u, _ := url.Parse(ok)
		if err := c.allowed(u); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"http://github.com/x", "https://example.com/x", "https://github.com.evil.com/x", "https://user@github.com/x", "https://github.com:8443/x", "http://127.0.0.1/x", "https://gist.github.com/x"} {
		u, _ := url.Parse(bad)
		if err := c.allowed(u); err == nil {
			t.Errorf("%s was allowed", bad)
		}
	}
}

func TestTheTestAddressIsOnlyTakenWhenItIsOnThisComputer(t *testing.T) {
	t.Setenv(StoreIndexEnv, "https://evil.example.com/index.json")
	if c := StoreConfigFromEnv(); c.IndexURL != StoreIndexURL || c.AllowHTTP {
		t.Fatalf("%+v", c)
	}
	t.Setenv(StoreIndexEnv, "http://192.168.1.5:80/index.json")
	if c := StoreConfigFromEnv(); c.IndexURL != StoreIndexURL {
		t.Fatalf("%+v", c)
	}
	t.Setenv(StoreIndexEnv, "http://127.0.0.1:5555/index.json")
	c := StoreConfigFromEnv()
	if c.IndexURL != "http://127.0.0.1:5555/index.json" || !c.AllowHTTP {
		t.Fatalf("%+v", c)
	}
	if u, _ := url.Parse("http://127.0.0.1:6666/x"); c.allowed(u) == nil {
		t.Fatal("another port on this computer was allowed")
	}
}
