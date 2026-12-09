package plugin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A command call and a call the person started can be running in the same plugin at once. Asking "is a person using this plugin"
// of the whole runtime would let the command open places and ask questions because of the other call. It is asked of each call.
func TestACommandOverlappingAPersonsCallStillCannotOpenOrAsk(t *testing.T) {
	g := newRig(t)
	gate := make(chan struct{})
	started := make(chan struct{}, 1)
	var opened []map[string]any
	g.svc.Open = func(_ context.Context, target map[string]any) error {
		opened = append(opened, target)
		if target["query"] == "wait" {
			started <- struct{}{}
			<-gate // the person's call stays in progress until the test lets it go
		}
		return nil
	}
	code := `glossa.register({
	  async menu() {
	    await glossa.ui.open({ kind: "search", query: "wait" });
	    // Back after the wait, still the person's call: a question is allowed.
	    return await glossa.ui.dialog({ title: "Which one", fields: [{ id: "a", type: "text", label: "A" }] });
	  },
	  async command(id, args) {
	    const out = [];
	    for (const attempt of [
	      () => glossa.ui.open({ kind: "search", query: "from the command" }),
	      () => glossa.ui.dialog({ title: "Which one", fields: [{ id: "a", type: "text", label: "A" }] }),
	      async () => { await Promise.resolve(); return glossa.ui.open({ kind: "search", query: "later" }); },
	      async () => { await Promise.resolve(); return glossa.ui.dialog({ title: "Which one", fields: [{ id: "a", type: "text", label: "A" }] }); },
	    ]) {
	      try { await attempt(); out.push("allowed"); } catch (e) { out.push(e.message); }
	    }
	    return out;
	  } });`
	r := g.run(t, withPerms(), code)
	person, err := r.Start("menu", nil, true)
	if err != nil {
		t.Fatal(err)
	}
	<-started // the person's call is now waiting inside ui.open
	cmd, err := r.StartArgs("command", []any{"x", map[string]any{}, map[string]any{"via": "command"}}, false)
	if err != nil {
		t.Fatal(err)
	}
	ev, err := cmd.Next(context.Background())
	if err != nil || ev.Kind != "done" || ev.Err != nil {
		t.Fatalf("%+v %v", ev, err)
	}
	var got []string
	if err := json.Unmarshal(ev.Result, &got); err != nil || len(got) != 4 {
		t.Fatal(string(ev.Result), err)
	}
	for i, s := range got {
		if !strings.Contains(s, "only be") {
			t.Errorf("attempt %d inside the command: %q", i, s)
		}
	}
	if len(opened) != 1 {
		t.Fatalf("the command opened something: %v", opened)
	}
	// The person's call carries on as theirs: its question reaches the person.
	close(gate)
	ev, err = person.Next(context.Background())
	if err != nil || ev.Kind != "dialog" || ev.Dialog == nil {
		t.Fatalf("the person's call did not get to ask: %+v %v", ev, err)
	}
	r.ReplyDialog(ev.Dialog.ID, json.RawMessage(`{"a":"yes"}`))
	ev, err = person.Next(context.Background())
	if err != nil || ev.Kind != "done" || ev.Err != nil || !strings.Contains(string(ev.Result), "yes") {
		t.Fatalf("%+v %v", ev, err)
	}
}

// pluginWith writes a plugin folder with commands and returns its path.
func pluginWith(t *testing.T, manifest map[string]any, code string) string {
	t.Helper()
	dir := t.TempDir()
	m := map[string]any{"id": "cmd-demo", "name": "Command demo", "version": "1.0.0", "author": "Someone", "licence": "MIT",
		"minGlossa": "0.7.0", "apiVersion": 1, "kind": "tool", "main": "main.js", "permissions": []string{}}
	for k, v := range manifest {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.js"), []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

const demoCode = `glossa.register({
  async command(id, args, context) {
    if (id === "echo") return { text: "Said " + args.words, data: { words: args.words, count: args.count || 0, via: context.via } };
    if (id === "plain") return "just a sentence";
    if (id === "spin") { for (;;) {} }
    if (id === "boom") throw new Error("it broke");
    if (id === "peek") { try { await glossa.items.list({}); return "read"; } catch (e) { return e.message; } }
    if (id === "ask") { try { await glossa.ui.dialog({ title: "Sure?", fields: [{ id: "a", type: "text", label: "A" }] }); return "asked"; } catch (e) { return e.message; } }
    return null;
  } });`

func demoCommands() []map[string]any {
	return []map[string]any{
		{"id": "echo", "description": "Say the words back", "args": map[string]any{
			"words": map[string]any{"type": "string", "description": "What to say", "required": true},
			"count": map[string]any{"type": "integer", "description": "How many"},
			"mode":  map[string]any{"type": "string", "description": "How", "enum": []string{"loud", "soft"}}}},
		{"id": "plain", "description": "Return a sentence"},
		{"id": "spin", "description": "Never finishes"},
		{"id": "boom", "description": "Fails"},
		{"id": "peek", "description": "Try to read items"},
		{"id": "ask", "description": "Try to ask the person"},
	}
}

func installDemo(t *testing.T, g *mgr, manifest map[string]any, code string) string {
	t.Helper()
	dir := pluginWith(t, manifest, code)
	if err := g.run(t, "plugin.install", InstallParams{Path: dir, Approved: true}, nil); err != nil {
		t.Fatal(err)
	}
	return "cmd-demo"
}

func described(g *mgr, id string) (command_ bool, d struct {
	Writes, Text, Secret, Internal bool
}) {
	x, ok := g.reg.Describe(id)
	return ok, struct{ Writes, Text, Secret, Internal bool }{x.Writes, x.Text, x.Secret, x.Internal}
}

func runCmd(g *mgr, id string, params string) (map[string]any, error) {
	res, err := g.reg.Run(context.Background(), g.env, id, json.RawMessage(params))
	if err != nil {
		return nil, err
	}
	b, _ := json.Marshal(res)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return out, nil
}

func TestACommandIsThereOnlyWhileItsPluginIsInstalledAndOn(t *testing.T) {
	g := newMgr(t, nil)
	installDemo(t, g, map[string]any{"commands": demoCommands()}, demoCode)
	const echo = "plugin.cmd-demo.echo"
	has := func() bool { ok, _ := described(g, echo); return ok }
	if has() {
		t.Fatal("a plugin that is off has its commands listed")
	}
	if err := g.run(t, "plugin.enable", IDParams{ID: "cmd-demo"}, nil); err != nil {
		t.Fatal(err)
	}
	if !has() {
		t.Fatal("the command is not there while the plugin is on")
	}
	// It shows like any command, with the schema the plugin declared.
	d, _ := g.reg.Describe(echo)
	if d.Summary != "Say the words back" || d.Params.Properties["count"].Type != "integer" || len(d.Params.Required) != 1 || d.Params.Required[0] != "words" || len(d.Params.Properties["mode"].Enum) != 2 {
		t.Fatalf("%+v", d)
	}
	// Turning it off takes them away; on puts them back.
	if err := g.run(t, "plugin.disable", IDParams{ID: "cmd-demo"}, nil); err != nil {
		t.Fatal(err)
	}
	if has() {
		t.Fatal("still there after turning the plugin off")
	}
	_ = g.run(t, "plugin.enable", IDParams{ID: "cmd-demo"}, nil)
	if !has() {
		t.Fatal("not back after turning it on")
	}
	// The master switch takes every plugin's commands away, and gives them back.
	if _, err := g.m.allOff(context.Background(), g.env, AllOffParams{Off: true}); err != nil {
		t.Fatal(err)
	}
	if has() {
		t.Fatal("still there while all plugins are off")
	}
	if _, err := g.m.allOff(context.Background(), g.env, AllOffParams{Off: false}); err != nil {
		t.Fatal(err)
	}
	if !has() {
		t.Fatal("not back after all plugins came back on")
	}
	// Removing the plugin takes them away for good.
	if err := g.run(t, "plugin.remove", RemoveParams{ID: "cmd-demo"}, nil); err != nil {
		t.Fatal(err)
	}
	if has() {
		t.Fatal("still there after the plugin was removed")
	}
	// An update that drops a command drops it.
	installDemo(t, g, map[string]any{"commands": demoCommands()}, demoCode)
	_ = g.run(t, "plugin.enable", IDParams{ID: "cmd-demo"}, nil)
	installDemo(t, g, map[string]any{"version": "1.1.0", "commands": demoCommands()[1:2]}, demoCode)
	if has() {
		t.Fatal("an update that no longer has the command still lists it")
	}
	if ok, _ := described(g, "plugin.cmd-demo.plain"); !ok {
		t.Fatal("the update's own command is missing")
	}
}

func TestACommandRunsUnderThePluginsOwnPermissionsAndLimits(t *testing.T) {
	g := newMgr(t, nil)
	installDemo(t, g, map[string]any{"commands": demoCommands()}, demoCode)
	_ = g.run(t, "plugin.enable", IDParams{ID: "cmd-demo"}, nil)
	out, err := runCmd(g, "plugin.cmd-demo.echo", `{"words":"hi","count":2}`)
	if err != nil || out["text"] != "Said hi" || out["data"].(map[string]any)["count"] != float64(2) || out["data"].(map[string]any)["via"] != "command" {
		t.Fatal(out, err)
	}
	if out, err = runCmd(g, "plugin.cmd-demo.plain", ``); err != nil || out["text"] != "just a sentence" || out["data"] != nil {
		t.Fatal(out, err)
	}
	// Arguments are held to what was declared.
	for _, bad := range []string{`{}`, `{"words":3}`, `{"words":"a","count":1.5}`, `{"words":"a","other":1}`, `{"words":"a","mode":"medium"}`} {
		if _, err := runCmd(g, "plugin.cmd-demo.echo", bad); err == nil || !strings.Contains(err.Error(), "bad_params") {
			t.Errorf("%s: %v", bad, err)
		}
	}
	// It has no permissions, so what needs one throws, and it may not ask the person anything.
	if out, err = runCmd(g, "plugin.cmd-demo.peek", ``); err != nil || !strings.Contains(out["text"].(string), "didn't ask") {
		t.Fatal(out, err)
	}
	if out, err = runCmd(g, "plugin.cmd-demo.ask", ``); err != nil || !strings.Contains(out["text"].(string), "only be asked while the person is using the plugin") {
		t.Fatal(out, err)
	}
	// A failure is a plain error, and a plugin that runs too long is stopped.
	if _, err = runCmd(g, "plugin.cmd-demo.boom", ``); err == nil || !strings.Contains(err.Error(), "it broke") {
		t.Fatal(err)
	}
	if _, err = runCmd(g, "plugin.cmd-demo.spin", ``); err == nil || !strings.Contains(err.Error(), "plugin_stopped") {
		t.Fatal(err)
	}
	if _, err = runCmd(g, "plugin.cmd-demo.echo", `{"words":"hi"}`); err == nil || !strings.Contains(err.Error(), "plugin_stopped") {
		t.Fatal("a stopped plugin answered:", err)
	}
}

func TestWhatACommandIsMarkedAs(t *testing.T) {
	g := newMgr(t, nil)
	// No permission that can change the library, and it does not say it writes: read-only. No text.read: not marked as text.
	installDemo(t, g, map[string]any{"commands": demoCommands()}, demoCode)
	_ = g.run(t, "plugin.enable", IDParams{ID: "cmd-demo"}, nil)
	_, d := described(g, "plugin.cmd-demo.plain")
	if d.Writes || d.Text || d.Secret || d.Internal {
		t.Fatalf("%+v", d)
	}
	_ = g.run(t, "plugin.remove", RemoveParams{ID: "cmd-demo"}, nil)

	// A plugin that can change the library writes whatever its commands say, and one with text.read returns text.
	cmds := demoCommands()
	cmds[0]["writes"] = true
	installDemo(t, g, map[string]any{"commands": cmds, "permissions": []string{"items.write", "text.read"}}, demoCode)
	_ = g.run(t, "plugin.enable", IDParams{ID: "cmd-demo"}, nil)
	for _, id := range []string{"echo", "plain"} {
		_, d = described(g, "plugin.cmd-demo."+id)
		if !d.Writes || !d.Text || d.Secret || d.Internal {
			t.Errorf("%s: %+v", id, d)
		}
	}
	_ = g.run(t, "plugin.remove", RemoveParams{ID: "cmd-demo"}, nil)

	// A plugin that cannot change the library writes only when a command says so (lint refuses it saying so with no such permission).
	installDemo(t, g, map[string]any{"commands": demoCommands(), "permissions": []string{"items.read"}}, demoCode)
	_ = g.run(t, "plugin.enable", IDParams{ID: "cmd-demo"}, nil)
	if _, d = described(g, "plugin.cmd-demo.echo"); d.Writes || d.Text {
		t.Fatalf("%+v", d)
	}
}

func TestLintRefusesBadCommands(t *testing.T) {
	long := strings.Repeat("x", 301)
	many := make([]map[string]any, 21)
	for i := range many {
		many[i] = map[string]any{"id": "c" + strings.Repeat("a", i+1), "description": "d"}
	}
	cases := []struct {
		name     string
		manifest map[string]any
		want     string
	}{
		{"capital id", map[string]any{"commands": []map[string]any{{"id": "Summarize", "description": "d"}}}, "not allowed"},
		{"dash id", map[string]any{"commands": []map[string]any{{"id": "sum-up", "description": "d"}}}, "not allowed"},
		{"repeated id", map[string]any{"commands": []map[string]any{{"id": "a", "description": "d"}, {"id": "a", "description": "d"}}}, "share the id"},
		{"no description", map[string]any{"commands": []map[string]any{{"id": "a"}}}, "no description"},
		{"long description", map[string]any{"commands": []map[string]any{{"id": "a", "description": long}}}, "too long"},
		{"too many", map[string]any{"commands": many}, "at most 20"},
		{"writes with no permission", map[string]any{"commands": []map[string]any{{"id": "a", "description": "d", "writes": true}}, "permissions": []string{"items.read"}}, "says it writes"},
		{"bad arg type", map[string]any{"commands": []map[string]any{{"id": "a", "description": "d", "args": map[string]any{"x": map[string]any{"type": "object", "description": "d"}}}}}, "type"},
		{"bad arg name", map[string]any{"commands": []map[string]any{{"id": "a", "description": "d", "args": map[string]any{"NoteID": map[string]any{"type": "string", "description": "d"}}}}}, "not allowed"},
	}
	for _, c := range cases {
		rep := Check(pluginWith(t, c.manifest, demoCode))
		if rep.OK() || !strings.Contains(strings.Join(rep.Problems, "\n"), c.want) {
			t.Errorf("%s: %v", c.name, rep.Problems)
		}
	}
	// A good one passes, and a theme or sync plugin may not have any.
	if rep := Check(pluginWith(t, map[string]any{"commands": demoCommands(), "permissions": []string{"items.write"}}, demoCode)); !rep.OK() || !strings.Contains(rep.AddsCommands, "Adds commands other apps can run: echo, plain") || !strings.Contains(rep.AddsCommands, "change your library") {
		t.Fatalf("%v %q", rep.Problems, rep.AddsCommands)
	}
	// Commands with no handler to answer them are found by the lint.
	m := Manifest{Commands: []Command{{ID: "a", Description: "d"}}}
	if got := Lint(m, `glossa.register({ menu() {} });`); len(got) != 1 || !strings.Contains(got[0], `"command"`) {
		t.Fatal(got)
	}
}
