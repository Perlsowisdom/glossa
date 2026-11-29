package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/connect"
	"github.com/Perlsowisdom/glossa/internal/document"
	"github.com/Perlsowisdom/glossa/internal/integrations/secrets"
)

// anyRig runs the real built-in Any plugin (the shipped bundle) in a real plugin manager over a real library,
// against a fake Any on a free loopback port. The plugin is installed from a copy of its folder whose manifest
// declares the fake's ports and no others, so a test can never reach a real Any app.
type anyRig struct {
	t       *testing.T
	fake    *fakeAny
	m       *Manager
	reg     *command.Registry
	env     *command.Env
	keys    *secrets.Memory
	dir     string
	dead    int // a port nothing listens on, declared like the fake's
	dialogs []DialogSpec
}

func freePort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port
}

// anyFolder is the shipped plugin folder with its loopback ports replaced by these.
func anyFolder(t *testing.T, ports ...int) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	src := BuiltIn()
	for _, name := range []string{"plugin.json", "main.js", "README.md"} {
		b, err := fs.ReadFile(src, "any/"+name)
		if err != nil {
			t.Fatal(err)
		}
		if name == "plugin.json" {
			var m map[string]any
			if err := json.Unmarshal(b, &m); err != nil {
				t.Fatal(err)
			}
			var perms []any
			for _, p := range m["permissions"].([]any) {
				if s := p.(string); !strings.HasPrefix(s, "net:loopback:") || s == "net:loopback:ask" {
					perms = append(perms, s)
				}
			}
			for _, p := range ports {
				perms = append(perms, fmt.Sprintf("net:loopback:%d", p))
			}
			m["permissions"] = perms
			b, _ = json.Marshal(m)
		}
		out["any/"+name] = &fstest.MapFile{Data: b}
	}
	return out
}

// newAnyRig makes the rig. extra are more loopback ports the plugin declares (for a test's own servers).
func newAnyRig(t *testing.T, extra ...int) *anyRig {
	t.Helper()
	reg := command.NewRegistry()
	core.Register(reg)
	document.Register(reg)
	g := &anyRig{t: t, fake: newFakeAny(t), keys: secrets.NewMemory(), dir: t.TempDir(), reg: reg, dead: freePort(t)}
	g.env = &command.Env{Store: openStore(t)}
	g.m = NewManager(g.dir, g.keys, reg, anyFolder(t, append([]int{g.fake.port(), g.dead}, extra...)...))
	g.m.Net = NetConfig{Rate: 1000, Burst: 1000}
	g.m.Limits = Limits{Step: 5 * time.Second, Call: 30 * time.Second, DialogWait: 10 * time.Second, MaxPending: 16, MaxCode: MaxCodeBytes}
	t.Cleanup(g.m.Close)
	if _, err := g.m.addBack(context.Background(), g.env, IDParams{ID: "any"}); err != nil {
		t.Fatal(err)
	}
	g.setting("candidates", []string{g.fake.addr()}) // before it is turned on: it never looks at the usual ports
	if _, err := g.m.enable(context.Background(), g.env, IDParams{ID: "any"}); err != nil {
		t.Fatal(err)
	}
	return g
}

func (g *anyRig) setting(key string, v any) {
	g.t.Helper()
	raw, _ := json.Marshal(v)
	if _, err := g.m.setSetting(context.Background(), g.env, SetSettingParams{ID: "any", Key: key, Value: raw}); err != nil {
		g.t.Fatal(err)
	}
}

// script is what the person answers, by what a form says.
type script struct {
	supertag string            // the supertag to choose, by its label
	space    string            // the space to choose, by its label
	mapping  map[string]string // property label -> Glossa field label ("Leave empty" for none); others keep their suggestion
	keep     string            // glossa, any or copy
	query    string            // the words typed to find a page
	page     string            // the page to bring in, by part of its label
	close    string            // close the form with this title without answering
	before   func(DialogSpec)  // runs when a form appears
}

func labelOf(opts []Option, value string) string {
	for _, o := range opts {
		if o.Value == value {
			return o.Label
		}
	}
	return value
}

func valueOfLabel(opts []Option, label string) (string, bool) {
	for _, o := range opts {
		if o.Label == label || strings.Contains(o.Label, label) && label != "" {
			return o.Value, true
		}
	}
	return "", false
}

func (s *script) answer(spec DialogSpec) map[string]any {
	if s == nil {
		return nil
	}
	if s.before != nil {
		s.before(spec)
	}
	if s.close != "" && spec.Title == s.close {
		return nil
	}
	out := map[string]any{}
	for _, f := range spec.Fields {
		switch f.Type {
		case "select":
			v, _ := f.Default.(string)
			switch f.ID {
			case "space":
				if s.space != "" {
					v, _ = valueOfLabel(f.Options, s.space)
				}
			case "type":
				if s.supertag != "" {
					v, _ = valueOfLabel(f.Options, s.supertag)
				}
			case "keep":
				if s.keep != "" {
					v = s.keep
				}
			case "page":
				if s.page != "" {
					v, _ = valueOfLabel(f.Options, s.page)
				}
			}
			out[f.ID] = v
		case "text":
			if f.ID == "query" {
				out[f.ID] = s.query
			}
		case "mapping":
			rows := map[string]string{}
			for _, r := range f.Rows {
				v := r.Value
				if want, ok := s.mapping[r.Label]; ok {
					if want == "" || want == "Leave empty" {
						v = ""
					} else if got, ok := valueOfLabel(r.Options, want); ok {
						v = got
					} else {
						panic("a row " + r.Label + " does not offer " + want)
					}
				}
				rows[r.ID] = v
			}
			out[f.ID] = rows
		}
	}
	return out
}

// call runs a plugin handler the way the interface does, answering its forms with s.
func (g *anyRig) call(handler string, arg map[string]any, s *script) (notices []string, result json.RawMessage, err error) {
	g.t.Helper()
	ctx := context.Background()
	out, err := g.m.invoke(ctx, g.env, InvokeParams{ID: "any", Handler: handler, Arg: arg})
	for err == nil {
		notices = append(notices, out.Notices...)
		if out.Done {
			return notices, out.Result, nil
		}
		g.dialogs = append(g.dialogs, out.Dialog.Spec)
		var vals json.RawMessage
		if a := s.answer(out.Dialog.Spec); a != nil {
			vals, _ = json.Marshal(a)
		}
		out, err = g.m.reply(ctx, g.env, ReplyParams{Call: out.Call, Dialog: out.Dialog.ID, Values: vals})
	}
	return notices, nil, err
}

func (g *anyRig) menu(id, where, itemID string, s *script) ([]string, error) {
	g.t.Helper()
	n, _, err := g.call("menu", map[string]any{"id": id, "where": where, "itemId": itemID}, s)
	return n, err
}

func (g *anyRig) button(id string, s *script) ([]string, error) {
	g.t.Helper()
	n, _, err := g.call("button", map[string]any{"id": id}, s)
	return n, err
}

func (g *anyRig) mustMenu(id, where, itemID string, s *script) []string {
	g.t.Helper()
	n, err := g.menu(id, where, itemID, s)
	if err != nil {
		g.t.Fatalf("%s: %v", id, err)
	}
	return n
}

func (g *anyRig) mustButton(id string, s *script) []string {
	g.t.Helper()
	n, err := g.button(id, s)
	if err != nil {
		g.t.Fatalf("%s: %v", id, err)
	}
	return n
}

// pair does what the person does: presses Pair with Any, and chooses the space.
func (g *anyRig) pair(space string) {
	g.t.Helper()
	g.fake.forget()
	g.mustButton("pair", &script{space: space})
	g.dialogs = nil
}

func (g *anyRig) entries(where string) []MenuEntry {
	g.t.Helper()
	out, err := g.m.menu(context.Background(), g.env, MenuParams{Where: where})
	if err != nil {
		g.t.Fatal(err)
	}
	return out.Entries
}

func (g *anyRig) labels(where string) string {
	var ls []string
	for _, e := range g.entries(where) {
		ls = append(ls, e.Label)
	}
	return strings.Join(ls, " | ")
}

func (g *anyRig) buttons() string {
	g.t.Helper()
	c, err := g.m.card(context.Background(), g.env, IDParams{ID: "any"})
	if err != nil {
		g.t.Fatal(err)
	}
	var ls []string
	for _, b := range c.Buttons {
		ls = append(ls, b.Label)
	}
	return strings.Join(ls, " | ")
}

func (g *anyRig) status() []StatusLine {
	g.t.Helper()
	c, err := g.m.card(context.Background(), g.env, IDParams{ID: "any"})
	if err != nil {
		g.t.Fatal(err)
	}
	if c.Problem != "" {
		g.t.Fatal("the card could not be read:", c.Problem)
	}
	return c.Status
}

func (g *anyRig) statusText() string {
	var ts []string
	for _, l := range g.status() {
		ts = append(ts, l.Text)
	}
	return strings.Join(ts, " | ")
}

func (g *anyRig) sync(reason connect.SyncReason) (connect.SyncOutcome, error) {
	g.t.Helper()
	return pluginSyncer{g.m, "any"}.Sync(context.Background(), g.env, reason)
}

func (g *anyRig) usable() bool {
	return pluginSyncer{g.m, "any"}.Usable(context.Background(), g.env)
}

func (g *anyRig) resolve(kind, id, choice string) error {
	g.t.Helper()
	_, _, err := g.call("resolve", map[string]any{"kind": kind, "itemId": id, "choice": choice}, nil)
	return err
}

// Glossa's side ---------------------------------------------------------------------------------------

func (g *anyRig) run(id string, params any, out any) {
	g.t.Helper()
	raw, _ := json.Marshal(params)
	res, err := g.reg.Run(context.Background(), g.env, id, raw)
	if err != nil {
		g.t.Fatalf("%s: %v", id, err)
	}
	if out != nil {
		b, _ := json.Marshal(res)
		json.Unmarshal(b, out)
	}
}

func (g *anyRig) note(title, body, ref string, tags ...string) string {
	g.t.Helper()
	var n core.Note
	g.run("note.create", core.NoteCreateParams{Title: title, Body: body, Ref: ref, Tags: tags}, &n)
	return n.ID
}

func (g *anyRig) getNote(id string) core.Note {
	g.t.Helper()
	var n core.Note
	g.run("note.get", map[string]string{"id": id}, &n)
	return n
}

func (g *anyRig) setNote(id string, fields map[string]any) {
	g.t.Helper()
	fields["id"] = id
	g.run("note.update", fields, nil)
}

func (g *anyRig) sermon(title, body, passage, preached, theme string) string {
	g.t.Helper()
	var d struct {
		ID string `json:"id"`
	}
	g.run("document.create", map[string]any{"kind": "sermon", "title": title, "body": body, "passage": passage, "preached_on": preached, "theme": theme}, &d)
	return d.ID
}

func (g *anyRig) getDoc(id string) map[string]any {
	g.t.Helper()
	var d map[string]any
	g.run("document.get", map[string]string{"id": id}, &d)
	return d
}

func (g *anyRig) notes() []core.Note {
	g.t.Helper()
	var l []core.Note
	g.run("note.list", map[string]any{"limit": 100}, &l)
	return l
}

func (g *anyRig) link(kind, id string) *Link {
	g.t.Helper()
	l, err := StoreLinks{Store: g.env.Store}.Get(context.Background(), "device", "any", kind, id)
	if err != nil {
		g.t.Fatal(err)
	}
	return l
}

func (g *anyRig) linkCount() int {
	l, _ := StoreLinks{Store: g.env.Store}.List(context.Background(), "device", "any", "")
	return len(l)
}

// msgOf is the sentence an error says, without its code.
func msgOf(err error) string {
	var ce *command.Error
	if errors.As(err, &ce) {
		return ce.Message
	}
	return err.Error()
}

func anyHas(list []string, sub string) bool {
	for _, s := range list {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}
