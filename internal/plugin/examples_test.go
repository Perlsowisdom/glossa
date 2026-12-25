package plugin_test

// The example plugins in docs/examples/plugins are what the plugin guides tell authors to copy, so they are run
// here the way a person or a script runs them: checked, installed, turned on and used through commands.

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/all"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
	"github.com/Perlsowisdom/glossa/internal/plugin"
	"github.com/Perlsowisdom/glossa/internal/store"
)

const examplesDir = "../../docs/examples/plugins"

type exampleRig struct {
	t   *testing.T
	reg *command.Registry
	env *command.Env
}

func newExampleRig(t *testing.T, example string) *exampleRig {
	t.Helper()
	dir := t.TempDir()
	s, err := store.Open(filepath.Join(dir, "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	g := &exampleRig{t: t, reg: all.Registry(dir, secrets.NewMemory()), env: &command.Env{Store: s}}
	t.Cleanup(g.reg.Close)
	path := filepath.Join(examplesDir, example)

	code, err := os.ReadFile(filepath.Join(path, "main.js"))
	if err != nil {
		t.Fatal(err)
	}
	rep := plugin.Check(path)
	if !rep.OK() {
		t.Fatalf("check: %v", rep.Problems)
	}
	if found := plugin.Lint(rep.Manifest, string(code)); len(found) > 0 {
		t.Fatalf("lint: %v", found)
	}
	g.run("plugin.install", map[string]any{"path": path, "approved": true}, nil)
	g.run("plugin.enable", map[string]any{"id": example}, nil)
	return g
}

func (g *exampleRig) run(id string, params, out any) {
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

func (g *exampleRig) note(title, body string, tags ...string) string {
	g.t.Helper()
	var n struct{ ID string }
	g.run("note.create", map[string]any{"title": title, "body": body, "tags": tags}, &n)
	return n.ID
}

// invoke runs a menu entry or button and returns what the plugin told the person.
func (g *exampleRig) invoke(id, handler string, arg map[string]any) string {
	g.t.Helper()
	var out struct{ Notices []string }
	g.run("plugin.invoke", map[string]any{"id": id, "handler": handler, "arg": arg}, &out)
	return strings.Join(out.Notices, "\n")
}

func (g *exampleRig) menu(id, entry, noteID string) string {
	g.t.Helper()
	return g.invoke(id, "menu", map[string]any{"id": entry, "where": "note", "itemId": noteID})
}

func TestTheTutorialExample(t *testing.T) {
	g := newExampleRig(t, "tag-finder")
	first := g.note("Grace", "a", "grace")
	g.note("More grace", "b", "grace")
	g.note("Law", "c", "law")
	if got := g.menu("tag-finder", "related", first); got != "Other notes with the same tags: 1" {
		t.Fatal(got)
	}
	var out struct{ Text string }
	g.run("plugin.tag-finder.find_by_tag", map[string]any{"tag": "law"}, &out)
	if out.Text != "Law" {
		t.Fatal(out.Text)
	}
}

func TestTheConnectionExample(t *testing.T) {
	var mu sync.Mutex
	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer example-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, _ := io.ReadAll(r.Body)
		requests = append(requests, r.Method+" "+r.URL.Path+" "+string(body))
		io.WriteString(w, `{"id": 7}`)
	}))
	defer srv.Close()
	g := newExampleRig(t, "send-note")
	address, _ := json.Marshal(strings.TrimPrefix(srv.URL, "http://"))
	g.run("plugin.set_setting", map[string]any{"id": "send-note", "key": "address", "value": json.RawMessage(address)}, nil)
	g.run("plugin.set_secret", map[string]any{"id": "send-note", "value": "example-token"}, nil)
	if got := g.invoke("send-note", "button", map[string]any{"id": "check"}); got != "The service answered" {
		t.Fatal(got)
	}
	note := g.note("Hope", "text")
	g.menu("send-note", "send", note)
	g.menu("send-note", "send", note)
	mu.Lock()
	defer mu.Unlock()
	want := []string{"GET /pages ", `POST /pages {"title":"Hope","text":"text"}`, `PUT /pages/7 {"title":"Hope","text":"text"}`}
	if strings.Join(requests, "|") != strings.Join(want, "|") {
		t.Fatalf("%q", requests)
	}
}

func TestTheSyncExample(t *testing.T) {
	g := newExampleRig(t, "folder-export")
	folder := t.TempDir()
	path, _ := json.Marshal(folder)
	g.run("plugin.set_setting", map[string]any{"id": "folder-export", "key": "folder", "value": json.RawMessage(path)}, nil)
	note := g.note("Faith", "one")
	file := filepath.Join(folder, note+".md")

	sync := func(updated, conflicts int) {
		t.Helper()
		var o struct {
			Message   string
			Conflicts []any
		}
		g.run("connect.sync.now", map[string]any{"id": "folder-export"}, &o)
		if strings.Contains(o.Message, "updated there") != (updated > 0) || len(o.Conflicts) != conflicts {
			t.Fatalf("want %d updated and %d conflicts: %+v", updated, conflicts, o)
		}
	}
	contents := func() string {
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	edit := func(body string) { g.run("note.update", map[string]any{"id": note, "body": body}, nil) }

	sync(1, 0)
	sync(0, 0)
	edit("two")
	sync(1, 0)
	if !strings.Contains(contents(), "two") {
		t.Fatal(contents())
	}
	os.WriteFile(file, []byte("mine"), 0o644)
	sync(0, 0) // only the file changed: it is left alone
	edit("three")
	sync(0, 1) // both changed: ask
	if contents() != "mine" {
		t.Fatal("written over without asking")
	}
	g.run("connect.sync.resolve", map[string]any{"id": "folder-export", "kind": "note", "item_id": note, "choice": "theirs"}, nil)
	sync(0, 0)
	edit("four")
	sync(0, 1)
	g.run("connect.sync.resolve", map[string]any{"id": "folder-export", "kind": "note", "item_id": note, "choice": "both"}, nil)
	if !strings.Contains(contents(), "four") {
		t.Fatal(contents())
	}
	if b, err := os.ReadFile(filepath.Join(folder, note+" (your changes).md")); err != nil || string(b) != "mine" {
		t.Fatal(string(b), err)
	}
}
