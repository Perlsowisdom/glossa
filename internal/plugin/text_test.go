package plugin

import (
	"context"
	"slices"
	"strings"
	"testing"
)

type fakeText struct{ calls []string }

func (f *fakeText) Passage(_ context.Context, ref, bible string) (map[string]any, error) {
	f.calls = append(f.calls, "passage "+ref+" "+bible)
	return map[string]any{"ref": ref, "text": "x"}, nil
}

func (f *fakeText) Book(_ context.Context, id string, section int, query string) (map[string]any, error) {
	f.calls = append(f.calls, "book "+id+" "+query)
	return map[string]any{"bookId": id, "text": "x"}, nil
}

func TestTextNeedsThePermissionAndChecksItsArguments(t *testing.T) {
	g := newRig(t)
	ft := &fakeText{}
	g.svc.Text = ft
	code := `glossa.register({ async go() {
	  const out = [];
	  for (const fn of [() => glossa.text.passage("John 3:16"), () => glossa.text.book("b1", { section: 1 })]) {
	    try { await fn(); out.push("ok"); } catch (e) { out.push(e.message); }
	  }
	  return out;
	} });`
	out, err := call(t, g.run(t, withPerms("items.read"), code), "go", nil)
	if err != nil || strings.Count(out, "This plugin didn't ask for permission to read Bible and book text.") != 2 || len(ft.calls) != 0 {
		t.Fatal(out, err, ft.calls)
	}
	out, err = call(t, g.run(t, withPerms("text.read"), code), "go", nil)
	if err != nil || out != `["ok","ok"]` || len(ft.calls) != 2 {
		t.Fatal(out, err, ft.calls)
	}
	bad := g.run(t, withPerms("text.read"), `glossa.register({ async go() {
	  const out = [];
	  for (const fn of [() => glossa.text.book("b1", { section: 0 }), () => glossa.text.book("b1", { section: 2, query: "grace" }), () => glossa.text.book("b1", { section: 1.5 })]) {
	    try { await fn(); out.push("ok"); } catch (e) { out.push(e.message); }
	  }
	  return out;
	} });`)
	out, err = call(t, bad, "go", nil)
	if err != nil || strings.Contains(out, "ok") || !strings.Contains(out, "not both") || len(ft.calls) != 2 {
		t.Fatal(out, err, ft.calls)
	}
}

func TestWithNoGateOrNoTextServiceAPluginGetsNoText(t *testing.T) {
	g := newRig(t) // g.svc.Text is nil: no library, or no gate given to the manager
	out, err := call(t, g.run(t, withPerms("text.read"), `glossa.register({ async go() { try { await glossa.text.passage("John 3:16"); return "text"; } catch (e) { return e.message; } } });`), "go", nil)
	if err != nil || !strings.Contains(out, "not available") {
		t.Fatal(out, err)
	}
	// A text service made with no gate gives nothing either.
	_, err = NewRegistryText(nil, nil, nil).Passage(context.Background(), "John 3:16", "")
	if err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatal(err)
	}
}

func TestTextReadIsShownOnTheInstallScreenAndFlaggedInAnUpdate(t *testing.T) {
	g := newMgr(t, nil)
	files := fixtureFiles(t)
	var info Info
	if err := g.run(t, "plugin.install", InstallParams{Path: zipOf(t, files), Approved: true}, &info); err != nil {
		t.Fatal(err)
	}
	up := map[string]string{"main.js": files["main.js"], "plugin.json": strings.Replace(strings.Replace(files["plugin.json"], `"1.0.0"`, `"1.1.0"`, 1), `"sync"]`, `"sync", "text.read"]`, 1)}
	var chk CheckOut
	g.run(t, "plugin.check_file", PathParams{Path: zipOf(t, up)}, &chk)
	words := "Read Bible and book text in your library, within each book's licence."
	if !chk.OK() || len(chk.MorePerms) != 1 || chk.MorePerms[0] != words || !slices.Contains(chk.Permissions, words) {
		t.Fatalf("%+v", chk)
	}
	// A sync plugin sees only encrypted files, so it cannot ask to read text.
	m := good()
	m.Kind, m.Permissions = KindSync, []string{"folder:sync", "text.read"}
	if p := m.Validate(CheckOptions{}); !has(p, "text.read") {
		t.Fatal(p)
	}
}

func TestUiOpenWorksOnlyWhileThePersonIsUsingThePlugin(t *testing.T) {
	g := newRig(t)
	var opened []map[string]any
	g.svc.Open = func(_ context.Context, target map[string]any) error {
		opened = append(opened, target)
		return nil
	}
	code := `glossa.register({
	  async go() {
	    await glossa.ui.open({ kind: "passage", ref: "John 3:16", bible: "KJV" });
	    await glossa.ui.open({ kind: "book", bookId: "b1", place: { page: 12 } });
	    await glossa.ui.open({ kind: "note", id: "n1" });
	    await glossa.ui.open({ kind: "search", query: "grace" });
	    const bad = [];
	    for (const t of [{ kind: "folder" }, { kind: "book", bookId: "b1", place: { path: "C:/x" } }, { kind: "book", bookId: "b1", place: 3 }]) {
	      try { await glossa.ui.open(t); bad.push("opened"); } catch (e) { bad.push(e.message); }
	    }
	    return bad;
	  } });`
	r := g.run(t, withPerms(), code) // no permission is needed
	// On its own (not started by the person): refused.
	_, err := call(t, r, "go", nil)
	if err == nil || !strings.Contains(err.Error(), "only be opened while the person is using the plugin") || len(opened) != 0 {
		t.Fatal(err, opened)
	}
	// Started by the person (a menu entry or button): it works, and the plugin's mistakes get plain errors.
	inv, err := r.Start("go", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	ev, err := inv.Next(context.Background())
	if err != nil || ev.Kind != "done" || ev.Err != nil {
		t.Fatalf("%+v %v", ev, err)
	}
	if len(opened) != 4 || opened[0]["kind"] != "passage" || opened[1]["item"] != "b1" || opened[1]["page"] != float64(12) || opened[3]["query"] != "grace" {
		t.Fatalf("%v", opened)
	}
	for _, want := range []string{"Kind is one of", `not \"path\"`, "Place is an object"} {
		if !strings.Contains(string(ev.Result), want) {
			t.Errorf("missing %q in %s", want, ev.Result)
		}
	}
	// Once the call is over the plugin is on its own again.
	if _, err := call(t, r, "go", nil); err == nil {
		t.Fatal("opened after the call ended")
	}
}
