package localapi_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/command"
)

// installPlugin installs and turns on a plugin made of a manifest and code, as the person would.
func (r *rig) installPlugin(manifest map[string]any, code string) {
	r.t.Helper()
	dir := r.t.TempDir()
	m := map[string]any{"id": "cmd-demo", "name": "Command demo", "version": "1.0.0", "author": "Someone", "licence": "MIT",
		"minGlossa": "0.7.0", "apiVersion": 1, "kind": "tool", "main": "main.js"}
	for k, v := range manifest {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	if err := os.WriteFile(filepath.Join(dir, "plugin.json"), b, 0o644); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.js"), []byte(code), 0o644); err != nil {
		r.t.Fatal(err)
	}
	env := &command.Env{Store: r.store}
	for _, step := range []struct {
		id     string
		params any
	}{{"plugin.install", map[string]any{"path": dir, "approved": true}}, {"plugin.enable", map[string]any{"id": "cmd-demo"}}} {
		raw, _ := json.Marshal(step.params)
		if _, err := r.reg.Run(context.Background(), env, step.id, raw); err != nil {
			r.t.Fatal(step.id, err)
		}
	}
}

const pluginCode = `glossa.register({ async command(id, args) {
  if (id === "hello") return { text: "Hello " + args.name, data: { name: args.name } };
  if (id === "long") return { text: "x".repeat(80000) };
  return null;
} });`

func TestAPluginCommandIsOfferedAndAWriteNeedsAWriteToken(t *testing.T) {
	r := newRig(t)
	r.on()
	r.installPlugin(map[string]any{
		"permissions": []string{"items.write"},
		"commands":    []map[string]any{{"id": "hello", "description": "Say hello", "args": map[string]any{"name": map[string]any{"type": "string", "description": "Who", "required": true}}}},
	}, pluginCode)
	read := r.token("Reader", "read")
	write := r.token("Writer", "write")
	both := r.token("Editor", "read", "write")
	run := `{"id":"plugin.cmd-demo.hello","params":{"name":"Ann"}}`

	// The plugin has items.write, so Glossa treats every command it adds as writing, whatever the manifest says.
	if st, m, _ := r.call("POST", "/v1/tools/find_command", read, map[string]any{"query": "hello"}); st != 200 || !strings.Contains(m["text"].(string), "plugin.cmd-demo.hello") {
		t.Fatalf("find_command = %d %v", st, m)
	}
	if st, m, _ := r.call("POST", "/v1/tools/run_command", read, json.RawMessage(run)); st != 403 || errCode(m) != "not_allowed" {
		t.Fatalf("a read token ran a writing plugin command: %d %v", st, m)
	}
	st, m, _ := r.call("POST", "/v1/tools/run_command", write, json.RawMessage(run))
	if st != 200 {
		t.Fatalf("a write token: %d %v", st, m)
	}
	if d, _ := m["data"].(map[string]any); d["text"] != "Hello Ann" || d["data"].(map[string]any)["name"] != "Ann" {
		t.Fatalf("%v", m)
	}
	if st, m, _ := r.call("POST", "/v1/tools/run_command", both, json.RawMessage(`{"id":"plugin.cmd-demo.hello","params":{}}`)); st != 400 {
		t.Errorf("a missing argument: %d %v", st, m)
	}
	// Turning the plugin off takes the command away from other apps too.
	raw, _ := json.Marshal(map[string]any{"id": "cmd-demo"})
	if _, err := r.reg.Run(context.Background(), &command.Env{Store: r.store}, "plugin.disable", raw); err != nil {
		t.Fatal(err)
	}
	if st, m, _ := r.call("POST", "/v1/tools/run_command", both, json.RawMessage(run)); st == 200 {
		t.Fatalf("a command of a plugin that is off ran: %v", m)
	}
}

func TestAReadOnlyPluginCommandRunsWithAReadToken(t *testing.T) {
	r := newRig(t)
	r.on()
	r.installPlugin(map[string]any{
		"commands": []map[string]any{{"id": "hello", "description": "Say hello", "args": map[string]any{"name": map[string]any{"type": "string", "description": "Who"}}}},
	}, pluginCode)
	read := r.token("Reader", "read")
	if st, m, _ := r.call("POST", "/v1/tools/run_command", read, json.RawMessage(`{"id":"plugin.cmd-demo.hello","params":{"name":"Ann"}}`)); st != 200 {
		t.Fatalf("%d %v", st, m)
	}
}

func TestWhatATextReadingPluginCommandReturnsGoesThroughTheLicenceGate(t *testing.T) {
	r := newRig(t)
	r.on()
	r.installPlugin(map[string]any{
		"permissions": []string{"text.read"},
		"commands":    []map[string]any{{"id": "long", "description": "Return a lot of text"}},
	}, pluginCode)
	read := r.token("Reader", "read")
	st, m, _ := r.call("POST", "/v1/tools/run_command", read, json.RawMessage(`{"id":"plugin.cmd-demo.long","params":{}}`))
	if st != 200 {
		t.Fatalf("%d %v", st, m)
	}
	d, _ := m["data"].(map[string]any)
	text, _ := d["text"].(string)
	if n := len([]rune(text)); n == 0 || n > 60100 || d["notice"] == nil {
		t.Fatalf("the text was not held to the gate's size: %d characters, notice %v", n, d["notice"])
	}
}
