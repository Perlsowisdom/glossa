package plugin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/library"
	"github.com/Perlsowisdom/glossa/internal/reader"
)

// The highlights.edit permission (T68b): change a highlight's colour and note, and move it to the bin. Never erase it for good.

const editCode = `glossa.register({
  async list(id) { return await glossa.items.list("highlight", { bookId: id }); },
  async change(a) { return await glossa.items.changeHighlight(a.id, a.fields); },
  async bin(a) { return await glossa.items.binHighlight(a.id); },
  async ann(id) { return await glossa.items.annotations({ bookId: id }); },
});`

type editHost struct {
	t    *testing.T
	m    *Manager
	reg  *command.Registry
	env  *command.Env
	book string
}

func newEditHost(t *testing.T, perms ...string) *editHost {
	t.Helper()
	h := &editHost{t: t, reg: command.NewRegistry()}
	core.Register(h.reg)
	library.Register(h.reg)
	reader.Register(h.reg)
	h.env = &command.Env{Store: openStore(t)}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "romans.epub"), testEPUB("Romans", "Paul", "Grace upon grace.", "Faith comes by hearing."), 0o644); err != nil {
		t.Fatal(err)
	}
	var f library.Folder
	h.run("library.add_folder", map[string]any{"path": dir}, &f)
	h.run("library.scan", map[string]any{"folder_id": f.ID}, nil)
	var l struct{ Items []struct{ ID string } }
	h.run("library.items", map[string]any{}, &l)
	h.book = l.Items[0].ID
	p, _ := json.Marshal(perms)
	files := fstest.MapFS{
		"editor/plugin.json": {Data: []byte(`{"id":"editor","name":"Editor","version":"1.0.0","author":"Test","licence":"MIT","minGlossa":"0.7.0","apiVersion":1,"kind":"tool","main":"main.js","permissions":` + string(p) + `}`)},
		"editor/main.js":     {Data: []byte(editCode)},
	}
	h.m = NewManager(t.TempDir(), secrets.NewMemory(), h.reg, files)
	h.m.Limits = fastLimits()
	t.Cleanup(h.m.Close)
	if _, err := h.m.addBack(context.Background(), h.env, IDParams{ID: "editor"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.m.enable(context.Background(), h.env, IDParams{ID: "editor"}); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *editHost) run(id string, params, out any) {
	h.t.Helper()
	raw, _ := json.Marshal(params)
	res, err := h.reg.Run(context.Background(), h.env, id, raw)
	if err != nil {
		h.t.Fatalf("%s: %v", id, err)
	}
	if out != nil {
		b, _ := json.Marshal(res)
		_ = json.Unmarshal(b, out)
	}
}

func (h *editHost) call(handler string, arg any) (json.RawMessage, error) {
	h.t.Helper()
	rt, err := h.m.runtime(h.env, "editor")
	if err != nil {
		h.t.Fatal(err)
	}
	return rt.Call(context.Background(), handler, arg)
}

func (h *editHost) highlight() string {
	h.t.Helper()
	var made reader.Highlight
	h.run("highlight.create", map[string]any{"item_id": h.book, "style": "blue", "locator": map[string]any{"section": 1, "para": 2, "offset": 0, "end_para": 2, "end_offset": 5, "text": "Grace"}}, &made)
	return made.ID
}

func TestChangingAndBinningHighlightsNeedsTheHighlightsEditPermission(t *testing.T) {
	h := newEditHost(t, "items.write")
	id := h.highlight()
	for _, c := range [][2]any{{"change", map[string]any{"id": id, "fields": map[string]any{"style": "green"}}}, {"bin", map[string]any{"id": id}}} {
		_, err := h.call(c[0].(string), c[1])
		if err == nil || !strings.Contains(err.Error(), "didn't ask for permission to change your highlights") {
			t.Errorf("%v: %v", c[0], err)
		}
	}
	// Even a command run directly is refused without the permission, and items.write alone never reaches the commands.
	rt, _ := h.m.runtime(h.env, "editor")
	for _, c := range []string{"highlight.update", "highlight.set_note", "highlight.delete"} {
		if _, err := rt.runItem(context.Background(), c, map[string]any{"id": id}); err == nil {
			t.Errorf("a plugin without the permission may run %s", c)
		}
	}
	if got := h.highlightsOf(); len(got) != 1 || got[0].Style != "blue" {
		t.Fatalf("%+v", got)
	}
}

func (h *editHost) highlightsOf() []reader.Highlight {
	h.t.Helper()
	var l []reader.Highlight
	h.run("highlight.list", map[string]any{"item_id": h.book}, &l)
	return l
}

func TestAPluginWithHighlightsEditChangesColourAndNoteAndBinsButNeverErases(t *testing.T) {
	h := newEditHost(t, "items.write", "highlights.edit")
	id := h.highlight()

	out, err := h.call("change", map[string]any{"id": id, "fields": map[string]any{"style": "pink", "note": "A note from outside"}})
	if err != nil || !strings.Contains(string(out), `"style":"pink"`) || !strings.Contains(string(out), "A note from outside") {
		t.Fatalf("%s %v", out, err)
	}
	got := h.highlightsOf()
	if len(got) != 1 || got[0].Style != "pink" || got[0].Note != "A note from outside" {
		t.Fatalf("%+v", got)
	}
	// The note goes out with the highlight, and the plugin can tell which exported annotation is which highlight.
	var ann struct {
		Set struct {
			Items []struct {
				ID   string
				Body struct{ Value string }
			}
		}
	}
	raw, err := h.call("ann", h.book)
	if err != nil || json.Unmarshal(raw, &ann) != nil || len(ann.Set.Items) != 1 || ann.Set.Items[0].Body.Value != "A note from outside" {
		t.Fatalf("%s %v", raw, err)
	}
	var listed []struct{ ID, AnnotationID string }
	raw, _ = h.call("list", h.book)
	_ = json.Unmarshal(raw, &listed)
	if len(listed) != 1 || listed[0].ID != id || listed[0].AnnotationID != ann.Set.Items[0].ID || listed[0].AnnotationID == "" {
		t.Fatalf("%s vs %+v", raw, ann.Set.Items)
	}
	// A later change of the note keeps the earlier one in the change history, and a note can be cleared.
	if _, err := h.call("change", map[string]any{"id": id, "fields": map[string]any{"note": ""}}); err != nil {
		t.Fatal(err)
	}
	var before string
	if err := h.env.Store.QueryRow(context.Background(), `SELECT before_json FROM changes WHERE command = 'highlight.set_note' AND field = 'note_md' ORDER BY rowid DESC LIMIT 1`).Scan(&before); err != nil || !strings.Contains(before, "A note from outside") {
		t.Fatalf("history: %q %v", before, err)
	}
	// Only the six colours; and something to change.
	for _, bad := range []map[string]any{{"style": "underline"}, {"style": "mauve"}, {}} {
		if _, err := h.call("change", map[string]any{"id": id, "fields": bad}); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}

	// Binning: it goes where deleting goes (out of the lists, in the change history), once; and nothing in the bin is changed.
	out, err = h.call("bin", map[string]any{"id": id})
	if err != nil || !strings.Contains(string(out), `"binned":true`) || len(h.highlightsOf()) != 0 {
		t.Fatalf("%s %v", out, err)
	}
	var at any
	if err := h.env.Store.QueryRow(context.Background(), `SELECT deleted_at FROM highlights WHERE id = ?`, id).Scan(&at); err != nil || at == nil {
		t.Fatalf("the highlight was erased, not binned: %v %v", at, err)
	}
	out, err = h.call("bin", map[string]any{"id": id})
	if err != nil || !strings.Contains(string(out), `"binned":false`) {
		t.Fatalf("binning twice: %s %v", out, err)
	}
	if _, err := h.call("change", map[string]any{"id": id, "fields": map[string]any{"style": "green"}}); err == nil {
		t.Fatal("a highlight in the bin was changed")
	}
}

func TestHighlightsEditIsShownOnTheInstallScreenFlaggedInUpdatesAndNotForSyncOrThemes(t *testing.T) {
	want := "Change the colour and the note of your highlights, and move a highlight to the bin, where you can bring it back. It can't erase one for good."
	if got := DescribePerm("highlights.edit"); got != want {
		t.Fatal(got)
	}
	if more := newPermissions([]string{"items.write"}, []string{"items.write", "highlights.edit"}); len(more) != 1 || more[0] != want {
		t.Fatalf("an update that adds it is not flagged: %v", more)
	}
	if more := newPermissions([]string{"highlights.edit"}, []string{"highlights.edit"}); len(more) != 0 {
		t.Fatalf("%v", more)
	}
	m := Manifest{ID: "x", Name: "X", Version: "1.0.0", Author: "T", Licence: "MIT", MinGlossa: "0.7.0", APIVersion: 1, Kind: KindSync, Main: "main.js", Permissions: []string{"highlights.edit"}}
	found := false
	for _, p := range m.Validate(CheckOptions{}) {
		if strings.Contains(p, "highlights.edit") {
			found = true
		}
	}
	if !found {
		t.Fatal("a sync plugin may ask for highlights.edit")
	}
	if !slices.Contains(CommandWrites, PermHighlightsEdit) {
		t.Fatal("a plugin's commands with highlights.edit do not count as writing")
	}
	_ = time.Second
}
