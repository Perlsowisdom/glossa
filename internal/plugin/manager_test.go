package plugin

import (
	"archive/zip"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/connect"
	"github.com/Perlsowisdom/glossa/internal/document"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
)

type mgr struct {
	m    *Manager
	reg  *command.Registry
	env  *command.Env
	keys *secrets.Memory
	dir  string
}

func newMgr(t *testing.T, builtin fstest.MapFS) *mgr {
	t.Helper()
	reg := command.NewRegistry()
	core.Register(reg)
	document.Register(reg)
	keys := secrets.NewMemory()
	dir := t.TempDir()
	var fsys = builtin
	m := NewManager(dir, keys, reg, fsys)
	m.Limits = fastLimits()
	t.Cleanup(m.Close)
	return &mgr{m: m, reg: reg, env: &command.Env{Store: openStore(t)}, keys: keys, dir: dir}
}

func (g *mgr) run(t *testing.T, id string, params any, out any) error {
	t.Helper()
	raw, _ := json.Marshal(params)
	var res any
	var err error
	switch id {
	case "plugin.list":
		res, err = g.m.list(context.Background(), g.env, struct{}{})
	case "plugin.check_file":
		res, err = g.m.checkFile(context.Background(), g.env, params.(PathParams))
	case "plugin.install":
		res, err = g.m.install(context.Background(), g.env, params.(InstallParams))
	case "plugin.add_back":
		res, err = g.m.addBack(context.Background(), g.env, params.(IDParams))
	case "plugin.enable":
		res, err = g.m.enable(context.Background(), g.env, params.(IDParams))
	case "plugin.disable":
		res, err = g.m.disable(context.Background(), g.env, params.(IDParams))
	case "plugin.remove":
		res, err = g.m.remove(context.Background(), g.env, params.(RemoveParams))
	case "plugin.card":
		res, err = g.m.card(context.Background(), g.env, params.(IDParams))
	case "plugin.set_secret":
		res, err = g.m.setSecret(context.Background(), g.env, params.(SecretParams))
	case "plugin.set_setting":
		res, err = g.m.setSetting(context.Background(), g.env, params.(SetSettingParams))
	case "plugin.menu":
		res, err = g.m.menu(context.Background(), g.env, params.(MenuParams))
	case "plugin.invoke":
		res, err = g.m.invoke(context.Background(), g.env, params.(InvokeParams))
	case "plugin.reply":
		res, err = g.m.reply(context.Background(), g.env, params.(ReplyParams))
	default:
		t.Fatal("unknown " + id + string(raw))
	}
	if err != nil {
		return err
	}
	if out != nil {
		b, _ := json.Marshal(res)
		return json.Unmarshal(b, out)
	}
	return nil
}

const fixtureDir = "testdata/fixture-connection"

func zipOf(t *testing.T, files map[string]string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "p.zip")
	f, _ := os.Create(p)
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	zw.Close()
	f.Close()
	return p
}

func fixtureFiles(t *testing.T) map[string]string {
	out := map[string]string{}
	for _, n := range []string{"plugin.json", "main.js"} {
		b, err := os.ReadFile(filepath.Join(fixtureDir, n))
		if err != nil {
			t.Fatal(err)
		}
		out[n] = string(b)
	}
	return out
}

func TestInstallFromAFolderAsksOnceAndStartsOff(t *testing.T) {
	g := newMgr(t, nil)
	var chk CheckOut
	if err := g.run(t, "plugin.check_file", PathParams{Path: fixtureDir}, &chk); err != nil {
		t.Fatal(err)
	}
	if !chk.OK() || !chk.NotReviewed || chk.Installed || len(chk.Permissions) != 6 || !strings.Contains(chk.Permissions[1], "can't delete anything") {
		t.Fatalf("%+v", chk)
	}
	// Checking installs nothing.
	var l ListOut
	g.run(t, "plugin.list", nil, &l)
	if len(l.Installed) != 0 {
		t.Fatal("check installed something")
	}
	// Without the person's yes, nothing is installed.
	if err := g.run(t, "plugin.install", InstallParams{Path: fixtureDir}, nil); err == nil || !strings.Contains(err.Error(), "agree") {
		t.Fatal(err)
	}
	var info Info
	if err := g.run(t, "plugin.install", InstallParams{Path: fixtureDir, Approved: true}, &info); err != nil {
		t.Fatal(err)
	}
	if info.Enabled || !info.NotReviewed || info.BuiltIn || info.Kind != KindConnection || !info.CanSyncOrOff() {
		t.Fatalf("%+v", info)
	}
	// Installed under the data folder, not the library, with its files.
	for _, f := range []string{"plugin.json", "main.js", "install.json"} {
		if _, err := os.Stat(filepath.Join(g.dir, "fixture-connection", f)); err != nil {
			t.Fatal(err)
		}
	}
	// Nothing runs while it is off.
	if err := g.run(t, "plugin.invoke", InvokeParams{ID: "fixture-connection", Handler: "button", Arg: map[string]any{"id": "check"}}, nil); err == nil || !strings.Contains(err.Error(), "turned off") {
		t.Fatal(err)
	}
}

// CanSyncOrOff: CanSync is false while a plugin is off.
func (i Info) CanSyncOrOff() bool { return !i.CanSync }

func installFixture(t *testing.T, g *mgr) {
	t.Helper()
	if err := g.run(t, "plugin.install", InstallParams{Path: fixtureDir, Approved: true}, nil); err != nil {
		t.Fatal(err)
	}
	if err := g.run(t, "plugin.enable", IDParams{ID: "fixture-connection"}, nil); err != nil {
		t.Fatal(err)
	}
}

func TestMenuEntriesAppearOnlyWhenReadyAndRefreshWhenTheStateChanges(t *testing.T) {
	g := newMgr(t, nil)
	installFixture(t, g)
	labels := func(where string) string {
		var out MenuOut
		if err := g.run(t, "plugin.menu", MenuParams{Where: where}, &out); err != nil {
			t.Fatal(err)
		}
		var ls []string
		for _, e := range out.Entries {
			ls = append(ls, e.Label)
		}
		return strings.Join(ls, "|")
	}
	if got := labels("note"); got != "" {
		t.Fatal("the entry shows before the plugin is ready:", got)
	}
	if got := labels("work"); got != "Fixture tools" {
		t.Fatal(got)
	}
	var changed []string
	g.m.Emit = func(ev string, data any) { changed = append(changed, ev) }
	if err := g.run(t, "plugin.set_secret", SecretParams{ID: "fixture-connection", Value: "k-12345"}, nil); err != nil {
		t.Fatal(err)
	}
	if len(changed) == 0 {
		t.Fatal("the interface was not told")
	}
	if got := labels("note"); got != "Send to Fixture" {
		t.Fatal(got)
	}
	if got := labels("work"); got != "Fixture tools|Map fields…" {
		t.Fatal(got)
	}
	if got := labels("sermon"); got != "Send to Fixture" {
		t.Fatal(got)
	}
	// Turning it off removes its entries at once.
	g.run(t, "plugin.disable", IDParams{ID: "fixture-connection"}, nil)
	if got := labels("note") + labels("work"); got != "" {
		t.Fatal(got)
	}
}

func TestReadyIsCachedUntilTheStateChanges(t *testing.T) {
	g := newMgr(t, nil)
	installFixture(t, g)
	g.keys.Set(SecretName("fixture-connection"), "k") // changed behind the plugin's back
	var out MenuOut
	g.run(t, "plugin.menu", MenuParams{Where: "note"}, &out) // asked: ready
	if len(out.Entries) != 1 {
		t.Fatal(out)
	}
	g.keys.Delete(SecretName("fixture-connection"))
	g.run(t, "plugin.menu", MenuParams{Where: "note"}, &out)
	if len(out.Entries) != 1 {
		t.Fatal("ready() was asked again without a change")
	}
	g.m.invalidate("fixture-connection")
	g.run(t, "plugin.menu", MenuParams{Where: "note"}, &out)
	if len(out.Entries) != 0 {
		t.Fatal("ready() was not asked again after a change")
	}
}

func TestCardFieldsStatusAndKeysNeverShown(t *testing.T) {
	g := newMgr(t, nil)
	installFixture(t, g)
	var c CardOut
	if err := g.run(t, "plugin.card", IDParams{ID: "fixture-connection"}, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Fields) != 2 || c.Fields[0].Set || len(c.Buttons) != 1 || len(c.Status) != 1 || c.Status[0].Text != "No key yet." {
		t.Fatalf("%+v", c)
	}
	g.run(t, "plugin.set_secret", SecretParams{ID: "fixture-connection", Value: "sk-top-secret"}, &c)
	if !c.Fields[0].Set || c.Status[0].Text != "A key is saved." {
		t.Fatalf("%+v", c)
	}
	b, _ := json.Marshal(c)
	if strings.Contains(string(b), "sk-top-secret") {
		t.Fatal("the key is in the card")
	}
	if err := g.run(t, "plugin.set_setting", SetSettingParams{ID: "fixture-connection", Key: "mode", Value: json.RawMessage(`"full"`)}, &c); err != nil || c.Fields[1].Value != "full" {
		t.Fatalf("%v %+v", err, c)
	}
	if err := g.run(t, "plugin.set_setting", SetSettingParams{ID: "fixture-connection", Key: "mode", Value: json.RawMessage(`"nope"`)}, nil); err == nil {
		t.Fatal("a choice that is not offered was accepted")
	}
	if err := g.run(t, "plugin.set_setting", SetSettingParams{ID: "fixture-connection", Key: "apiKey", Value: json.RawMessage(`"x"`)}, nil); err == nil {
		t.Fatal("a key went through set_setting")
	}
	if err := g.run(t, "plugin.set_setting", SetSettingParams{ID: "fixture-connection", Key: "undeclared", Value: json.RawMessage(`1`)}, nil); err == nil {
		t.Fatal("an undeclared setting was accepted")
	}
}

func TestMenuInvokeWithNoticeAndAFieldMappingDialog(t *testing.T) {
	g := newMgr(t, nil)
	installFixture(t, g)
	note, err := g.reg.Run(context.Background(), g.env, "note.create", json.RawMessage(`{"title":"A note","body":"Text"}`))
	if err != nil {
		t.Fatal(err)
	}
	id := note.(core.Note).ID
	var out CallOut
	err = g.run(t, "plugin.invoke", InvokeParams{ID: "fixture-connection", Handler: "menu", Arg: map[string]any{"id": "send", "where": "note", "itemId": id}}, &out)
	if err != nil || !out.Done || len(out.Notices) != 1 || out.Notices[0] != "Sent A note to Fixture" {
		t.Fatalf("%v %+v", err, out)
	}
	if l, _ := (StoreLinks{Store: g.env.Store}).Get(context.Background(), "device", "fixture-connection", "note", id); l == nil || l.OutsideID != "out-"+id {
		t.Fatalf("link: %+v", l)
	}
	// A dialog with a field-mapping list.
	if err := g.run(t, "plugin.invoke", InvokeParams{ID: "fixture-connection", Handler: "menu", Arg: map[string]any{"id": "map", "where": "work"}}, &out); err == nil {
		// ready needs a key only for the menu; invoking directly works without it
	} else {
		t.Fatal(err)
	}
	if out.Done || out.Dialog == nil || out.Call == "" {
		t.Fatalf("%+v", out)
	}
	var mapping *DialogField
	for i, f := range out.Dialog.Spec.Fields {
		if f.Type == "mapping" {
			mapping = &out.Dialog.Spec.Fields[i]
		}
	}
	if mapping == nil || len(mapping.Rows) != 2 || len(mapping.Options) != 3 || out.Dialog.Spec.OK != "Save mapping" {
		t.Fatalf("%+v", out.Dialog)
	}
	err = g.run(t, "plugin.reply", ReplyParams{Call: out.Call, Dialog: out.Dialog.ID, Values: json.RawMessage(`{"type":"page","fields":{"name":"title","notes":"body"}}`)}, &out)
	if err != nil || !out.Done || len(out.Notices) != 1 || out.Notices[0] != "Mapping saved: title and body" {
		t.Fatalf("%v %+v", err, out)
	}
	// Closing without answering gives the plugin null.
	g.run(t, "plugin.invoke", InvokeParams{ID: "fixture-connection", Handler: "menu", Arg: map[string]any{"id": "map", "where": "work"}}, &out)
	g.run(t, "plugin.reply", ReplyParams{Call: out.Call, Dialog: out.Dialog.ID}, &out)
	if !out.Done || !strings.Contains(string(out.Result), `"saved":false`) {
		t.Fatalf("%+v", out)
	}
	// An entry the plugin did not declare is refused.
	if err := g.run(t, "plugin.invoke", InvokeParams{ID: "fixture-connection", Handler: "menu", Arg: map[string]any{"id": "nothing"}}, nil); err == nil {
		t.Fatal("an undeclared entry ran")
	}
}

func TestRemoveAsksAboutLinksAndKeepsNotes(t *testing.T) {
	for _, keep := range []bool{true, false} {
		g := newMgr(t, nil)
		installFixture(t, g)
		g.run(t, "plugin.set_secret", SecretParams{ID: "fixture-connection", Value: "key-1"}, nil)
		g.run(t, "plugin.set_setting", SetSettingParams{ID: "fixture-connection", Key: "mode", Value: json.RawMessage(`"full"`)}, nil)
		n, _ := g.reg.Run(context.Background(), g.env, "note.create", json.RawMessage(`{"title":"Mine","body":"x"}`))
		id := n.(core.Note).ID
		g.run(t, "plugin.invoke", InvokeParams{ID: "fixture-connection", Handler: "menu", Arg: map[string]any{"id": "send", "where": "note", "itemId": id}}, nil)
		var res RemoveOut
		k := keep
		if err := g.run(t, "plugin.remove", RemoveParams{ID: "fixture-connection", KeepLinks: &k}, &res); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(g.dir, "fixture-connection")); err == nil {
			t.Fatal("its code is still there")
		}
		if _, err := g.keys.Get(SecretName("fixture-connection")); err == nil {
			t.Fatal("its key is still there")
		}
		if v, _ := (StoreSettings{Store: g.env.Store}).Load(context.Background(), "fixture-connection", "device"); len(v) != 0 {
			t.Fatal("its settings are still there")
		}
		links, _ := (StoreLinks{Store: g.env.Store}).CountLinks(context.Background(), "fixture-connection")
		if keep && (links != 1 || res.LinksKept != 1) || !keep && (links != 0 || res.LinksRemoved != 1) {
			t.Fatalf("keep=%v links=%d %+v", keep, links, res)
		}
		if got, err := g.reg.Run(context.Background(), g.env, "note.get", json.RawMessage(`{"id":"`+id+`"}`)); err != nil || got.(core.Note).Title != "Mine" {
			t.Fatal("the note did not stay", err)
		}
	}
}

func TestIncludedPluginsAreAddedBackWithNoDownload(t *testing.T) {
	var fixture = fstest.MapFS{}
	for name, body := range fixtureFiles(t) {
		body = strings.Replace(body, `"fixture-connection"`, `"readwise"`, 1)
		fixture["readwise/"+name] = &fstest.MapFile{Data: []byte(body)}
	}
	g := newMgr(t, fixture)
	var l ListOut
	// The first time the library is used, what ships with Glossa is installed, turned off, with no download.
	g.run(t, "plugin.list", nil, &l)
	if len(l.Installed) != 1 || len(l.Included) != 0 || l.Installed[0].ID != "readwise" || !l.Installed[0].BuiltIn || l.Installed[0].NotReviewed || l.Installed[0].Enabled {
		t.Fatalf("%+v", l)
	}
	// Removed, it stays removed (also after a restart) and is offered for adding back.
	g.run(t, "plugin.remove", RemoveParams{ID: "readwise"}, nil)
	g.run(t, "plugin.list", nil, &l)
	if len(l.Installed) != 0 || len(l.Included) != 1 || l.Included[0].ID != "readwise" {
		t.Fatalf("%+v", l)
	}
	restarted := NewManager(g.dir, g.keys, g.reg, fixture)
	t.Cleanup(restarted.Close)
	if out, err := restarted.list(context.Background(), g.env, struct{}{}); err != nil || len(out.Installed) != 0 || len(out.Included) != 1 {
		t.Fatalf("a removed plugin came back by itself: %v %+v", err, out)
	}
	var info Info
	if err := g.run(t, "plugin.add_back", IDParams{ID: "readwise"}, &info); err != nil {
		t.Fatal(err)
	}
	if !info.BuiltIn || info.NotReviewed || info.Enabled {
		t.Fatalf("%+v", info)
	}
	g.run(t, "plugin.list", nil, &l)
	if len(l.Installed) != 1 || len(l.Included) != 0 {
		t.Fatalf("%+v", l)
	}
	g.run(t, "plugin.remove", RemoveParams{ID: "readwise"}, nil)
	g.run(t, "plugin.list", nil, &l)
	if len(l.Included) != 1 {
		t.Fatal("it cannot be added back after removing")
	}
	if err := g.run(t, "plugin.add_back", IDParams{ID: "other"}, nil); err == nil {
		t.Fatal("added back something that does not come with Glossa")
	}
	// A plugin from a file may not take a built-in id.
	files := fixtureFiles(t)
	files["plugin.json"] = strings.Replace(files["plugin.json"], `"fixture-connection"`, `"readwise"`, 1)
	var chk CheckOut
	g.run(t, "plugin.check_file", PathParams{Path: zipOf(t, files)}, &chk)
	if chk.OK() || !has(chk.Problems, "comes with Glossa") {
		t.Fatalf("%+v", chk.Problems)
	}
}

func TestInstallFromAZipAndUpdatesThatAskForMoreAskAgain(t *testing.T) {
	g := newMgr(t, nil)
	files := fixtureFiles(t)
	var chk CheckOut
	g.run(t, "plugin.check_file", PathParams{Path: zipOf(t, files)}, &chk)
	if !chk.OK() {
		t.Fatal(chk.Problems)
	}
	// A zip with everything inside one folder works too.
	nested := map[string]string{}
	for k, v := range files {
		nested["fixture-connection/"+k] = v
	}
	var info Info
	if err := g.run(t, "plugin.install", InstallParams{Path: zipOf(t, nested), Approved: true}, &info); err != nil || info.ID != "fixture-connection" {
		t.Fatal(err, info)
	}
	g.run(t, "plugin.enable", IDParams{ID: "fixture-connection"}, nil)
	// Version 1.1.0 asks for a host too.
	up := map[string]string{"main.js": files["main.js"], "plugin.json": strings.Replace(strings.Replace(files["plugin.json"], `"1.0.0"`, `"1.1.0"`, 1), `"sync"]`, `"sync", "net:example.com"]`, 1)}
	g.run(t, "plugin.check_file", PathParams{Path: zipOf(t, up)}, &chk)
	if !chk.OK() || !chk.Installed || chk.FromVersion != "1.0.0" || len(chk.MorePerms) != 1 || chk.MorePerms[0] != "Talk to example.com." {
		t.Fatalf("%+v", chk)
	}
	if err := g.run(t, "plugin.install", InstallParams{Path: zipOf(t, up), Approved: true}, &info); err != nil {
		t.Fatal(err)
	}
	if info.Version != "1.1.0" || !info.Enabled {
		t.Fatalf("an update keeps its switch: %+v", info)
	}
	if !slices.Contains(readGranted(t, g.dir), "net:example.com") {
		t.Fatal("the new permission was not recorded")
	}
	// A plugin with problems is not installed.
	bad := map[string]string{"main.js": "(", "plugin.json": files["plugin.json"]}
	if err := g.run(t, "plugin.install", InstallParams{Path: zipOf(t, bad), Approved: true}, nil); err == nil {
		t.Fatal("installed code that does not load")
	}
}

func readGranted(t *testing.T, dir string) []string {
	var st installState
	if err := readJSON(filepath.Join(dir, "fixture-connection", "install.json"), &st); err != nil {
		t.Fatal(err)
	}
	return st.Granted
}

func TestOnlyApprovedPermissionsAreGranted(t *testing.T) {
	g := newMgr(t, nil)
	installFixture(t, g)
	// Someone edits plugin.json afterwards to ask for more: the runtime still gets what was approved.
	p := filepath.Join(g.dir, "fixture-connection", "plugin.json")
	b, _ := os.ReadFile(p)
	os.WriteFile(p, []byte(strings.Replace(string(b), `"sync"]`, `"sync", "folder"]`, 1)), 0o644)
	g.m.stop("fixture-connection")
	rt, err := g.m.runtime(g.env, "fixture-connection")
	if err != nil {
		t.Fatal(err)
	}
	if rt.perms.Has(PermFolder) {
		t.Fatal("a permission nobody approved was granted")
	}
}

func TestAStoppedPluginStaysStoppedUntilTurnedOffAndOn(t *testing.T) {
	g := newMgr(t, nil)
	files := fixtureFiles(t)
	files["main.js"] = `glossa.register({ async button() { for (;;) {} }, async status() { return []; } });`
	if err := g.run(t, "plugin.install", InstallParams{Path: zipOf(t, files), Approved: true}, nil); err != nil {
		t.Fatal(err)
	}
	g.run(t, "plugin.enable", IDParams{ID: "fixture-connection"}, nil)
	err := g.run(t, "plugin.invoke", InvokeParams{ID: "fixture-connection", Handler: "button", Arg: map[string]any{"id": "check"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "Stopped: took too long") {
		t.Fatal(err)
	}
	var l ListOut
	g.run(t, "plugin.list", nil, &l)
	if l.Installed[0].Status != "stopped" || l.Installed[0].StatusText != StatusStopped {
		t.Fatalf("%+v", l.Installed[0])
	}
	g.run(t, "plugin.disable", IDParams{ID: "fixture-connection"}, nil)
	if err := g.run(t, "plugin.enable", IDParams{ID: "fixture-connection"}, nil); err != nil {
		t.Fatal(err)
	}
	l = ListOut{}
	g.run(t, "plugin.list", nil, &l)
	if l.Installed[0].Status != "" {
		t.Fatalf("%+v", l.Installed[0])
	}
}

func TestUnzipSafety(t *testing.T) {
	dest := t.TempDir()
	cases := map[string]map[string]string{
		"parent path":   {"../evil.txt": "x"},
		"absolute":      {"/evil.txt": "x"},
		"drive":         {"C:/evil.txt": "x"},
		"backslash":     {"a\\..\\evil.txt": "x"},
		"nested parent": {"a/../../evil.txt": "x"},
	}
	for name, files := range cases {
		if err := UnzipSafely(zipOf(t, files), dest); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dest), "evil.txt")); err == nil {
		t.Fatal("a file was written outside")
	}
	// Too many files.
	many := map[string]string{}
	for i := 0; i < MaxFiles+5; i++ {
		many[filepath.ToSlash(filepath.Join("d", string(rune('a'+i%26))+strings.Repeat("x", i/26)+".txt"))] = "x"
	}
	if err := UnzipSafely(zipOf(t, many), t.TempDir()); err == nil {
		t.Error("too many files were accepted")
	}
	// Too big.
	if err := UnzipSafely(zipOf(t, map[string]string{"big.txt": strings.Repeat("a", MaxFileBytes+1)}), t.TempDir()); err == nil {
		t.Error("a huge file was accepted")
	}
	// A link inside the zip.
	p := filepath.Join(t.TempDir(), "l.zip")
	f, _ := os.Create(p)
	zw := zip.NewWriter(f)
	hdr := &zip.FileHeader{Name: "link"}
	hdr.SetMode(os.ModeSymlink | 0o777)
	w, _ := zw.CreateHeader(hdr)
	w.Write([]byte("/etc/passwd"))
	zw.Close()
	f.Close()
	if err := UnzipSafely(p, t.TempDir()); err == nil || !strings.Contains(err.Error(), "link") {
		t.Errorf("a link was accepted: %v", err)
	}
	// A good one.
	ok := t.TempDir()
	if err := UnzipSafely(zipOf(t, map[string]string{"plugin.json": "{}", "sub/a.js": "x"}), ok); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(ok, "sub", "a.js")); err != nil {
		t.Fatal(err)
	}
}

func TestACopiedFolderWithALinkIsRefused(t *testing.T) {
	src := t.TempDir()
	os.WriteFile(filepath.Join(src, "plugin.json"), []byte("{}"), 0o644)
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(src, "link")); err != nil {
		t.Skip("cannot make a link here")
	}
	if err := CopyFolder(src, t.TempDir()); err == nil {
		t.Fatal("a folder with a link was copied")
	}
}

func TestAPluginSyncHandlerJoinsTheSharedRunner(t *testing.T) {
	g := newMgr(t, nil)
	installFixture(t, g)
	g.m.stop("fixture-connection")
	reg := command.NewRegistry()
	svc := connect.Register(reg, g.keys)
	svc.AddSyncProvider(g.m.SyncSources)
	g.m.reg = reg
	g.m.mu.Lock()
	g.m.ready = map[string]bool{}
	g.m.mu.Unlock()
	run := func(id string, p any) (any, error) {
		raw, _ := json.Marshal(p)
		return reg.Run(context.Background(), g.env, id, raw)
	}
	// Not ready: no key yet, so Sync now says so, and the start of a session skips it.
	if _, err := run("connect.sync.now", map[string]string{"id": "fixture-connection"}); err == nil || !strings.Contains(err.Error(), "not ready") {
		t.Fatal(err)
	}
	if out, _ := run("connect.sync.start", nil); len(out.(connect.StartOut).Runs) != 0 {
		t.Fatal("synced a plugin that is not ready")
	}
	g.run(t, "plugin.set_secret", SecretParams{ID: "fixture-connection", Value: "k"}, nil)
	out, err := run("connect.sync.now", map[string]string{"id": "fixture-connection"})
	if err != nil {
		t.Fatal(err)
	}
	r := out.(connect.SyncRun)
	if r.Message != "Synced 12 with Fixture connection: 3 updated there, 2 updated here, 1 needs you" || len(r.Conflicts) != 1 || r.Conflicts[0].Title != "A note that changed twice" {
		t.Fatalf("%+v", r)
	}
	if _, err := run("connect.sync.resolve", connect.ResolveParams{ID: "fixture-connection", Kind: "note", ItemID: "note-conflict", Choice: "theirs"}); err != nil {
		t.Fatal(err)
	}
	vals, _ := (StoreSettings{Store: g.env.Store}).Load(context.Background(), "fixture-connection", "device")
	if string(vals["lastChoice"]) != `"theirs"` {
		t.Fatalf("the plugin was not told the choice: %v", vals)
	}
}

func TestAllOffRunsNoPluginAndKeepsEachSwitch(t *testing.T) {
	g := newMgr(t, nil)
	installFixture(t, g)
	g.keys.Set(SecretName("fixture-connection"), "k")
	call := func() error {
		return g.run(t, "plugin.invoke", InvokeParams{ID: "fixture-connection", Handler: "button", Arg: map[string]any{"id": "check"}}, nil)
	}
	if err := call(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := g.m.allOff(ctx, g.env, AllOffParams{Off: true}); err != nil {
		t.Fatal(err)
	}
	// No code runs: the button, the menus and the runtime itself refuse.
	if err := call(); err == nil || !strings.Contains(err.Error(), "All plugins are turned off") {
		t.Fatal(err)
	}
	var menu MenuOut
	g.run(t, "plugin.menu", MenuParams{Where: "work"}, &menu)
	if len(menu.Entries) != 0 || len(g.m.SyncSources()) != 0 {
		t.Fatal("something is still offered while all plugins are off")
	}
	g.m.mu.Lock()
	running := len(g.m.rts)
	g.m.mu.Unlock()
	if running != 0 {
		t.Fatal("a plugin is still running")
	}
	// Each plugin's own switch is as it was, and the switch survives a restart.
	var l ListOut
	g.run(t, "plugin.list", nil, &l)
	if !l.AllOff || len(l.Installed) != 1 || !l.Installed[0].Enabled || l.Installed[0].CanSync {
		t.Fatalf("%+v", l)
	}
	again := NewManager(g.dir, g.keys, g.reg, nil)
	if !again.AllOff() {
		t.Fatal("the switch was not remembered")
	}
	// A plugin turned on while everything is off stays idle until the switch comes back.
	g.run(t, "plugin.disable", IDParams{ID: "fixture-connection"}, nil)
	if err := g.run(t, "plugin.enable", IDParams{ID: "fixture-connection"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := call(); err == nil {
		t.Fatal("ran while all plugins are off")
	}
	if _, err := g.m.allOff(ctx, g.env, AllOffParams{Off: false}); err != nil {
		t.Fatal(err)
	}
	if err := call(); err != nil {
		t.Fatal("did not come back:", err)
	}
	g.run(t, "plugin.list", nil, &l)
	if l.AllOff || !l.Installed[0].Enabled {
		t.Fatalf("%+v", l)
	}
}
