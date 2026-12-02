package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// The host's additions for the Obsidian plugin (T51a step 1): which folder is chosen and whether it can be used, a note's passage
// changed through update, a sermon's passages, how Glossa writes a passage, and reading a list past its first page.

// recItems records every command with its parameters, and answers the few the additions use.
type recItems struct {
	fakeItems
	mu2    sync.Mutex
	calls  []string
	params []map[string]any
	notes  int
}

func (r *recItems) Run(ctx context.Context, id string, p any) (json.RawMessage, error) {
	m, _ := p.(map[string]any)
	r.mu2.Lock()
	r.calls = append(r.calls, id)
	r.params = append(r.params, m)
	n := r.notes
	r.mu2.Unlock()
	switch id {
	case "note.list":
		lim := m["limit"].(int)
		var rows []string
		for i := 1; i <= n && i <= lim; i++ {
			rows = append(rows, fmt.Sprintf(`{"id":"n%d","title":"T%d","body":"","tags":[]}`, i, i))
		}
		return json.RawMessage("[" + strings.Join(rows, ",") + "]"), nil
	case "note.move":
		return json.RawMessage(`{"id":"n1","title":"moved","body":"","tags":[],"ref":{"display":"John 3:16"}}`), nil
	}
	return r.fakeItems.Run(ctx, id, p)
}

func TestFolderInfoSaysWhatIsChosenAndWhetherItCanBeUsed(t *testing.T) {
	g := newRig(t)
	r := g.run(t, withPerms("folder"), `glossa.register({ async go() { return await glossa.folder.info(); } });`)
	read := func() map[string]any {
		out, err := call(t, r, "go", nil)
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		json.Unmarshal([]byte(out), &m)
		return m
	}
	a := read()
	if a["chosen"] != true || a["problem"] != "" || a["name"] != filepath.Base(g.folder) || a["id"] == "" {
		t.Fatalf("a usable folder: %v", a)
	}
	// Asking leaves nothing in the folder, and the same folder keeps the same id.
	if left, _ := os.ReadDir(g.folder); len(left) != 0 {
		t.Fatalf("the check left %d files behind", len(left))
	}
	if b := read(); b["id"] != a["id"] {
		t.Fatalf("the id changed: %v %v", a["id"], b["id"])
	}
	// Another folder has another id; a folder that is gone is said so, and no folder at all is "not chosen".
	g.svc.Folder = fixedFolder(t.TempDir())
	if c := read(); c["id"] == a["id"] || c["problem"] != "" {
		t.Fatalf("another folder: %v", c)
	}
	gone := filepath.Join(t.TempDir(), "vault")
	g.svc.Folder = fixedFolder(gone)
	if d := read(); d["chosen"] != true || !strings.Contains(fmt.Sprint(d["problem"]), "not there any more") {
		t.Fatalf("a missing folder: %v", d)
	}
	g.svc.Folder = fixedFolder("")
	if e := read(); e["chosen"] != false || e["id"] != "" {
		t.Fatalf("no folder: %v", e)
	}
}

func TestAPluginWithoutTheFolderPermissionCannotAskWhichFolder(t *testing.T) {
	g := newRig(t)
	r := g.run(t, withPerms("settings"), `glossa.register({ async go() { try { await glossa.folder.info(); return "read"; } catch (e) { return e.message; } } });`)
	if out, _ := call(t, r, "go", nil); !strings.Contains(out, "didn't ask") {
		t.Fatal(out)
	}
}

func TestANotesPassageIsChangedByMovingItAndASermonTakesAllItsPassages(t *testing.T) {
	g := newRig(t)
	items := &recItems{fakeItems: fakeItems{deleted: map[string]bool{}}}
	g.svc.Items = items
	r := g.run(t, withPerms("items.write"), `glossa.register({
	  async go() {
	    await glossa.items.update("note", "n1", { title: "T", passage: "Jn 3:16" });
	    await glossa.items.update("note", "n1", { body: "B", passage: "" });
	    await glossa.items.update("sermon", "d1", { passages: ["John 1:1", "Rom 8:1"] });
	    await glossa.items.create("sermon", { title: "S", passages: ["Ps 23"] });
	  },
	  async bin() { try { await glossa.items.update("note", "gone", { passage: "Jn 3:16" }); return "changed"; } catch (e) { return e.message; } },
	});`)
	g.items.deleted["gone"] = true
	items.fakeItems.deleted = g.items.deleted
	if _, err := call(t, r, "go", nil); err != nil {
		t.Fatal(err)
	}
	var moves []map[string]any
	for i, c := range items.calls {
		if c == "note.move" {
			moves = append(moves, items.params[i])
		}
		if strings.Contains(c, "delete") {
			t.Fatal(c)
		}
	}
	if len(moves) != 2 || moves[0]["ref"] != "Jn 3:16" || moves[1]["free"] != true || moves[1]["ref"] != nil {
		t.Fatalf("note.move was asked %v", moves)
	}
	var docs []string
	for i, c := range items.calls {
		if c == "document.update" || c == "document.create" {
			b, _ := json.Marshal(items.params[i]["passages"])
			docs = append(docs, string(b))
		}
	}
	if fmt.Sprint(docs) != `[["John 1:1","Rom 8:1"] ["Ps 23"]]` {
		t.Fatalf("sermon passages: %v", docs)
	}
	// An item in the bin is still left alone: nothing is moved.
	before := len(items.calls)
	if out, _ := call(t, r, "bin", nil); !strings.Contains(out, "in the bin") {
		t.Fatal(out)
	}
	for _, c := range items.calls[before:] {
		if c == "note.move" || c == "note.update" {
			t.Fatal("an item in the bin was changed:", c)
		}
	}
}

func TestPassagesAreWrittenTheWayGlossaWritesThem(t *testing.T) {
	g := newRig(t)
	r := g.run(t, withPerms("items.read"), `glossa.register({ async go(a) { return await glossa.items.passages(a); } });`)
	out, err := call(t, r, "go", []string{"Jn 3:16", " John 3:16 ", "Romans 8:1-4", "not a passage", "", "Ps 23"})
	if err != nil || out != `["John 3:16","John 3:16","Romans 8:1-4","","","Psalms 23"]` {
		t.Fatal(out, err)
	}
	many := make([]string, 201)
	if _, err := call(t, r, "go", many); err == nil {
		t.Fatal("a long list was accepted")
	}
}

func TestAListCanBeReadPastItsFirstPage(t *testing.T) {
	g := newRig(t)
	items := &recItems{fakeItems: fakeItems{deleted: map[string]bool{}}, notes: 1200}
	g.svc.Items = items
	r := g.run(t, withPerms("items.read"), `glossa.register({ async go() {
	  const a = await glossa.items.list("note", { limit: 500 });
	  const b = await glossa.items.list("note", { limit: 500, offset: 500 });
	  const c = await glossa.items.list("note", { limit: 500, offset: 1000 });
	  const d = await glossa.items.list("note", { limit: 500, offset: 5000 });
	  return [a.length, a[0].id, b[0].id, b.length, c.length, c[199].id, d.length];
	} });`)
	out, err := call(t, r, "go", nil)
	if err != nil || out != `[500,"n1","n501",500,200,"n1200",0]` {
		t.Fatal(out, err)
	}
}
