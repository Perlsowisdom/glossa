package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/connect"
)

// The host's additions for the Any plugin (T49 step 1): a typed address on this computer, buttons and menu
// entries with conditions and actions, per-row choices in a mapping, and what a sync can say beyond counts.

func TestCleanLoopback(t *testing.T) {
	good := map[string]string{
		"127.0.0.1:31310": "127.0.0.1:31310", "localhost:31310": "localhost:31310", "http://127.0.0.1:2046": "127.0.0.1:2046",
		" LOCALHOST:80/ ": "localhost:80", "127.0.0.2:5": "127.0.0.1:5", "[::1]:9": "127.0.0.1:9",
	}
	for in, want := range good {
		got, port, err := CleanLoopback(in)
		if err != nil || got != want || port == 0 {
			t.Errorf("%q: %q %d %v", in, got, port, err)
		}
	}
	notAddress := []string{"", "127.0.0.1", "localhost", "http://", "a b", "127.0.0.1:0", "127.0.0.1:70000", "127.0.0.1:x", "http://u:p@127.0.0.1:5", "127.0.0.1:5/x/y", "127.0.0.1:5?a=1"}
	for _, in := range notAddress {
		if _, _, err := CleanLoopback(in); err != ErrNotAddress {
			t.Errorf("%q should not be an address: %v", in, err)
		}
	}
	for _, in := range []string{"example.com:31310", "192.168.1.5:80", "10.0.0.1:80", "8.8.8.8:53", "http://any.example.org:80"} {
		if _, _, err := CleanLoopback(in); err != ErrNotLocal {
			t.Errorf("%q is not on this computer: %v", in, err)
		}
	}
}

func TestManifestRulesForTheNewFields(t *testing.T) {
	base := func() Manifest {
		m := good()
		m.Permissions = []string{"settings", "sync", "net:loopback:ask"}
		m.Menus = []Menu{{ID: "syncNow", Label: "Sync with It now", Where: []string{"work"}, When: "ready", Action: "sync"}}
		m.Settings = &Card{Fields: []Field{{ID: "address", Type: "loopback", Label: "Address"}}, Buttons: []Button{{ID: "pair", Label: "Pair", When: "notReady"}}}
		return m
	}
	if p := base().Validate(CheckOptions{}); len(p) != 0 {
		t.Fatal(p)
	}
	cases := []struct {
		name string
		edit func(*Manifest)
		want string
	}{
		{"loopback field needs ask", func(m *Manifest) { m.Permissions = []string{"settings", "sync"} }, "net:loopback:ask"},
		{"loopback is per device", func(m *Manifest) { m.Settings.Fields[0].Scope = "library" }, "device"},
		{"sync action needs sync", func(m *Manifest) { m.Permissions = []string{"settings", "net:loopback:ask"} }, "sync permission"},
		{"sync action only in work", func(m *Manifest) { m.Menus[0].Where = []string{"note"} }, "only go in work"},
		{"unknown action", func(m *Manifest) { m.Menus[0].Action = "delete" }, "only \"sync\""},
		{"unknown button condition", func(m *Manifest) { m.Settings.Buttons[0].When = "sometimes" }, "ready or notReady"},
		{"sends with code in it", func(m *Manifest) { m.Sends = "calls any_thing()" }, "plain words"},
	}
	for _, c := range cases {
		m := base()
		c.edit(&m)
		p := strings.Join(m.Validate(CheckOptions{}), " | ")
		if !strings.Contains(p, c.want) {
			t.Errorf("%s: %q", c.name, p)
		}
	}
	if got := DescribePerm("net:loopback:ask"); !strings.Contains(got, "address you type") {
		t.Fatal(got)
	}
}

// A small plugin that reaches whatever address it was allowed. body is the code of its sync handler.
func addressPlugin(body string) map[string]string {
	m := `{"id":"addr-test","name":"Address test","version":"1.0.0","author":"Glossa tests","licence":"MIT","minGlossa":"0.7.0","apiVersion":1,
	"kind":"connection","main":"main.js","description":"Tests the typed address.","permissions":["settings","sync","net:loopback:ask"],
	"menus":[{"id":"sync","label":"Sync with it now","where":["work"],"when":"ready","action":"sync"}],
	"settings":{"fields":[{"id":"address","type":"loopback","label":"Address of the program"},{"id":"paired","type":"checkbox","label":"Paired","hidden":true}],
	"buttons":[{"id":"pair","label":"Pair","when":"notReady"},{"id":"unpair","label":"Unpair","when":"ready"},{"id":"plain","label":"Always"}]}}`
	code := `glossa.register({
	  async ready() { return (await glossa.settings.get("paired")) === true; },
	  async button(c) { if (c.id === "pair") { await glossa.settings.set("paired", true); glossa.ui.stateChanged(); } if (c.id === "unpair") { await glossa.settings.set("paired", false); glossa.ui.stateChanged(); } },
	  async menu(c) {
	    const a = await glossa.settings.get("address");
	    const r = await glossa.net.fetch("http://" + (a || "127.0.0.1:1") + "/hello");
	    glossa.ui.notice("It said " + r.body);
	  },
	  async sync(c) {
	    ` + body + `
	  },
	});`
	return map[string]string{"plugin.json": m, "main.js": code}
}

func freeServer(t *testing.T) (port int, hits *int) {
	t.Helper()
	n := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { n++; fmt.Fprint(w, "hi") }))
	t.Cleanup(srv.Close)
	_, p, _ := net.SplitHostPort(srv.Listener.Addr().String())
	fmt.Sscan(p, &port)
	return port, &n
}

func TestTheTypedAddressOpensOnePortAndNothingElse(t *testing.T) {
	g := newMgr(t, nil)
	g.m.Net = NetConfig{Rate: 1000, Burst: 1000}
	port, hits := freeServer(t)
	other, otherHits := freeServer(t)
	zip := zipOf(t, addressPlugin("return {};"))
	var chk CheckOut
	if err := g.run(t, "plugin.check_file", PathParams{Path: zip}, &chk); err != nil || !chk.OK() {
		t.Fatalf("%v %+v", err, chk.Problems)
	}
	if !strings.Contains(strings.Join(chk.Permissions, " "), "address you type") {
		t.Fatal(chk.Permissions)
	}
	if err := g.run(t, "plugin.install", InstallParams{Path: zip, Approved: true}, nil); err != nil {
		t.Fatal(err)
	}
	g.run(t, "plugin.enable", IDParams{ID: "addr-test"}, nil)
	ask := func() (CallOut, error) {
		var out CallOut
		err := g.run(t, "plugin.invoke", InvokeParams{ID: "addr-test", Handler: "menu", Arg: map[string]any{"id": "sync"}}, &out)
		return out, err
	}
	// Nothing typed yet: no port is open, and the plugin hears why.
	if _, err := ask(); err == nil || !strings.Contains(err.Error(), "didn't ask to talk to a program on port 1") {
		t.Fatal(err)
	}
	set := func(v string) (CardOut, error) {
		var c CardOut
		raw, _ := json.Marshal(v)
		return c, g.run(t, "plugin.set_setting", SetSettingParams{ID: "addr-test", Key: "address", Value: raw}, &c)
	}
	// An address that is not on this computer is refused, and nothing opens.
	for _, bad := range []string{"example.com:80", "10.1.2.3:80", "garbage"} {
		if _, err := set(bad); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	if _, err := set(fmt.Sprintf("localhost:%d", port)); err != nil {
		t.Fatal(err)
	}
	out, err := ask()
	if err != nil || len(out.Notices) != 1 || out.Notices[0] != "It said hi" || *hits != 1 {
		t.Fatalf("%v %+v hits=%d", err, out, *hits)
	}
	c, _ := set(fmt.Sprintf("http://127.0.0.1:%d", port))
	if v := c.Fields[0].Value; v != fmt.Sprintf("127.0.0.1:%d", port) {
		t.Fatal("not saved cleaned:", v)
	}
	e, _ := g.m.load("addr-test")
	if got := e.grantedNow(); !slices.Contains(got, fmt.Sprintf("net:loopback:%d", port)) || slices.Contains(got, fmt.Sprintf("net:loopback:%d", other)) {
		t.Fatal(got)
	}
	// Typing another address opens that port and closes the first.
	set(fmt.Sprintf("127.0.0.1:%d", other))
	if _, err := ask(); err != nil || *otherHits != 1 {
		t.Fatalf("the newly typed port did not open: %v", err)
	}
	if got, _ := g.m.load("addr-test"); slices.Contains(got.grantedNow(), fmt.Sprintf("net:loopback:%d", port)) {
		t.Fatal("the old port stayed open")
	}
	// An update of the plugin keeps the typed port.
	if err := g.run(t, "plugin.install", InstallParams{Path: zip, Approved: true}, nil); err != nil {
		t.Fatal(err)
	}
	if got, _ := g.m.load("addr-test"); got.State.AskedPort != other {
		t.Fatal("the update forgot the typed port")
	}
	// Clearing closes it again.
	set("")
	if _, err := ask(); err == nil {
		t.Fatal("a cleared address left a port open")
	}
}

func TestAPluginCannotTypeItsOwnAddress(t *testing.T) {
	g := newMgr(t, nil)
	files := addressPlugin("return {};")
	files["main.js"] = strings.Replace(files["main.js"], `async button(c) {`, `async button(c) { if (c.id === "plain") { await glossa.settings.set("address", "127.0.0.1:5"); return; }`, 1)
	if err := g.run(t, "plugin.install", InstallParams{Path: zipOf(t, files), Approved: true}, nil); err != nil {
		t.Fatal(err)
	}
	g.run(t, "plugin.enable", IDParams{ID: "addr-test"}, nil)
	err := g.run(t, "plugin.invoke", InvokeParams{ID: "addr-test", Handler: "button", Arg: map[string]any{"id": "plain"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "Only the person can type that address") {
		t.Fatal(err)
	}
}

func TestButtonsAndMenuEntriesFollowReadyAndCarryTheirAction(t *testing.T) {
	g := newMgr(t, nil)
	if err := g.run(t, "plugin.install", InstallParams{Path: zipOf(t, addressPlugin("return {};")), Approved: true}, nil); err != nil {
		t.Fatal(err)
	}
	g.run(t, "plugin.enable", IDParams{ID: "addr-test"}, nil)
	labels := func() string {
		var c CardOut
		if err := g.run(t, "plugin.card", IDParams{ID: "addr-test"}, &c); err != nil {
			t.Fatal(err)
		}
		var ls []string
		for _, b := range c.Buttons {
			ls = append(ls, b.Label)
		}
		return strings.Join(ls, "|")
	}
	menu := func() []MenuEntry {
		var out MenuOut
		g.run(t, "plugin.menu", MenuParams{Where: "work"}, &out)
		return out.Entries
	}
	if got := labels(); got != "Pair|Always" || len(menu()) != 0 {
		t.Fatal(got, menu())
	}
	if err := g.run(t, "plugin.invoke", InvokeParams{ID: "addr-test", Handler: "button", Arg: map[string]any{"id": "pair"}}, nil); err != nil {
		t.Fatal(err)
	}
	if got := labels(); got != "Unpair|Always" {
		t.Fatal(got)
	}
	if m := menu(); len(m) != 1 || m[0].Action != "sync" {
		t.Fatalf("%+v", m)
	}
}

func TestAMappingRowCanOfferItsOwnChoices(t *testing.T) {
	spec := `{"title":"Properties","fields":[{"id":"map","type":"mapping","label":"Properties","emptyLabel":"Leave empty",
	"rows":[{"id":"a","label":"Passages","options":[{"value":"passages","label":"Passages"}]},{"id":"b","label":"Due","options":[{"value":"created","label":"Created"},{"value":"updated","label":"Updated"}]}]}]}`
	d, err := ParseDialog([]byte(spec))
	if err != nil || d.Fields[0].EmptyLabel != "Leave empty" || len(d.Fields[0].Rows[1].Options) != 2 {
		t.Fatalf("%v %+v", err, d)
	}
	for name, bad := range map[string]string{
		"no options anywhere":       `{"title":"T","fields":[{"id":"m","type":"mapping","label":"M","rows":[{"id":"a","label":"A"}]}]}`,
		"jargon in a row option":    `{"title":"T","fields":[{"id":"m","type":"mapping","label":"M","rows":[{"id":"a","label":"A","options":[{"value":"x","label":"snake_case"}]}]}]}`,
		"jargon in the empty label": `{"title":"T","fields":[{"id":"m","type":"mapping","label":"M","emptyLabel":"no_thing","options":[{"value":"x","label":"X"}],"rows":[{"id":"a","label":"A"}]}]}`,
	} {
		if _, err := ParseDialog([]byte(bad)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestASyncCanSkipRemoveAndSayWhatChanged(t *testing.T) {
	g := newMgr(t, nil)
	files := addressPlugin(`if (c.reason === "start") return { skipped: "Any wasn't open when Glossa started." };
	    return { checked: 3, updatedThere: 1, updatedHere: 1, changed: [{ kind: "note", itemId: "n1" }],
	      conflicts: [{ kind: "note", itemId: "n2", title: "Gone page", glossaExcerpt: "mine", theirsExcerpt: "Page removed in Any", removed: true }] };`)
	if err := g.run(t, "plugin.install", InstallParams{Path: zipOf(t, files), Approved: true}, nil); err != nil {
		t.Fatal(err)
	}
	g.run(t, "plugin.enable", IDParams{ID: "addr-test"}, nil)
	s := pluginSyncer{g.m, "addr-test"}
	ctx := context.Background()
	out, err := s.Sync(ctx, g.env, connect.SyncStart)
	if err != nil || out.Skipped != "Any wasn't open when Glossa started." || out.Checked != 0 {
		t.Fatalf("%v %+v", err, out)
	}
	out, err = s.Sync(ctx, g.env, connect.SyncNow)
	if err != nil || out.Skipped != "" || out.UpdatedHere != 1 || len(out.Changed) != 1 || out.Changed[0].ItemID != "n1" || len(out.Conflicts) != 1 || !out.Conflicts[0].Removed {
		t.Fatalf("%v %+v", err, out)
	}
}
