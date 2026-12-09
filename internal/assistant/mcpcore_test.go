package assistant

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Perlsowisdom/glossa/internal/command"
	"github.com/Perlsowisdom/glossa/internal/mcp"
)

func TestGatewayCoreToolsAreTheTwelveReadsAndTwoWrites(t *testing.T) {
	g := newRig(t, nil)
	d := &Deps{Run: RegistryRunner(g.reg, g.env), Gate: Gate{Local: false}}
	s := &mcp.Server{Reg: g.reg, Env: g.env, Name: "t", Core: CoreMCPTools(d)}
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}` + "\n" +
		// A personal copy goes through the gate, as in mcp-assistant mode.
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"read_book","arguments":{"item_id":"own"}}}` + "\n" +
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"write_note","arguments":{"title":"Grace","body":"Unmerited favour","ref":"Eph 2:8"}}}` + "\n" +
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"list_notes","arguments":{"ref":"Eph 2:8"}}}` + "\n" +
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"write_note","arguments":{"body":""}}}` + "\n")
	var out bytes.Buffer
	if err := s.Serve(context.Background(), in, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	var list struct {
		Result struct {
			Tools []struct {
				Name        string
				Annotations struct{ ReadOnlyHint bool }
			}
		}
	}
	if err := json.Unmarshal([]byte(lines[0]), &list); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range list.Result.Tools {
		names = append(names, tl.Name)
		if tl.Annotations.ReadOnlyHint == (tl.Name == "write_note" || tl.Name == "add_highlight" || tl.Name == "run_command") {
			t.Errorf("%s has readOnlyHint %v", tl.Name, tl.Annotations.ReadOnlyHint)
		}
	}
	want := "search_library,read_passage,list_bibles,read_book,list_notes,read_note,list_sermons,read_sermon,list_highlights,passage_report,word_report,look_up_word,write_note,add_highlight,find_command,run_command"
	if strings.Join(names, ",") != want {
		t.Fatalf("tools\n%v\nwant\n%s", names, want)
	}
	if !strings.Contains(lines[1], "Not sent") || strings.Contains(lines[1], "Chapter") {
		t.Fatalf("a personal-copy book reached an MCP client: %s", lines[1])
	}
	if !strings.Contains(lines[2], "Created note") || !strings.Contains(lines[3], "Grace") {
		t.Fatalf("write_note then list_notes: %s / %s", lines[2], lines[3])
	}
	if !strings.Contains(lines[4], `"isError":true`) {
		t.Fatalf("an empty new note was accepted: %s", lines[4])
	}
}

func runCommandOverMCP(t *testing.T, g *rig, id, params string) string {
	t.Helper()
	g.reg.MarkText("book.section")
	if _, ok := g.reg.Describe("book.copy"); !ok {
		g.reg.Add(command.Define("book.copy", "test", false, func(context.Context, *command.Env, struct{}) (map[string]any, error) {
			return map[string]any{"text": "A page of a bought book."}, nil
		}))
	}
	g.reg.MarkTextRefused("book.copy")
	s := &mcp.Server{Reg: g.reg, Env: g.env, Name: "t", Core: CoreMCPTools(&Deps{Run: RegistryRunner(g.reg, g.env), Gate: Gate{Local: false}}), Gate: TextGate(g.reg, g.env)}
	args, _ := json.Marshal(map[string]any{"name": "run_command", "arguments": map[string]any{"id": id, "params": json.RawMessage(params)}})
	in := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":` + string(args) + "}\n")
	var out bytes.Buffer
	if err := s.Serve(context.Background(), in, &out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestRunCommandPassesTextThroughTheLicenceGate(t *testing.T) {
	g := newRig(t, nil)
	// A book with no licence on record is a personal copy: its text is withheld over MCP.
	got := runCommandOverMCP(t, g, "book.section", `{"item_id":"own","section":0}`)
	if strings.Contains(got, "Chapter") || !strings.Contains(got, "notice") {
		t.Fatalf("a personal copy's text reached an MCP client, or no notice: %s", got)
	}
	// An open book goes through, as plain text.
	got = runCommandOverMCP(t, g, "book.section", `{"item_id":"open","section":0}`)
	if !strings.Contains(got, "Chapter one text.") || strings.Contains(got, "<p>") {
		t.Fatalf("open text: %s", got)
	}
}

func TestRunCommandRefusesTextThatCannotBeGated(t *testing.T) {
	g := newRig(t, nil)
	got := runCommandOverMCP(t, g, "book.copy", `{}`)
	if !strings.Contains(got, `"isError":true`) || !strings.Contains(got, "can't be limited") || strings.Contains(got, "bought book") {
		t.Fatalf("book.copy: %s", got)
	}
}
