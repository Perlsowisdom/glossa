package plugin_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Perlsowisdom/glossa/internal/assistant"
	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/licence"
	"github.com/Perlsowisdom/glossa/internal/localapi"
	"github.com/Perlsowisdom/glossa/internal/plugin"
)

// These tests run a plugin against the real licence gate (assistant.TextGate, the one MCP and the local API use) and the real open of the
// local API, with a few stand-in library commands. They live outside the package because the assistant package imports plugin.

type bibleMeta struct {
	ID           string          `json:"id"`
	Kind         string          `json:"kind"`
	Name         string          `json:"name"`
	Abbreviation string          `json:"abbreviation"`
	Licence      licence.Licence `json:"licence"`
}

func lic(t licence.Type) licence.Licence {
	l, err := licence.Defaults(t, "")
	if err != nil {
		panic(err)
	}
	return l
}

func limited() licence.Licence {
	l := lic(licence.OpenOther)
	l.Export = &licence.Limit{Pages: 1}
	return l
}

// textRig is a registry with two Bibles (one open, one whose licence refuses text) and four books: open, personal, limited and with no record.
type textRig struct {
	reg *command.Registry
	env *command.Env
}

func newTextRig(t *testing.T) *textRig {
	t.Helper()
	reg := command.NewRegistry()
	books := map[string]licence.Licence{"open": lic(licence.PublicDomain), "own": lic(licence.PersonalPurchase), "capped": limited()}
	reg.Add(
		command.Define("bible.modules", "test", false, func(context.Context, *command.Env, struct {
			Kind string `json:"kind,omitempty"`
		}) ([]bibleMeta, error) {
			return []bibleMeta{{ID: "web", Kind: "bible", Abbreviation: "WEB", Licence: lic(licence.PublicDomain)},
				{ID: "mine", Kind: "bible", Abbreviation: "MINE", Licence: noCopy()}}, nil
		}),
		command.Define("bible.read", "test", false, func(_ context.Context, _ *command.Env, p struct {
			Module string `json:"module"`
			Ref    string `json:"ref"`
		}) (map[string]any, error) {
			if p.Ref == "nonsense" {
				return nil, command.Errorf("bad_params", "%q is not a passage", p.Ref)
			}
			return map[string]any{"module": p.Module, "ref": p.Ref, "verses": []map[string]any{
				{"id": 43003016, "ref": "John 3:16", "text": "For God so loved the world"}, {"id": 43003017, "ref": "John 3:17", "text": "For God did not send his Son"}}}, nil
		}),
		command.Define("library.item", "test", false, func(_ context.Context, _ *command.Env, p struct {
			ID string `json:"id"`
		}) (map[string]any, error) {
			l, ok := books[p.ID]
			if !ok {
				return map[string]any{"title": p.ID}, nil // no licence on record: a personal copy
			}
			return map[string]any{"title": "Book " + p.ID, "licence": l}, nil
		}),
		command.Define("book.section", "test", false, func(_ context.Context, _ *command.Env, p struct {
			ItemID  string `json:"item_id"`
			Section int    `json:"section"`
		}) (map[string]any, error) {
			body := "Chapter one text."
			if p.ItemID == "capped" {
				body = strings.Repeat("A long sentence of the book. ", 400)
			}
			return map[string]any{"section": p.Section, "sections": 3, "title": "One", "html": "<p>" + body + "</p>"}, nil
		}),
		command.Define("search.query", "test", false, func(_ context.Context, _ *command.Env, p struct {
			Query   string   `json:"query"`
			ItemIDs []string `json:"item_ids"`
			Limit   int      `json:"limit"`
		}) (map[string]any, error) {
			return map[string]any{"hits": []map[string]any{{"item_id": p.ItemIDs[0], "heading": "Grace", "snippet": "the <mark>grace</mark> of God"}}}, nil
		}),
		command.Define("verse.parse", "test", false, func(_ context.Context, _ *command.Env, p struct {
			Ref string `json:"ref"`
		}) (map[string]any, error) {
			if p.Ref == "nonsense" {
				return nil, command.Errorf("bad_params", "no such passage")
			}
			return map[string]any{"display": p.Ref}, nil
		}),
	)
	return &textRig{reg: reg, env: &command.Env{}}
}

func (g *textRig) text() plugin.Text {
	return plugin.NewRegistryText(g.reg, g.env, plugin.ResultGate(assistant.TextGate(g.reg, g.env)))
}

func runPlugin(t *testing.T, svc *plugin.Services, perms []string, code string) *plugin.Runtime {
	t.Helper()
	m := plugin.Manifest{ID: "demo-tool", Name: "Demo tool", Version: "1.0.0", Author: "Someone", Licence: "MIT", MinGlossa: "0.7.0",
		APIVersion: 1, Kind: plugin.KindTool, Main: "main.js", Permissions: perms}
	lim := plugin.Limits{Step: 300 * time.Millisecond, Call: 2 * time.Second, DialogWait: 5 * time.Second, MaxPending: 4, MaxCode: plugin.MaxCodeBytes}
	r, err := plugin.NewRuntime(m, code, svc, lim)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return r
}

func callGo(t *testing.T, r *plugin.Runtime, arg any) (string, error) {
	t.Helper()
	out, err := r.Call(context.Background(), "go", arg)
	return string(out), err
}

func TestAPluginReadsPassagesAndBooksOnlyThroughTheLicenceGate(t *testing.T) {
	g := newTextRig(t)
	svc := &plugin.Services{Version: "0.7.0", Text: g.text()}
	r := runPlugin(t, svc, []string{"text.read"}, `glossa.register({ async go(a) {
	  const out = {};
	  const tryIt = async (k, fn) => { try { out[k] = await fn(); } catch (e) { out[k] = "ERR " + e.message; } };
	  await tryIt("passage", () => glossa.text.passage("John 3:16-17"));
	  await tryIt("personalBible", () => glossa.text.passage("John 3:16", { bible: "MINE" }));
	  await tryIt("noBible", () => glossa.text.passage("John 3:16", { bible: "ZZZ" }));
	  await tryIt("badRef", () => glossa.text.passage("nonsense"));
	  await tryIt("open", () => glossa.text.book("open", { section: 2 }));
	  await tryIt("personal", () => glossa.text.book("own"));
	  await tryIt("noRecord", () => glossa.text.book("unlisted"));
	  await tryIt("capped", () => glossa.text.book("capped"));
	  await tryIt("search", () => glossa.text.book("open", { query: "grace" }));
	  await tryIt("searchPersonal", () => glossa.text.book("own", { query: "grace" }));
	  return out;
	} });`)
	out, err := callGo(t, r, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatal(err)
	}
	// An open Bible: the text, by verse, and the default Bible is one a copy may be kept of.
	p, _ := got["passage"].(map[string]any)
	if p["bible"] != "WEB" || !strings.Contains(p["text"].(string), "For God so loved the world\nFor God did not send") || len(p["verses"].([]any)) != 2 {
		t.Fatalf("passage: %v", got["passage"])
	}
	// A personal copy's text never reaches the plugin: an error, and the words of the verse are nowhere in it.
	for _, k := range []string{"personalBible", "personal", "noRecord", "searchPersonal"} {
		s, _ := got[k].(string)
		if !strings.HasPrefix(s, "ERR Not sent") || strings.Contains(s, "loved") || strings.Contains(s, "Chapter one") || strings.Contains(s, "grace") {
			t.Errorf("%s: %v", k, got[k])
		}
	}
	if s, _ := got["noBible"].(string); !strings.Contains(s, "no Bible called") {
		t.Errorf("noBible: %v", got["noBible"])
	}
	if s, _ := got["badRef"].(string); !strings.Contains(s, "not a passage") {
		t.Errorf("badRef: %v", got["badRef"])
	}
	b, _ := got["open"].(map[string]any)
	if b["text"] != "Chapter one text." || b["section"] != float64(2) || b["sections"] != float64(3) || b["title"] != "One" || b["notice"] != nil {
		t.Fatalf("open book: %v", got["open"])
	}
	// The gate's limit holds: a book that may be quoted only in part comes back in part, with the gate's notice.
	c, _ := got["capped"].(map[string]any)
	if n := len([]rune(c["text"].(string))); n == 0 || n > 4000 || !strings.Contains(c["notice"].(string), "Shortened") {
		t.Fatalf("capped book: %d characters, notice %v", len(c["text"].(string)), c["notice"])
	}
	s, _ := got["search"].(map[string]any)
	hits, _ := s["hits"].([]any)
	if len(hits) != 1 || hits[0].(map[string]any)["text"] != "the grace of God" {
		t.Fatalf("search: %v", got["search"])
	}
}

func TestWhatTheGateWouldNotCheckNeverReachesThePlugin(t *testing.T) {
	g := newTextRig(t)
	// A gate that fails (it has no rule for the command) gives the plugin an error and no text.
	failing := plugin.NewRegistryText(g.reg, g.env, func(context.Context, string, json.RawMessage, any) (any, error) {
		return nil, command.Errorf("failed", "no licence check for bible.read")
	})
	r := runPlugin(t, &plugin.Services{Text: failing}, []string{"text.read"}, `glossa.register({ async go() {
	  try { return await glossa.text.passage("John 3:16", { bible: "web" }); } catch (e) { return e.message; } } });`)
	out, err := callGo(t, r, nil)
	if err != nil || !strings.Contains(out, "licence check") || strings.Contains(out, "loved") {
		t.Fatal(out, err)
	}
}

func TestUiOpenUsesTheLocalAPIsOpenAndItsChecks(t *testing.T) {
	g := newTextRig(t)
	api := localapi.New(t.TempDir())
	var mu sync.Mutex
	var events []any
	api.Attach(g.reg, g.env, "0.7.0", func(name string, data any) {
		mu.Lock()
		defer mu.Unlock()
		events = append(events, name, data)
	}, nil)
	svc := &plugin.Services{Open: api.OpenPlace}
	r := runPlugin(t, svc, nil, `glossa.register({ async go() {
	  await glossa.ui.open({ kind: "passage", ref: "John 3:16" });
	  await glossa.ui.open({ kind: "book", bookId: "b1", place: { page: 12 } });
	  await glossa.ui.open({ kind: "sermon", id: "s1" });
	  await glossa.ui.open({ kind: "search", query: "grace" });
	  try { await glossa.ui.open({ kind: "passage", ref: "nonsense" }); return "opened"; } catch (e) { return e.message; }
	} });`)
	inv, err := r.Start("go", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	ev, err := inv.Next(context.Background())
	if err != nil || ev.Err != nil || !strings.Contains(string(ev.Result), "not a passage Glossa knows") {
		t.Fatalf("%+v %v", ev, err)
	}
	mu.Lock()
	defer mu.Unlock()
	got, _ := json.Marshal(events)
	want := `["localapi:open",{"address":"#passage/John%203:16"},"localapi:open",{"address":"#book/b1?page=12"},"localapi:open",{"address":"#sermons/s1"},"localapi:open",{"search":"grace"}]`
	if string(got) != want {
		t.Fatalf("events\n%s\nwant\n%s", got, want)
	}
	// On its own, the same plugin opens nothing.
	events = nil
	if _, err := callGo(t, r, nil); err == nil || len(events) != 0 {
		t.Fatal("a plugin opened a place on its own", err, events)
	}
}

// noCopy is a Bible whose licence does not allow keeping a copy of its text.
func noCopy() licence.Licence {
	l := lic(licence.PersonalPurchase)
	l.Store = false
	return l
}
