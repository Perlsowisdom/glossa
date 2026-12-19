package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/command/core"
	"github.com/Perlsowisdom/glossa/internal/store"
)

type client struct {
	in  io.WriteCloser
	out *bufio.Reader
}

func start(t *testing.T) *client {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "library.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	reg := command.NewRegistry()
	core.Register(reg)
	// Two commands to refuse: one takes a secret, one is only for the interface.
	reg.Add(
		command.Define("test.set_key", "Store a key.", true, func(context.Context, *command.Env, struct {
			Key string `json:"key" desc:"The key"`
		}) (struct{}, error) {
			return struct{}{}, nil
		}),
		command.Define("test.layout", "Draw the interface.", false, func(context.Context, *command.Env, struct{}) (struct{}, error) {
			return struct{}{}, nil
		}),
	)
	reg.MarkSecret("test.set_key")
	reg.MarkInternal("test.layout")
	echo := Custom{Name: "echo", Description: "Say back the text.",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}},
		Call: func(_ context.Context, args json.RawMessage) (string, bool) {
			var a struct{ Text string }
			json.Unmarshal(args, &a)
			return "echo: " + a.Text, false
		}}
	s := &Server{Reg: reg, Env: &command.Env{Store: st}, Name: "glossa", Version: "test", Core: []Custom{echo}}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go func() {
		s.Serve(context.Background(), inR, outW)
		outW.Close()
	}()
	t.Cleanup(func() { inW.Close() })
	return &client{in: inW, out: bufio.NewReader(outR)}
}

func (c *client) send(t *testing.T, msg string) {
	t.Helper()
	if _, err := io.WriteString(c.in, msg+"\n"); err != nil {
		t.Fatal(err)
	}
}

func (c *client) recv(t *testing.T) map[string]any {
	t.Helper()
	line, err := c.out.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		t.Fatalf("%v: %s", err, line)
	}
	return m
}

func (c *client) rpc(t *testing.T, msg string) map[string]any {
	t.Helper()
	c.send(t, msg)
	return c.recv(t)
}

func errCode(m map[string]any) float64 {
	e, _ := m["error"].(map[string]any)
	c, _ := e["code"].(float64)
	return c
}

func TestInitializeAndNotifications(t *testing.T) {
	c := start(t)
	r := c.rpc(t, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`)
	res := r["result"].(map[string]any)
	if res["protocolVersion"] != "2024-11-05" || res["capabilities"].(map[string]any)["tools"] == nil {
		t.Fatalf("initialize: %v", r)
	}
	r = c.rpc(t, `{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`)
	if r["result"].(map[string]any)["protocolVersion"] != versions[0] {
		t.Fatalf("negotiation: %v", r)
	}
	// A notification, even an unknown one, gets no reply: the next response is for the ping.
	c.send(t, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	c.send(t, `{"jsonrpc":"2.0","method":"nonsense"}`)
	r = c.rpc(t, `{"jsonrpc":"2.0","id":"p","method":"ping"}`)
	if r["id"] != "p" || r["error"] != nil {
		t.Fatalf("ping: %v", r)
	}
}

func callTool(t *testing.T, c *client, name, args string) (map[string]any, string, bool) {
	t.Helper()
	r := c.rpc(t, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"`+name+`","arguments":`+args+`}}`)
	res, ok := r["result"].(map[string]any)
	if !ok {
		t.Fatalf("%s: %v", name, r)
	}
	text := res["content"].([]any)[0].(map[string]any)["text"].(string)
	return res, text, res["isError"] == true
}

func TestToolsListIsCoreAndGateway(t *testing.T) {
	c := start(t)
	r := c.rpc(t, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
	var names []string
	byName := map[string]map[string]any{}
	for _, x := range r["result"].(map[string]any)["tools"].([]any) {
		tl := x.(map[string]any)
		names = append(names, tl["name"].(string))
		byName[tl["name"].(string)] = tl
	}
	if strings.Join(names, ",") != "echo,find_command,run_command" {
		t.Fatalf("tools: %v", names)
	}
	if a := byName["echo"]["annotations"].(map[string]any); a["readOnlyHint"] != true || a["destructiveHint"] != false {
		t.Fatalf("echo annotations: %v", a)
	}
	if a := byName["find_command"]["annotations"].(map[string]any); a["readOnlyHint"] != true {
		t.Fatalf("find annotations: %v", a)
	}
	if a := byName["run_command"]["annotations"].(map[string]any); a["readOnlyHint"] != false || a["destructiveHint"] != true {
		t.Fatalf("run annotations: %v", a)
	}
	if req := byName["run_command"]["inputSchema"].(map[string]any)["required"].([]any); len(req) != 1 || req[0] != "id" {
		t.Fatalf("run schema: %v", byName["run_command"]["inputSchema"])
	}
}

func TestCoreToolRuns(t *testing.T) {
	c := start(t)
	_, text, isErr := callTool(t, c, "echo", `{"text":"grace"}`)
	if isErr || text != "echo: grace" {
		t.Fatalf("echo: %q %v", text, isErr)
	}
}

func TestFindCommand(t *testing.T) {
	c := start(t)
	res, text, isErr := callTool(t, c, "find_command", `{"query":"create note"}`)
	if isErr {
		t.Fatal(text)
	}
	sc := res["structuredContent"].(map[string]any)
	cmds := sc["commands"].([]any)
	if len(cmds) == 0 || len(cmds) > 15 {
		t.Fatalf("matches: %v", text)
	}
	first := cmds[0].(map[string]any)
	if first["id"] != "note.create" || first["writes"] != true || first["summary"] == "" {
		t.Fatalf("first match: %v", first)
	}
	props := first["params"].(map[string]any)["properties"].(map[string]any)
	if props["body"].(map[string]any)["type"] != "string" || props["ref"] == nil {
		t.Fatalf("params: %v", first["params"])
	}

	// A parameter name finds the command; secret and internal commands are never listed.
	_, text, _ = callTool(t, c, "find_command", `{"query":"locator"}`)
	if !strings.Contains(text, "note.create") {
		t.Fatalf("parameter search: %s", text)
	}
	for _, q := range []string{"key", "store a key", "test", "interface layout"} {
		_, text, _ = callTool(t, c, "find_command", `{"query":"`+q+`"}`)
		if strings.Contains(text, "test.set_key") || strings.Contains(text, "test.layout") {
			t.Fatalf("find_command %q listed a refused command: %s", q, text)
		}
	}

	// No words: the areas and their counts.
	res, text, _ = callTool(t, c, "find_command", `{}`)
	areas := res["structuredContent"].(map[string]any)["areas"].([]any)
	if len(areas) == 0 || !strings.Contains(text, `"area":"note"`) || strings.Contains(text, `"area":"test"`) {
		t.Fatalf("areas: %s", text)
	}
	if _, text, _ = callTool(t, c, "find_command", `{"query":"zzzzqq"}`); !strings.Contains(text, "Nothing matched") {
		t.Fatalf("no match: %s", text)
	}
}

func TestRunCommand(t *testing.T) {
	c := start(t)
	res, text, isErr := callTool(t, c, "run_command", `{"id":"verse.parse","params":{"ref":"John 3:16"}}`)
	sc, _ := res["structuredContent"].(map[string]any)
	if isErr || sc["start"] != float64(43003016) || !strings.Contains(text, "43003016") {
		t.Fatalf("verse.parse: %v", res)
	}
	// A change goes through, and what it made can be read back.
	if _, text, isErr = callTool(t, c, "run_command", `{"id":"note.create","params":{"body":"hi","ref":"Ps 23"}}`); isErr {
		t.Fatal(text)
	}
	if _, text, _ = callTool(t, c, "run_command", `{"id":"note.list","params":{"ref":"Ps 23:1"}}`); !strings.Contains(text, `"hi"`) {
		t.Fatalf("note.list: %s", text)
	}
	// Errors keep their codes.
	if _, text, isErr = callTool(t, c, "run_command", `{"id":"verse.parse","params":{}}`); !isErr || !strings.Contains(text, "bad_params") {
		t.Fatalf("bad params: %s", text)
	}
	if _, text, isErr = callTool(t, c, "run_command", `{"id":"note.creat"}`); !isErr || !strings.Contains(text, "unknown_command") || !strings.Contains(text, "note.create") {
		t.Fatalf("unknown command: %s", text)
	}
	if _, text, isErr = callTool(t, c, "run_command", `{}`); !isErr || !strings.Contains(text, "bad_params") {
		t.Fatalf("no id: %s", text)
	}
}

func TestRunCommandRefusesSecretAndInternal(t *testing.T) {
	c := start(t)
	_, text, isErr := callTool(t, c, "run_command", `{"id":"test.set_key","params":{"key":"sk-123"}}`)
	if !isErr || !strings.Contains(text, "Type this in Glossa's Settings; it isn't sent through other apps.") {
		t.Fatalf("secret: %s", text)
	}
	_, text, isErr = callTool(t, c, "run_command", `{"id":"test.layout"}`)
	if !isErr || !strings.Contains(text, "only for Glossa's own interface") {
		t.Fatalf("internal: %s", text)
	}
	// Only the desktop, which asks first, may overwrite a file with an export.
	_, text, isErr = callTool(t, c, "run_command", `{"id":"export.make","params":{"path":"C:/x/thesis","format":"docx","replace":true}}`)
	if !isErr || !strings.Contains(text, "can't overwrite a file") {
		t.Fatalf("export replace: %s", text)
	}
	// An old per-command tool name is not a tool any more.
	if r := c.rpc(t, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"note_create"}}`); errCode(r) != codeInvalidParams {
		t.Fatalf("per-command tool: %v", r)
	}
}

func TestProtocolErrors(t *testing.T) {
	c := start(t)
	if r := c.rpc(t, `{"jsonrpc":"2.0","id":1,"method":"resources/list"}`); errCode(r) != codeMethodNotFound {
		t.Fatalf("unknown method: %v", r)
	}
	r := c.rpc(t, `{not json`)
	if errCode(r) != codeParse || r["id"] != nil {
		t.Fatalf("malformed: %v", r)
	}
	if r := c.rpc(t, `{"jsonrpc":"1.0","id":1,"method":"ping"}`); errCode(r) != codeInvalidRequest {
		t.Fatalf("bad version: %v", r)
	}
}
